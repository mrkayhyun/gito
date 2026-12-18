package ui

import (
	"fmt"
	"os"
	"reflect"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// ── panes and rows ───────────────────────────────────────────────────────────

type configPane int

const (
	configPaneList configPane = iota
	configPaneTypes
	configPaneForm
)

const (
	configRowLang = iota
	configRowTheme
	configRowTypes
	configRows
)

// Option lists cycled with the arrow keys. "" means auto (key not written).
var (
	configLangOpts  = append([]string{""}, config.Languages...)
	configThemeOpts = []string{"", "light", "dark"}
)

// ── model ────────────────────────────────────────────────────────────────────

// configModel is a thin editor over internal/config: all validation, commit
// type manipulation and the atomic file write live there.
type configModel struct {
	path  string
	cfg   config.Config
	saved config.Config // last state written to (or read from) disk
	pane  configPane

	cursor     int // row in the list pane
	typeCursor int // row in the commit types pane

	// add / edit form
	keyInput   textinput.Model
	labelInput textinput.Model
	formIdx    int // 0 = key field, 1 = label field
	editIdx    int // index being edited, -1 when adding

	confirmQuit bool
	errMsg      string
	successMsg  string
}

func newConfigModel(path string, cfg config.Config) configModel {
	cfg.Lang = strings.ToLower(cfg.Lang)
	cfg.Theme = strings.ToLower(cfg.Theme)
	if cfg.Theme == "auto" {
		cfg.Theme = ""
	}
	key := textinput.New()
	key.Placeholder = "feat"
	key.CharLimit = 30
	label := textinput.New()
	label.Placeholder = i18n.T("config.ph_label")
	label.CharLimit = 100
	return configModel{path: path, cfg: cfg, saved: cfg, keyInput: key, labelInput: label, editIdx: -1}
}

func (m configModel) Init() tea.Cmd { return nil }

func (m configModel) dirty() bool { return !reflect.DeepEqual(m.cfg, m.saved) }

// types returns the commit types being edited: the configured ones, or the
// localized defaults when none are configured.
func (m configModel) types() []config.CommitType {
	if len(m.cfg.CommitTypes) > 0 {
		return m.cfg.CommitTypes
	}
	return config.DefaultCommitTypes()
}

func (m *configModel) setTypes(t []config.CommitType) {
	if len(t) == 0 {
		t = nil
	}
	m.cfg.CommitTypes = t
}

// configCycle returns the option after current, wrapping around.
func configCycle(opts []string, current string, delta int) string {
	idx := 0
	for i, o := range opts {
		if o == current {
			idx = i
		}
	}
	return opts[(idx+delta+len(opts))%len(opts)]
}

// ── Update ───────────────────────────────────────────────────────────────────

func (m configModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch m.pane {
		case configPaneTypes:
			return m.updateTypes(key)
		case configPaneForm:
			return m.updateForm(key)
		default:
			return m.updateList(key)
		}
	}
	return m, nil
}

// quitOrConfirm quits at once when nothing changed. Otherwise it returns to the
// list pane and asks before discarding the unsaved changes, so ctrl+c behaves
// like esc and q on every pane.
func (m configModel) quitOrConfirm() (tea.Model, tea.Cmd) {
	if !m.dirty() {
		return m, tea.Quit
	}
	m.pane = configPaneList
	m.errMsg = ""
	m.keyInput.Blur()
	m.labelInput.Blur()
	m.confirmQuit = true
	return m, nil
}

func (m configModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.confirmQuit {
		if s := msg.String(); s == "y" || s == "Y" || s == "ctrl+c" {
			return m, tea.Quit
		}
		m.confirmQuit = false
		return m, nil
	}

	m.errMsg = ""
	m.successMsg = ""

	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m.quitOrConfirm()
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < configRows-1 {
			m.cursor++
		}
	case "left", "h":
		m.cycleRow(-1)
	case "right", "l", " ", "space":
		m.cycleRow(1)
	case "enter":
		if m.cursor == configRowTypes {
			m.pane = configPaneTypes
			m.typeCursor = 0
		} else {
			m.cycleRow(1)
		}
	case "s":
		if err := config.Save(m.path, m.cfg); err != nil {
			m.errMsg = err.Error()
			return m, nil
		}
		m.saved = m.cfg
		m.successMsg = i18n.Tf("config.saved", m.path)
	}
	return m, nil
}

