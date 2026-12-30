package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Languages and Themes list the values accepted for the "lang" and "theme"
// fields. An empty value is also valid and means "auto-detect".
var (
	Languages = []string{"en", "ko", "ja", "zh"}
	Themes    = []string{"auto", "light", "dark"}
)

// DefaultCommitTypes returns the Conventional Commits defaults with labels
// localized to the active language.
func DefaultCommitTypes() []CommitType { return defaultCommitTypes() }

// Path returns the file that gito config edits. It is the file Load reads
// (./gito.json if it is valid JSON, else ~/.config/gito/config.json if it is
// valid JSON). When neither exists it returns the user-level path so a new
// config is created there rather than inside an arbitrary working directory.
func Path() (string, error) {
	if _, ok := loadFile("gito.json"); ok {
		return "gito.json", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate home directory: %w", err)
	}
	return filepath.Join(home, ".config", "gito", "config.json"), nil
}

// UserPath returns the user-level config file, ~/.config/gito/config.json.
// Settings that a repository must not control are read only from it.
func UserPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate home directory: %w", err)
	}
	return filepath.Join(home, ".config", "gito", "config.json"), nil
}

// Read loads the settings stored in path without applying defaults or changing
// the active language, so an editor sees exactly what is on disk. A missing
// file yields an empty Config; invalid JSON is an error (Save would refuse to
// overwrite it).
func Read(path string) (Config, error) {
	data, err := readFile(path)
	if err != nil {
		return Config{}, err
	}
	if data == nil {
		return Config{}, nil
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// readFile returns the file contents, or nil data when the file is missing.
func readFile(path string) ([]byte, error) {
	// #nosec G304 -- path comes from Path(), a fixed set of known config locations
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Validate checks the editable settings. Lang and Theme may be empty. Commit
// types need a unique key without whitespace and a non-empty label.
func Validate(cfg Config) error {
	if cfg.Lang != "" && !contains(Languages, cfg.Lang) {
		return fmt.Errorf("invalid lang %q (want one of %s)", cfg.Lang, strings.Join(Languages, ", "))
	}
	if cfg.Theme != "" && !contains(Themes, cfg.Theme) {
		return fmt.Errorf("invalid theme %q (want one of %s)", cfg.Theme, strings.Join(Themes, ", "))
	}
	seen := map[string]bool{}
	for i, ct := range cfg.CommitTypes {
		if err := ValidateCommitType(ct); err != nil {
			return fmt.Errorf("commit_types[%d]: %w", i, err)
		}
		if seen[ct.Key] {
			return fmt.Errorf("commit_types[%d]: duplicate key %q", i, ct.Key)
		}
		seen[ct.Key] = true
	}
	return nil
}

// ValidateCommitType checks a single commit type.
func ValidateCommitType(ct CommitType) error {
	if ct.Key == "" {
		return errors.New("key is required")
	}
	if strings.ContainsAny(ct.Key, " \t\r\n") {
		return fmt.Errorf("key %q must not contain whitespace", ct.Key)
	}
	if strings.TrimSpace(ct.Label) == "" {
		return errors.New("label is required")
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// Save writes lang, theme and commit_types into the config file at path. Keys
// it does not manage are kept as they are. An empty Lang or Theme removes the
// key (auto), and an empty CommitTypes removes "commit_types" so the localized
// defaults apply. The file is written to a temporary file in the same
// directory and renamed over the target, so a crash never leaves a partial
// config. An existing file that is not valid JSON is never overwritten.
func Save(path string, cfg Config) error {
	if err := Validate(cfg); err != nil {
		return err
	}

	doc := map[string]json.RawMessage{}
	data, err := readFile(path)
	if err != nil {
		return err
	}
	if data != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("refusing to overwrite %s: %w", path, err)
		}
		if doc == nil { // file contained the JSON literal null
			doc = map[string]json.RawMessage{}
		}
	}

	if err := setField(doc, "lang", cfg.Lang, cfg.Lang != ""); err != nil {
		return err
	}
	if err := setField(doc, "theme", cfg.Theme, cfg.Theme != ""); err != nil {
		return err
	}
	if err := setField(doc, "commit_types", cfg.CommitTypes, len(cfg.CommitTypes) > 0); err != nil {
		return err
	}

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	return atomicWrite(path, out)
}

func setField(doc map[string]json.RawMessage, key string, v any, present bool) error {
	if !present {
		delete(doc, key)
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	doc[key] = raw
	return nil
}

// atomicWrite replaces path with data via a temp file and rename. The mode of
// an existing file is kept; new files are created private (0600). A symlinked
// config is updated in place of its target instead of being replaced.
func atomicWrite(path string, data []byte) error {
	mode := os.FileMode(0o600)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gito-config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

// AddCommitType returns types with ct appended, or an error if ct is invalid
// or its key is already present.
func AddCommitType(types []CommitType, ct CommitType) ([]CommitType, error) {
	ct.Key = strings.TrimSpace(ct.Key)
	ct.Label = strings.TrimSpace(ct.Label)
	if err := ValidateCommitType(ct); err != nil {
		return types, err
	}
	for _, t := range types {
		if t.Key == ct.Key {
			return types, fmt.Errorf("duplicate key %q", ct.Key)
		}
	}
	out := make([]CommitType, 0, len(types)+1)
	out = append(out, types...)
	return append(out, ct), nil
}

// UpdateCommitType returns types with the entry at index i replaced by ct.
func UpdateCommitType(types []CommitType, i int, ct CommitType) ([]CommitType, error) {
	if i < 0 || i >= len(types) {
		return types, fmt.Errorf("index %d out of range", i)
	}
	ct.Key = strings.TrimSpace(ct.Key)
	ct.Label = strings.TrimSpace(ct.Label)
	if err := ValidateCommitType(ct); err != nil {
		return types, err
	}
	for j, t := range types {
		if j != i && t.Key == ct.Key {
			return types, fmt.Errorf("duplicate key %q", ct.Key)
		}
	}
	out := append([]CommitType(nil), types...)
	out[i] = ct
	return out, nil
}

// RemoveCommitType returns types without the entry at index i.
func RemoveCommitType(types []CommitType, i int) []CommitType {
	if i < 0 || i >= len(types) {
		return types
	}
	out := make([]CommitType, 0, len(types)-1)
	out = append(out, types[:i]...)
	return append(out, types[i+1:]...)
}

// DeleteCommitType removes the entry at index i from the types being edited.
// Removing the last entry is allowed: the result is nil, which Load and Save
// treat as "not configured", so the defaults apply again. fellBack reports
// that case so callers can tell the user.
func DeleteCommitType(types []CommitType, i int) (out []CommitType, fellBack bool) {
	if i < 0 || i >= len(types) {
		return types, false
	}
	out = RemoveCommitType(types, i)
	if len(out) == 0 {
		return nil, true
	}
	return out, false
}

// MoveCommitType swaps the entry at index i with its neighbour (delta -1 moves
// it up, +1 down). It returns the new slice and the entry's new index; out of
// range moves leave the slice unchanged.
func MoveCommitType(types []CommitType, i, delta int) ([]CommitType, int) {
	j := i + delta
	if i < 0 || i >= len(types) || j < 0 || j >= len(types) {
		return types, i
	}
	out := append([]CommitType(nil), types...)
	out[i], out[j] = out[j], out[i]
	return out, j
}
