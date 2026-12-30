package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// An existing config keeps its permission bits: a 0644 file a user chose to
// share must not silently become 0600, and a private one must stay private.
func TestSave_KeepsExistingFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not support Unix permission bits")
	}
	for _, mode := range []os.FileMode{0o644, 0o600, 0o640} {
		p := filepath.Join(t.TempDir(), "c.json")
		if err := os.WriteFile(p, []byte(`{}`), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil { // umask may have narrowed it
			t.Fatal(err)
		}
		if err := Save(p, Config{Lang: "en"}); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != mode {
			t.Errorf("mode after Save = %v, want %v", info.Mode().Perm(), mode)
		}
	}
}

// A file holding the JSON literal null, or only whitespace, is an empty
// document rather than a reason to refuse.
func TestSave_NullAndBlankFilesAreEmpty(t *testing.T) {
	for name, content := range map[string]string{"null": "null\n", "blank": "  \n\t"} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "c.json")
			if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Save(p, Config{Theme: "dark"}); err != nil {
				t.Fatalf("Save: %v", err)
			}
			got, err := Read(p)
			if err != nil || got.Theme != "dark" {
				t.Errorf("Read after Save = %+v, %v", got, err)
			}
		})
	}
}

// A JSON value that is valid but not an object would lose data if replaced.
func TestSave_RefusesNonObjectJSON(t *testing.T) {
	for _, content := range []string{`[1,2]`, `"text"`, `42`} {
		p := filepath.Join(t.TempDir(), "c.json")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		err := Save(p, Config{Lang: "en"})
		if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
			t.Errorf("Save over %s: err = %v, want refusal", content, err)
		}
		if data, _ := os.ReadFile(p); string(data) != content {
			t.Errorf("file was modified: %q", data)
		}
	}
}

func TestSave_InvalidConfigWritesNothing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := Save(p, Config{Lang: "xx"}); err == nil {
		t.Fatal("invalid lang must be rejected")
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("rejected Save created the file: %v", err)
	}
}

func TestSave_PathIsDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Config{Lang: "en"}); err == nil {
		t.Fatal("saving onto a directory must fail")
	}
	if _, err := Read(dir); err == nil {
		t.Error("reading a directory must fail")
	}
}

// When the directory is not writable the temp file cannot be created; the
// original file must be left as it was and no temp file may remain.
func TestSave_ReadOnlyDirLeavesFileIntact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory write bits are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	if err := os.WriteFile(p, []byte(`{"lang":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := Save(p, Config{Lang: "ko"}); err == nil {
		t.Fatal("Save into a read-only directory must fail")
	}
	if got, _ := Read(p); got.Lang != "en" {
		t.Errorf("original changed: %+v", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temp file left behind: %v", entries)
	}
}

// Without a home directory there is no user config location: Path reports it
// and LoadKeymap falls back to the defaults instead of failing.
func TestNoHomeDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("home lookup uses other variables on this platform")
	}
	chdir(t, t.TempDir())
	t.Setenv("HOME", "")
	if _, err := Path(); err == nil {
		t.Error("Path without HOME must fail")
	}
	km, err := LoadKeymap()
	if err != nil {
		t.Fatalf("LoadKeymap without HOME: %v", err)
	}
	if got := km.Keys(ScreenMenu, "quit"); len(got) == 0 {
		t.Errorf("default keymap missing bindings: %v", got)
	}
}

func TestLoadKeymapReportsBadFile(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	isolateHome(t, t.TempDir())
	// Valid JSON (so Path picks it) but an unknown screen in "keys".
	if err := os.WriteFile("gito.json", []byte(`{"keys":{"nosuchscreen":{"x":["a"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKeymap(); err == nil || !strings.Contains(err.Error(), "gito.json") {
		t.Errorf("LoadKeymap error = %v, want one naming gito.json", err)
	}
}

func TestKeysReturnsCopy(t *testing.T) {
	km := DefaultKeymap()
	keys := km.Keys(ScreenMenu, "quit")
	if len(keys) == 0 {
		t.Fatal("no default binding for menu/quit")
	}
	keys[0] = "mutated"
	if km.Keys(ScreenMenu, "quit")[0] == "mutated" {
		t.Error("Keys must return a copy, not the internal slice")
	}
	if got := km.Keys("nosuch", "action"); len(got) != 0 {
		t.Errorf("unknown binding = %v, want empty", got)
	}
}

func TestSourceString(t *testing.T) {
	if SourceUser.String() != "user" || SourceRepo.String() != "repo" || Source(7).String() != "user" {
		t.Errorf("Source strings = %q %q %q", SourceUser, SourceRepo, Source(7))
	}
}

func TestHookErrorFormatAndUnwrap(t *testing.T) {
	plain := &HookError{Hook: "x", Field: "cwd", Reason: "bad"}
	if plain.Error() != `hook "x": cwd: bad` || plain.Unwrap() != nil {
		t.Errorf("plain = %q, unwrap %v", plain.Error(), plain.Unwrap())
	}
	wrapped := &HookError{Hook: "x", Field: "env", Reason: "protected", Err: ErrRepoHookRestricted}
	if !errors.Is(wrapped, ErrRepoHookRestricted) {
		t.Error("errors.Is must see ErrRepoHookRestricted")
	}
	if !strings.HasSuffix(wrapped.Error(), "("+ErrRepoHookRestricted.Error()+")") {
		t.Errorf("wrapped = %q", wrapped.Error())
	}
}
