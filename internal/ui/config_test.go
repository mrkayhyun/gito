package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/config"
)

// newConfigTestModel builds a configModel on the list pane that saves into a
// temp file, so key handling and the real Save path run without a terminal.
func newConfigTestModel(t *testing.T, cfg config.Config) configModel {
	t.Helper()
	return newConfigModel(filepath.Join(t.TempDir(), "gito.json"), cfg)
}

func press(m configModel, msgs ...tea.KeyMsg) configModel {
	for _, k := range msgs {
		updated, _ := m.Update(k)
		m = updated.(configModel)
	}
	return m
}

func TestConfigCycleLangAndTheme(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})

	m = press(m, keyMsg("l"))
	if m.cfg.Lang != "en" {
		t.Errorf("lang after one step = %q, want en", m.cfg.Lang)
	}
	m = press(m, keyMsg("h"), keyMsg("h"))
	if m.cfg.Lang != "zh" {
		t.Errorf("lang wraps backwards to %q, want zh", m.cfg.Lang)
	}

	m = press(m, keyMsg("j"), keyMsg("l"))
	if m.cfg.Theme != "light" {
		t.Errorf("theme = %q, want light", m.cfg.Theme)
	}
	if !m.dirty() {
		t.Error("model should be dirty after changes")
	}
}

func TestConfigThemeAutoNormalized(t *testing.T) {
	m := newConfigTestModel(t, config.Config{Theme: "AUTO", Lang: "KO"})
	if m.cfg.Theme != "" || m.cfg.Lang != "ko" {
		t.Errorf("got lang=%q theme=%q", m.cfg.Lang, m.cfg.Theme)
	}
	if m.dirty() {
		t.Error("freshly loaded model must not be dirty")
	}
}