func (m *configModel) cycleRow(delta int) {
	switch m.cursor {
	case configRowLang:
		m.cfg.Lang = configCycle(configLangOpts, m.cfg.Lang, delta)
	case configRowTheme:
		m.cfg.Theme = configCycle(configThemeOpts, m.cfg.Theme, delta)
	}
}

func (m configModel) updateTypes(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.errMsg = ""
	m.successMsg = ""
	types := m.types()

	switch msg.String() {
	case "ctrl+c":
		return m.quitOrConfirm()
	case "q", "esc":
		m.pane = configPaneList
	case "up", "k":
		if m.typeCursor > 0 {
			m.typeCursor--
		}
	case "down", "j":
		if m.typeCursor < len(types)-1 {
			m.typeCursor++
		}
	case "K":
		out, idx := config.MoveCommitType(types, m.typeCursor, -1)
		m.setTypes(out)
		m.typeCursor = idx
	case "J":
		out, idx := config.MoveCommitType(types, m.typeCursor, 1)
		m.setTypes(out)
		m.typeCursor = idx
	case "d", "D":
		if m.typeCursor < len(types) {
			out, fellBack := config.DeleteCommitType(types, m.typeCursor)
			m.setTypes(out)
			if fellBack {
				m.successMsg = i18n.T("config.types_cleared")
			}
			if n := len(m.types()); m.typeCursor >= n {
				m.typeCursor = n - 1
			}
			if m.typeCursor < 0 {
				m.typeCursor = 0
			}
		}
	case "r":
		m.setTypes(nil)
		m.typeCursor = 0
	case "a":
		m.editIdx = -1
		return m.openForm("", "")
	case "e", "enter":
		if m.typeCursor < len(types) {
			m.editIdx = m.typeCursor
			return m.openForm(types[m.typeCursor].Key, types[m.typeCursor].Label)
		}
	}
	return m, nil
}

func (m configModel) openForm(key, label string) (tea.Model, tea.Cmd) {
	m.keyInput.SetValue(key)
	m.labelInput.SetValue(label)
	m.formIdx = 0
	m.pane = configPaneForm
	return m, m.focusFormField()
}

func (m *configModel) focusFormField() tea.Cmd {
	if m.formIdx == 0 {
		m.labelInput.Blur()
		return m.keyInput.Focus()
	}
	m.keyInput.Blur()
	return m.labelInput.Focus()
}

func (m configModel) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.quitOrConfirm()
	case "esc":
		m.pane = configPaneTypes
		m.errMsg = ""
		m.keyInput.Blur()
		m.labelInput.Blur()
		return m, nil
	case "tab", "down", "shift+tab", "up":
		m.formIdx = (m.formIdx + 1) % 2
		return m, m.focusFormField()
	case "enter":
		if m.formIdx == 0 {
			m.formIdx = 1
			return m, m.focusFormField()
		}
		ct := config.CommitType{Key: m.keyInput.Value(), Label: m.labelInput.Value()}
		var (
			out []config.CommitType
			err error
		)
		if m.editIdx >= 0 {
			out, err = config.UpdateCommitType(m.types(), m.editIdx, ct)
		} else {
			out, err = config.AddCommitType(m.types(), ct)
		}
		if err != nil {
			m.errMsg = err.Error()
			return m, nil
		}
		m.setTypes(out)
		if m.editIdx < 0 {
			m.typeCursor = len(out) - 1
		}
		m.errMsg = ""
		m.pane = configPaneTypes
		m.keyInput.Blur()
		m.labelInput.Blur()
		return m, nil
	}

	var cmd tea.Cmd
	if m.formIdx == 0 {
		m.keyInput, cmd = m.keyInput.Update(msg)
	} else {
		m.labelInput, cmd = m.labelInput.Update(msg)
	}
	return m, cmd
}

// ── View ─────────────────────────────────────────────────────────────────────

func (m configModel) View() string {
	switch m.pane {
	case configPaneTypes:
		return m.viewTypes()
	case configPaneForm:
		return m.viewForm()
	default:
		return m.viewList()
	}
}

func configValue(v string) string {
	if v == "" {
		return i18n.T("config.auto")
	}
	return v
}

