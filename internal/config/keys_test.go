package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultKeymapHasNoConflicts(t *testing.T) {
	if _, err := BuildKeymap(nil); err != nil {
		t.Fatalf("defaults conflict: %v", err)
	}
	km := DefaultKeymap()
	if !km.Matches(ScreenMenu, "quit", "q") || !km.Matches(ScreenMenu, "down", "ctrl+n") {
		t.Error("default bindings missing")
	}
}

func TestKeymapOverrideReplacesDefaults(t *testing.T) {
	km, err := BuildKeymap(Keys{ScreenMenu: {"quit": {"x"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !km.Matches(ScreenMenu, "quit", "x") || km.Matches(ScreenMenu, "quit", "q") {
		t.Errorf("quit keys = %v", km.Keys(ScreenMenu, "quit"))
	}
}

func TestKeymapFreedDefaultCanBeReused(t *testing.T) {
	// "q" is released from quit, so another action may take it.
	_, err := BuildKeymap(Keys{ScreenMenu: {"quit": {"x"}, "top": {"q"}}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestKeymapConflictNamesActionsAndKey(t *testing.T) {
	_, err := BuildKeymap(Keys{ScreenMenu: {"top": {"j"}}})
	if err == nil {
		t.Fatal("expected conflict error")
	}
	for _, want := range []string{`"j"`, `"down"`, `"top"`, "menu"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %s", err, want)
		}
	}
}

func TestKeymapInvalid(t *testing.T) {
	cases := map[string]Keys{
		"unknown screen": {"nope": {"quit": {"x"}}},
		"unknown action": {ScreenMenu: {"nope": {"x"}}},
		"empty list":     {ScreenMenu: {"quit": {}}},
		"empty key":      {ScreenMenu: {"quit": {" "}}},
		"reserved":       {ScreenMenu: {"quit": {"ctrl+c"}}},
		"digit":          {ScreenMenu: {"top": {"3"}}},
		"duplicate":      {ScreenMenu: {"quit": {"x", "x"}}},
	}
	for name, k := range cases {
		if _, err := BuildKeymap(k); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadKeymapFromFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)

	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "gito.json"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write(`{"keys":{"menu":{"quit":["x"]}}}`)
	km, err := LoadKeymap()
	if err != nil || !km.Matches(ScreenMenu, "quit", "x") {
		t.Fatalf("km=%v err=%v", km, err)
	}

	write(`{"keys":{"menu":{"top":["j"]}}}`)
	if _, err := LoadKeymap(); err == nil || !strings.Contains(err.Error(), "gito.json") {
		t.Errorf("want conflict error naming the file, got %v", err)
	}
}

func TestSavePreservesKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gito.json")
	if err := os.WriteFile(path, []byte(`{"keys":{"menu":{"quit":["x"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, Config{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Keys[ScreenMenu]["quit"]; len(got) != 1 || got[0] != "x" {
		t.Errorf("keys lost after save: %v", cfg.Keys)
	}
}
