package ui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/hooks"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
)

// MenuItem describes one selectable command in the launcher.
type MenuItem struct {
	Key     string // subcommand name, e.g. "commit"
	Icon    string
	descKey string // i18n message key for the localized description
}

// Desc returns the command's description in the active UI language.
func (m MenuItem) Desc() string { return i18n.T(m.descKey) }

// MenuItems is the canonical list of commands shown in the launcher and help.
// main.go reuses this for its dispatch table and text help so they never drift.
var MenuItems = []MenuItem{
	{"status", "◍", "menu.status"},
	{"commit", "✎", "menu.commit"},
	{"log", "≡", "menu.log"},
	{"branch", "⑂", "menu.branch"},
	{"diff", "⇄", "menu.diff"},
	{"stash", "⊟", "menu.stash"},
	{"tag", "⌂", "menu.tag"},
	{"remote", "☁", "menu.remote"},
	{"reflog", "↺", "menu.reflog"},
	{"blame", "◎", "menu.blame"},
	{"graph", "⑃", "menu.graph"},
	{"sync", "⇅", "menu.sync"},
	{"pr", "⇡", "menu.pr"},
	{"rebase", "⤳", "menu.rebase"},
	{"cherry-pick", "⊕", "menu.cherrypick"},
	{"conflict", "≠", "menu.conflict"},
	{"undo", "↩", "menu.undo"},
	{"worktree", "⊞", "menu.worktree"},
	{"config", "⚙", "menu.config"},
}

// menuHook is a registered hook listed below the built-in commands.
type menuHook struct {
	Name  string
	Title string // sanitized display title
}

// total is the number of selectable rows: built-in commands, then hooks.
func (m menuModel) total() int { return len(MenuItems) + len(m.hooks) }

type menuModel struct {
	keys   *config.Keymap // nil means the default bindings
	hooks  []menuHook     // shown below a divider; no number shortcuts
	cursor int
	chosen string
	args   []string // arguments for chosen ("run <name>" for hooks)
	quit   bool
}

func (m menuModel) Init() tea.Cmd { return nil }

func (m menuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		keys := m.keys
		if keys == nil {
			keys = config.DefaultKeymap()
		}
		k := key.String()
		switch {
		case k == "ctrl+c" || keys.Matches(config.ScreenMenu, "quit", k):
			m.quit = true
			return m, tea.Quit
		case keys.Matches(config.ScreenMenu, "up", k):
			if m.cursor > 0 {
				m.cursor--
			}
		case keys.Matches(config.ScreenMenu, "down", k):
			if m.cursor < m.total()-1 {
				m.cursor++
			}
		case keys.Matches(config.ScreenMenu, "top", k):
			m.cursor = 0
		case keys.Matches(config.ScreenMenu, "bottom", k):
			m.cursor = m.total() - 1
		case keys.Matches(config.ScreenMenu, "select", k):
			if m.cursor >= len(MenuItems) {
				m.chosen, m.args = "run", []string{m.hooks[m.cursor-len(MenuItems)].Name}
			} else {
				m.chosen = MenuItems[m.cursor].Key
			}
			return m, tea.Quit
		}
		// number shortcuts 1-9 for quick selection, plus '0' for the 10th item.
		if len(key.String()) == 1 {
			c := key.String()[0]
			if c >= '1' && c <= '9' {
				idx := int(c - '1')
				if idx < len(MenuItems) {
					m.chosen = MenuItems[idx].Key
					return m, tea.Quit
				}
			} else if c == '0' {
				if len(MenuItems) >= 10 {
					m.chosen = MenuItems[9].Key
					return m, tea.Quit
				}
			}
		}
	}
	return m, nil
}

func (m menuModel) View() string {
	var sb strings.Builder
	sb.WriteString(style.Title.Render("gito") + style.Dimmed.Render("  TUI git helper") + "\n")
	sb.WriteString(style.Dimmed.Render(i18n.T("menu.prompt")) + "\n\n")

	for i, item := range MenuItems {
		num := style.Dimmed.Render(fmt.Sprintf("%d", i+1))
		line := fmt.Sprintf("%s %-7s %s", item.Icon, item.Key, item.Desc())
		if i == m.cursor {
			sb.WriteString(num + " " + style.Selected.Render("▶ "+line) + "\n")
		} else {
			sb.WriteString(num + " " + style.Normal.Render("  "+line) + "\n")
		}
	}

	if len(m.hooks) > 0 {
		sb.WriteString("\n" + style.Dimmed.Render("  "+i18n.T("menu.hooks_divider")) + "\n")
	}
	for i, h := range m.hooks {
		line := "※ " + h.Title
		if len(MenuItems)+i == m.cursor {
			sb.WriteString("  " + style.Selected.Render("▶ "+line) + "\n")
		} else {
			sb.WriteString("  " + style.Normal.Render("  "+line) + "\n")
		}
	}

	sb.WriteString("\n" + style.Dimmed.Render(i18n.T("menu.hint")))
	return sb.String()
}

// menuHooks lists the hooks visible from the current repository. It only
// reads configuration; nothing is executed. Errors yield an empty list.
func menuHooks() []menuHook {
	if !git.IsRepo() {
		return nil
	}
	deps, err := newHooksDeps()
	if err != nil {
		return nil
	}
	var out []menuHook
	for _, h := range deps.load().Hooks {
		out = append(out, menuHook{Name: h.Hook.Name, Title: hooks.Title(h.Hook)})
	}
	return out
}

// RunMenu shows the interactive launcher and returns the chosen subcommand
// and its arguments, or "" if the user quit without choosing. Registered hooks
// are returned as "run" with the hook name as the argument.
func RunMenu() (string, []string) {
	keys, err := config.LoadKeymap()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	result, err := newProgram(menuModel{keys: keys, hooks: menuHooks()}).Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	final, ok := result.(menuModel)
	if !ok || final.quit {
		return "", nil
	}
	return final.chosen, final.args
}
