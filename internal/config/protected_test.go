package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedBy(t *testing.T) {
	cfg := Config{ProtectedBranches: []string{"main", "release/*"}}
	cases := map[string]string{
		"main":           "main",
		"release/1.0":    "release/*",
		"main2":          "",
		"Main":           "",
		"release":        "",
		"release/1.0/rc": "", // "*" stops at "/"
	}
	for branch, want := range cases {
		got, ok := cfg.ProtectedBy(branch)
		if got != want || ok != (want != "") {
			t.Errorf("ProtectedBy(%q) = %q, %v; want %q", branch, got, ok, want)
		}
	}
	if _, ok := (Config{}).ProtectedBy("main"); ok {
		t.Error("nothing should be protected by default")
	}
	if got, ok := (Config{ProtectedBranches: []string{"rel[ease"}}).ProtectedBy("x"); !ok || got != "rel[ease" {
		t.Errorf("a malformed glob must fail closed, got %q, %v", got, ok)
	}
}

func TestSave_PreservesProtectedBranches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gito.json")
	writeFile(t, path, `{"protected_branches": ["main"]}`)
	if err := Save(path, Config{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.ProtectedBranches) != 1 || cfg.ProtectedBranches[0] != "main" {
		t.Errorf("protected_branches = %v", cfg.ProtectedBranches)
	}
}
