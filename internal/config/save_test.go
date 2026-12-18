package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPath_PrefersValidLocalFile(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	home := t.TempDir()
	isolateHome(t, home)

	want := filepath.Join(home, ".config", "gito", "config.json")
	if got, err := Path(); err != nil || got != want {
		t.Fatalf("Path() = %q, %v; want %q", got, err, want)
	}

	// Invalid local JSON is skipped by Load, so Path must skip it too.
	if err := os.WriteFile("gito.json", []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := Path(); got != want {
		t.Errorf("Path() with invalid gito.json = %q, want %q", got, want)
	}

	if err := os.WriteFile("gito.json", []byte(`{"lang":"ko"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := Path(); got != "gito.json" {
		t.Errorf("Path() = %q, want gito.json", got)
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")

	cfg, err := Read(p)
	if err != nil || cfg.Lang != "" || cfg.CommitTypes != nil {
		t.Fatalf("missing file: %+v, %v", cfg, err)
	}
	if err := os.WriteFile(p, []byte(`{"lang":"ja","theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Read(p)
	if err != nil || cfg.Lang != "ja" || cfg.Theme != "dark" {
		t.Fatalf("got %+v, %v", cfg, err)
	}
	if len(cfg.CommitTypes) != 0 {
		t.Errorf("Read must not apply defaults, got %v", cfg.CommitTypes)
	}
	if err := os.WriteFile(p, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(p); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestSave_PreservesUnknownKeysAndRoundTrips(t *testing.T) {
	p := filepath.Join(t.TempDir(), "gito.json")
	orig := `{"lang":"en","extra":{"a":[1,2]},"future":true}`
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	types := []CommitType{{Key: "feat", Label: "feat  New"}}
	if err := Save(p, Config{Lang: "ko", Theme: "dark", CommitTypes: types}); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(p)
	if !strings.HasSuffix(string(data), "}\n") {
		t.Errorf("want trailing newline, got %q", data)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if string(doc["future"]) != "true" || !strings.Contains(string(doc["extra"]), `"a"`) {
		t.Errorf("unknown keys lost: %s", data)
	}

	got, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Lang != "ko" || got.Theme != "dark" || len(got.CommitTypes) != 1 || got.CommitTypes[0] != types[0] {
		t.Errorf("round trip mismatch: %+v", got)
	}
	if runtime.GOOS == "windows" {
		t.Log("skipping file mode check: Windows does not support Unix permission bits")
	} else if info, _ := os.Stat(p); info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %v, want 0644 preserved", info.Mode().Perm())
	}
}

func TestSave_EmptyValuesRemoveKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte(`{"lang":"en","theme":"dark","commit_types":[{"key":"a","label":"a"}],"keep":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(p, Config{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	var doc map[string]json.RawMessage
	_ = json.Unmarshal(data, &doc)
	if len(doc) != 1 || string(doc["keep"]) != "1" {
		t.Errorf("want only keep, got %s", data)
	}
}

func TestSave_CreatesFileAndDirsPrivate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b", "config.json")
	if err := Save(p, Config{Lang: "zh"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Log("skipping file mode check: Windows does not support Unix permission bits")
	} else if info.Mode().Perm() != 0o600 {
		t.Errorf("new file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestSave_RefusesInvalidExistingJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(p, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(p, Config{Lang: "en"}); err == nil {
		t.Fatal("expected error")
	}
	if data, _ := os.ReadFile(p); string(data) != "{broken" {
		t.Errorf("file was modified: %q", data)
	}
}

func TestSave_NoTempFilesLeft(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	for i := 0; i < 3; i++ {
		if err := Save(p, Config{Lang: "en"}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("want only config.json, got %v", entries)
	}
}

func TestSave_FollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.WriteFile(target, []byte(`{"x":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := Save(link, Config{Lang: "ja"}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced")
	}
	if got, _ := Read(target); got.Lang != "ja" {
		t.Errorf("target not updated: %+v", got)
	}
}

func TestSave_TakesEffectOnNextLoad(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	isolateHome(t, t.TempDir())

	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	types := []CommitType{{Key: "wip", Label: "wip  Work in progress"}}
	if err := Save(p, Config{Theme: "light", CommitTypes: types}); err != nil {
		t.Fatal(err)
	}
	cfg := Load()
	if cfg.Theme != "light" || len(cfg.CommitTypes) != 1 || cfg.CommitTypes[0].Key != "wip" {
		t.Errorf("Load after Save = %+v", cfg)
	}
}

func TestValidate(t *testing.T) {
	bad := []Config{
		{Lang: "fr"},
		{Theme: "blue"},
		{CommitTypes: []CommitType{{Key: "", Label: "x"}}},
		{CommitTypes: []CommitType{{Key: "a b", Label: "x"}}},
		{CommitTypes: []CommitType{{Key: "a", Label: " "}}},
		{CommitTypes: []CommitType{{Key: "a", Label: "x"}, {Key: "a", Label: "y"}}},
	}
	for i, c := range bad {
		if Validate(c) == nil {
			t.Errorf("case %d: expected error for %+v", i, c)
		}
		if err := Save(filepath.Join(t.TempDir(), "c.json"), c); err == nil {
			t.Errorf("case %d: Save accepted invalid config", i)
		}
	}
	if err := Validate(Config{Lang: "ko", Theme: "auto", CommitTypes: []CommitType{{Key: "a", Label: "x"}}}); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
	if err := Validate(Config{}); err != nil {
		t.Errorf("empty config rejected: %v", err)
	}
}

func TestCommitTypeOps(t *testing.T) {
	types := []CommitType{{"a", "a x"}, {"b", "b x"}}

	got, err := AddCommitType(types, CommitType{Key: " c ", Label: " c x "})
	if err != nil || len(got) != 3 || got[2] != (CommitType{"c", "c x"}) {
		t.Fatalf("add: %v %v", got, err)
	}
	if len(types) != 2 {
		t.Error("add mutated input")
	}
	if _, err := AddCommitType(types, CommitType{Key: "a", Label: "dup"}); err == nil {
		t.Error("duplicate add accepted")
	}

	got, err = UpdateCommitType(types, 0, CommitType{Key: "a", Label: "new"})
	if err != nil || got[0].Label != "new" || types[0].Label != "a x" {
		t.Fatalf("update: %v %v", got, err)
	}
	if _, err := UpdateCommitType(types, 0, CommitType{Key: "b", Label: "x"}); err == nil {
		t.Error("update to duplicate key accepted")
	}
	if _, err := UpdateCommitType(types, 5, CommitType{Key: "z", Label: "x"}); err == nil {
		t.Error("out of range update accepted")
	}

	if got := RemoveCommitType(types, 0); len(got) != 1 || got[0].Key != "b" || len(types) != 2 {
		t.Errorf("remove: %v", got)
	}
	if got := RemoveCommitType(types, 9); len(got) != 2 {
		t.Errorf("remove out of range: %v", got)
	}

	got, idx := MoveCommitType(types, 0, 1)
	if idx != 1 || got[0].Key != "b" || types[0].Key != "a" {
		t.Errorf("move: %v %d", got, idx)
	}
	if got, idx := MoveCommitType(types, 0, -1); idx != 0 || got[0].Key != "a" {
		t.Errorf("move out of range: %v %d", got, idx)
	}
}

func TestDefaultCommitTypes(t *testing.T) {
	if got := DefaultCommitTypes(); len(got) != 7 || got[0].Key != "feat" {
		t.Errorf("DefaultCommitTypes = %v", got)
	}
}

func TestSave_PreservesHooksAndPolicy(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	orig := `{
  "lang": "en",
  "hooks_policy": {"allow_repo_hooks": true},
  "hooks": [{"name": "lint", "command": "make", "args": ["lint", "{branch}"], "timeout_sec": 30}]
}`
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}

	// The editor's Config has no hooks; Save must still keep them on disk.
	if err := Save(p, Config{Lang: "ko", Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	after, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if after.Lang != "ko" || after.Theme != "dark" {
		t.Errorf("edited fields not saved: %+v", after)
	}
	if !after.HooksPolicy.AllowRepoHooks {
		t.Error("hooks_policy lost")
	}
	if len(after.Hooks) != 1 || after.Hooks[0].Name != before.Hooks[0].Name ||
		after.Hooks[0].Command != "make" || len(after.Hooks[0].Args) != 2 || after.Hooks[0].TimeoutSec != 30 {
		t.Errorf("hooks changed: %+v", after.Hooks)
	}

	// Saving a config that carries hooks in memory does not rewrite them either.
	if err := Save(p, Config{Lang: "en", Hooks: []Hook{{Name: "other", Command: "x"}}}); err != nil {
		t.Fatal(err)
	}
	again, _ := Read(p)
	if len(again.Hooks) != 1 || again.Hooks[0].Name != "lint" {
		t.Errorf("Save rewrote hooks: %+v", again.Hooks)
	}
}

func TestSave_PreservesCommitLintKeysAndHooks(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	orig := `{
  "lang": "en",
  "commit_lint": true,
  "keys": {"commit": {"quit": ["x"]}},
  "hooks": [{"name": "lint", "command": "make"}]
}`
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	// The config editor's Config does not carry these sections.
	if err := Save(p, Config{Lang: "ko"}); err != nil {
		t.Fatal(err)
	}
	after, err := Read(p)
	if err != nil {
		t.Fatal(err)
	}
	if !after.CommitLint {
		t.Error("commit_lint was dropped by Save")
	}
	if len(after.Hooks) != 1 || after.Hooks[0].Name != "lint" {
		t.Errorf("hooks changed: %+v", after.Hooks)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), `"quit"`) {
		t.Errorf("keys section lost: %s", data)
	}
}

func TestRead_CommitLintDefaultsOff(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(`{"lang":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Read(p)
	if err != nil || cfg.CommitLint {
		t.Fatalf("commit_lint should default to off: %+v, %v", cfg, err)
	}
}

func TestDeleteCommitTypeLastFallsBack(t *testing.T) {
	one := []CommitType{{Key: "a", Label: "A"}}
	out, fell := DeleteCommitType(one, 0)
	if out != nil || !fell || len(one) != 1 {
		t.Errorf("delete last: out=%v fell=%v", out, fell)
	}
	two := []CommitType{{Key: "a"}, {Key: "b"}}
	if out, fell := DeleteCommitType(two, 0); len(out) != 1 || fell {
		t.Errorf("delete one of two: %v %v", out, fell)
	}
	if out, fell := DeleteCommitType(two, 5); len(out) != 2 || fell {
		t.Errorf("out of range: %v %v", out, fell)
	}
}

func TestSaveEmptyCommitTypesRemovesKeyKeepsOthers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gito.json")
	in := `{"commit_types":[{"key":"a","label":"A"}],"commit_lint":true,"hooks_policy":{"x":1}}`
	if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, Config{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	got := string(data)
	if strings.Contains(got, "commit_types") || !strings.Contains(got, "commit_lint") || !strings.Contains(got, "hooks_policy") {
		t.Errorf("saved = %s", got)
	}
}

func TestSave_PreservesAISection(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	orig := `{"lang":"en","ai":{"send_full_diff":true,"future":1},"unknown":{"x":2}}`
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(p, Config{Lang: "ko"}); err != nil {
		t.Fatal(err)
	}
	after, err := Read(p)
	if err != nil || !after.AI.SendFullDiff {
		t.Fatalf("ai.send_full_diff lost: %+v, %v", after, err)
	}
	data, _ := os.ReadFile(p)
	if !strings.Contains(string(data), `"future"`) || !strings.Contains(string(data), `"unknown"`) {
		t.Errorf("unknown keys lost: %s", data)
	}
}

func TestRead_SendFullDiffDefaultsOff(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(`{"lang":"en"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Read(p)
	if err != nil || cfg.AI.SendFullDiff {
		t.Fatalf("send_full_diff should default to off: %+v, %v", cfg, err)
	}
}