func TestConfigSaveWritesFileAndKeepsUnknownKeys(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})
	if err := os.WriteFile(m.path, []byte(`{"extra":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	m = press(m, keyMsg("l"), keyMsg("s"))
	if m.errMsg != "" {
		t.Fatalf("save error: %s", m.errMsg)
	}
	if m.successMsg == "" || m.dirty() {
		t.Errorf("expected success and clean state, got msg=%q dirty=%v", m.successMsg, m.dirty())
	}
	data, _ := os.ReadFile(m.path)
	if !strings.Contains(string(data), `"extra": 1`) || !strings.Contains(string(data), `"lang": "en"`) {
		t.Errorf("unexpected file contents: %s", data)
	}
}

func TestConfigSaveErrorShown(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})
	if err := os.WriteFile(m.path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(m, keyMsg("l"), keyMsg("s"))
	if m.errMsg == "" || !m.dirty() {
		t.Errorf("want error and dirty state, got err=%q dirty=%v", m.errMsg, m.dirty())
	}
	if !strings.Contains(m.View(), m.errMsg) {
		t.Error("View should render the error")
	}
}

func TestConfigQuitConfirmsWhenDirty(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})

	if _, cmd := m.Update(keyMsg("q")); cmd == nil {
		t.Error("q on a clean model should quit")
	}

	m = press(m, keyMsg("l"))
	updated, cmd := m.Update(escKey())
	m = updated.(configModel)
	if cmd != nil || !m.confirmQuit {
		t.Fatalf("esc on a dirty model should ask for confirmation (cmd=%v confirm=%v)", cmd != nil, m.confirmQuit)
	}
	m = press(m, keyMsg("n"))
	if m.confirmQuit {
		t.Error("any other key should cancel the quit prompt")
	}
	m = press(m, keyMsg("q"))
	if _, cmd := m.Update(keyMsg("y")); cmd == nil {
		t.Error("y should quit and discard")
	}
	if _, cmd := m.Update(ctrlCKey()); cmd == nil {
		t.Error("ctrl+c should quit once the prompt is shown")
	}
}

func TestConfigCtrlCAsksWhenDirty(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})
	if _, cmd := m.Update(ctrlCKey()); cmd == nil {
		t.Error("ctrl+c on a clean model should quit")
	}

	m = press(m, keyMsg("l"))
	updated, cmd := m.Update(ctrlCKey())
	m = updated.(configModel)
	if cmd != nil || !m.confirmQuit {
		t.Fatalf("ctrl+c on a dirty model should ask (cmd=%v confirm=%v)", cmd != nil, m.confirmQuit)
	}
	m = press(m, keyMsg("n"))
	if m.confirmQuit {
		t.Error("any other key should cancel the prompt")
	}
	m = press(m, ctrlCKey())
	if _, cmd := m.Update(keyMsg("y")); cmd == nil {
		t.Error("y should quit and discard")
	}
}

func TestConfigCtrlCFromSubPanesAsksWhenDirty(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})
	m = press(m, keyMsg("l"), keyMsg("j"), keyMsg("j"), enterKey())
	if m.pane != configPaneTypes {
		t.Fatalf("pane=%v, want types", m.pane)
	}
	updated, cmd := m.Update(ctrlCKey())
	m = updated.(configModel)
	if cmd != nil || !m.confirmQuit || m.pane != configPaneList {
		t.Fatalf("types pane: cmd=%v confirm=%v pane=%v", cmd != nil, m.confirmQuit, m.pane)
	}

	m = press(m, keyMsg("n"), enterKey(), keyMsg("a"))
	if m.pane != configPaneForm {
		t.Fatalf("pane=%v, want form", m.pane)
	}
	updated, cmd = m.Update(ctrlCKey())
	m = updated.(configModel)
	if cmd != nil || !m.confirmQuit || m.pane != configPaneList {
		t.Fatalf("form pane: cmd=%v confirm=%v pane=%v", cmd != nil, m.confirmQuit, m.pane)
	}
}

func TestConfigCommitTypesEditing(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})
	m = press(m, keyMsg("j"), keyMsg("j"), enterKey())
	if m.pane != configPaneTypes {
		t.Fatalf("pane = %v, want types", m.pane)
	}
	defaults := len(config.DefaultCommitTypes())

	// Reorder materializes the defaults into the config.
	m = press(m, keyMsg("J"))
	if m.typeCursor != 1 || m.cfg.CommitTypes[1].Key != "feat" || m.cfg.CommitTypes[0].Key != "fix" {
		t.Errorf("reorder failed: cursor=%d types=%v", m.typeCursor, m.cfg.CommitTypes)
	}

	// Delete the current entry.
	m = press(m, keyMsg("d"))
	if len(m.cfg.CommitTypes) != defaults-1 {
		t.Errorf("delete: have %d types, want %d", len(m.cfg.CommitTypes), defaults-1)
	}

	// Reset goes back to defaults.
	m = press(m, keyMsg("r"))
	if m.cfg.CommitTypes != nil {
		t.Errorf("reset should clear commit types, got %v", m.cfg.CommitTypes)
	}

	m = press(m, escKey())
	if m.pane != configPaneList {
		t.Errorf("esc should return to list, pane = %v", m.pane)
	}
}

func typeText(m configModel, s string) configModel {
	if m.formIdx == 0 {
		m.keyInput.SetValue(s)
	} else {
		m.labelInput.SetValue(s)
	}
	return m
}

func TestConfigAddCommitTypeForm(t *testing.T) {
	m := newConfigTestModel(t, config.Config{})
	m = press(m, keyMsg("j"), keyMsg("j"), enterKey(), keyMsg("a"))
	if m.pane != configPaneForm || m.editIdx != -1 {
		t.Fatalf("pane=%v editIdx=%d", m.pane, m.editIdx)
	}

	// An empty key is rejected and keeps the form open.
	m = press(m, enterKey(), enterKey())
	if m.pane != configPaneForm || m.errMsg == "" {
		t.Fatalf("empty key should be rejected, pane=%v err=%q", m.pane, m.errMsg)
	}

	m.formIdx = 0
	m = typeText(m, "perf")
	m.formIdx = 1
	m = typeText(m, "perf      Performance")
	m = press(m, enterKey())
	if m.pane != configPaneTypes || m.errMsg != "" {
		t.Fatalf("add should return to types, pane=%v err=%q", m.pane, m.errMsg)
	}
	last := m.cfg.CommitTypes[len(m.cfg.CommitTypes)-1]
	if last.Key != "perf" || m.typeCursor != len(m.cfg.CommitTypes)-1 {
		t.Errorf("last=%v cursor=%d", last, m.typeCursor)
	}

	// Duplicate keys are rejected by the config layer.
	m = press(m, keyMsg("a"))
	m.formIdx = 0
	m = typeText(m, "perf")
	m.formIdx = 1
	m = typeText(m, "again")
	m = press(m, enterKey())
	if m.pane != configPaneForm || !strings.Contains(m.errMsg, "duplicate") {
		t.Errorf("duplicate key should be rejected, pane=%v err=%q", m.pane, m.errMsg)
	}
	m = press(m, escKey())
	if m.pane != configPaneTypes {
		t.Errorf("esc should cancel the form, pane=%v", m.pane)
	}
}

func TestConfigEditCommitType(t *testing.T) {
	m := newConfigTestModel(t, config.Config{CommitTypes: []config.CommitType{{Key: "a", Label: "a old"}}})
	m = press(m, keyMsg("j"), keyMsg("j"), enterKey(), keyMsg("e"))
	if m.pane != configPaneForm || m.editIdx != 0 || m.keyInput.Value() != "a" {
		t.Fatalf("edit form not prefilled: pane=%v idx=%d key=%q", m.pane, m.editIdx, m.keyInput.Value())
	}
	m.formIdx = 1
	m = typeText(m, "a new")
	m = press(m, enterKey())
	if m.cfg.CommitTypes[0].Label != "a new" || m.pane != configPaneTypes {
		t.Errorf("edit not applied: %v pane=%v", m.cfg.CommitTypes, m.pane)
	}
}

func TestConfigViews(t *testing.T) {
	m := newConfigTestModel(t, config.Config{Lang: "ko"})
	if v := m.View(); !strings.Contains(v, "gito config") || !strings.Contains(v, m.path) {
		t.Errorf("list view missing title or path:\n%s", v)
	}
	m = press(m, keyMsg("j"), keyMsg("j"), enterKey())
	if v := m.View(); !strings.Contains(v, "feat") {
		t.Errorf("types view should list default types:\n%s", v)
	}
	m = press(m, keyMsg("a"))
	if v := m.View(); !strings.Contains(v, "Key:") {
		t.Errorf("form view missing key field:\n%s", v)
	}
}

func TestConfigDeleteLastCommitTypeFallsBackToDefaults(t *testing.T) {
	cfg := config.Config{CommitTypes: []config.CommitType{{Key: "only", Label: "Only"}}}
	m := newConfigTestModel(t, cfg)
	m = press(m, keyMsg("j"), keyMsg("j"), enterKey())
	m = press(m, keyMsg("d"))
	if m.cfg.CommitTypes != nil {
		t.Fatalf("commit types = %v, want nil", m.cfg.CommitTypes)
	}
	if m.successMsg == "" || !strings.Contains(m.viewTypes(), m.successMsg) {
		t.Errorf("fallback notice missing: %q", m.successMsg)
	}
	if m.typeCursor != 0 {
		t.Errorf("typeCursor = %d", m.typeCursor)
	}
	m = press(m, keyMsg("j"))
	if m.successMsg != "" {
		t.Errorf("notice should clear on next key")
	}
}