func (m configModel) viewList() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito config"))
	if m.dirty() {
		sb.WriteString(style.Dimmed.Render("  " + i18n.T("config.unsaved")))
	}
	sb.WriteString("\n")
	sb.WriteString(style.Dimmed.Render(i18n.Tf("config.file", m.path)) + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("config.hint_list")) + "\n\n")

	if m.confirmQuit {
		sb.WriteString(style.Failure.Render(i18n.T("config.quit_confirm")) + "\n")
		sb.WriteString(style.Label.Render(i18n.T("common.confirm_yn")) + "\n\n")
	}
	if m.errMsg != "" {
		sb.WriteString(style.Failure.Render("! "+m.errMsg) + "\n\n")
	}
	if m.successMsg != "" {
		sb.WriteString(style.Success.Render("✓ "+m.successMsg) + "\n\n")
	}

	typesValue := i18n.Tf("config.types_count", len(m.types()))
	if len(m.cfg.CommitTypes) == 0 {
		typesValue += " " + i18n.T("config.types_default")
	}
	rows := []struct{ label, value string }{
		{i18n.T("config.lang"), configValue(m.cfg.Lang)},
		{i18n.T("config.theme"), configValue(m.cfg.Theme)},
		{i18n.T("config.types"), typesValue},
	}
	for i, r := range rows {
		row := fmt.Sprintf("%-14s %s", r.label, r.value)
		if i == m.cursor {
			sb.WriteString(cursorGlyp.Render("▶") + " " + selRowBg.Render(row) + "\n")
		} else {
			sb.WriteString("  " + row + "\n")
		}
	}

	if os.Getenv("GITO_THEME") != "" {
		sb.WriteString("\n" + style.Dimmed.Render(i18n.T("config.env_theme")) + "\n")
	}
	return sb.String()
}

func (m configModel) viewTypes() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito config  ›  " + i18n.T("config.types")))
	if len(m.cfg.CommitTypes) == 0 {
		sb.WriteString(style.Dimmed.Render("  " + i18n.T("config.types_default")))
	}
	sb.WriteString("\n" + style.Dimmed.Render(i18n.T("config.hint_types")) + "\n\n")

	if m.errMsg != "" {
		sb.WriteString(style.Failure.Render("! "+m.errMsg) + "\n\n")
	}
	if m.successMsg != "" {
		sb.WriteString(style.Success.Render("✓ "+m.successMsg) + "\n\n")
	}
	types := m.types()
	if len(types) == 0 {
		sb.WriteString(style.Dimmed.Render(i18n.T("config.types_none")) + "\n")
	}
	for i, t := range types {
		row := fmt.Sprintf("%-10s %s", t.Key, t.Label)
		if i == m.typeCursor {
			sb.WriteString(cursorGlyp.Render("▶") + " " + selRowBg.Render(row) + "\n")
		} else {
			sb.WriteString("  " + row + "\n")
		}
	}
	return sb.String()
}

func (m configModel) viewForm() string {
	var sb strings.Builder
	title := i18n.T("config.form_add")
	if m.editIdx >= 0 {
		title = i18n.T("config.form_edit")
	}
	sb.WriteString(style.Title.Render("gito config  ›  "+title) + "\n\n")

	keyLabel := style.Label.Render("Key:   ")
	labelLabel := style.Label.Render("Label: ")
	if m.formIdx == 0 {
		keyLabel = style.Selected.Render("Key:")
	} else {
		labelLabel = style.Selected.Render("Label:")
	}
	sb.WriteString(keyLabel + " " + m.keyInput.View() + "\n\n")
	sb.WriteString(labelLabel + " " + m.labelInput.View() + "\n\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("config.form_note")) + "\n")

	if m.errMsg != "" {
		sb.WriteString("\n" + style.Failure.Render("! "+m.errMsg) + "\n")
	}
	sb.WriteString("\n" + style.Dimmed.Render(i18n.T("config.hint_form")))
	return sb.String()
}

// ── RunConfig ────────────────────────────────────────────────────────────────

func RunConfig() {
	path, err := config.Path()
	if err == nil {
		var cfg config.Config
		if cfg, err = config.Read(path); err == nil {
			p := tea.NewProgram(newConfigModel(path, cfg), tea.WithAltScreen())
			if _, err = p.Run(); err == nil {
				return
			}
		}
	}
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}
