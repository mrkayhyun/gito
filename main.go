package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/mrkayhyun/gito/internal/config"
	"github.com/mrkayhyun/gito/internal/git"
	"github.com/mrkayhyun/gito/internal/i18n"
	"github.com/mrkayhyun/gito/internal/style"
	"github.com/mrkayhyun/gito/internal/ui"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	// Resolve the UI language before any output: first from the environment
	// (auto-detection), then let an optional gito.json "lang" field override it.
	i18n.Init()
	cfg := config.Load()
	if cfg.Lang != "" {
		i18n.SetLang(i18n.Parse(cfg.Lang))
	}
	// Colors adapt to the terminal background; GITO_THEME (or gito.json
	// "theme") forces light/dark where detection is unreliable.
	theme := cfg.Theme
	if env := os.Getenv("GITO_THEME"); env != "" {
		theme = env
	}
	if !style.SetTheme(theme) {
		style.SetTheme("auto") // unknown value: fall back to detection
	}

	// No arguments → launch the interactive command picker.
	if len(os.Args) < 2 {
		cmd, args := ui.RunMenu()
		if cmd == "" {
			return // user quit the menu
		}
		dispatch(cmd, args)
		return
	}

	switch os.Args[1] {
	case "help", "-h", "--help":
		printHelp()
	case "version", "--version", "-v":
		fmt.Printf("gito %s\n", version)
	case "menu":
		if cmd, args := ui.RunMenu(); cmd != "" {
			dispatch(cmd, args)
		}
	case "doctor":
		os.Exit(runDoctor(os.Stdout, os.Args[2:], defaultDoctorDeps()))
	case hookNamesCommand:
		writeHookNames(os.Stdout)
	case "completion":
		if err := writeCompletion(os.Stdout, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, style.Failure.Render(i18n.T("completion.usage")))
			os.Exit(1)
		}
	default:
		dispatch(os.Args[1], os.Args[2:])
	}
}

// argCommands lists the subcommands that accept positional arguments; every
// other command rejects them rather than silently ignoring them.
var argCommands = map[string]bool{"log": true, "blame": true, "run": true}

// hookCommands are dispatched like launcher commands but are not MenuItems
// (hooks are listed dynamically by the menu), so isKnown accepts them.
var hookCommands = map[string]bool{"hooks": true, "run": true}

// dispatch runs a subcommand by name. All subcommands require a git repository,
// so it verifies that first and prints a friendly message otherwise.
func dispatch(cmd string, args []string) {
	if !isKnown(cmd) {
		fmt.Fprintln(os.Stderr, style.Failure.Render(i18n.T("err.unknown_command")+cmd)+"\n")
		printHelp()
		os.Exit(1)
	}
	if len(args) > 0 && !argCommands[cmd] {
		fmt.Fprintln(os.Stderr, style.Failure.Render(i18n.Tf("err.no_args", cmd)))
		os.Exit(1)
	}

	// config edits user settings and works outside a git repository.
	if cmd != "config" && !git.IsRepo() {
		fmt.Fprintln(os.Stderr, style.Failure.Render(i18n.T("err.not_a_repo")))
		fmt.Fprintln(os.Stderr, style.Dimmed.Render(i18n.T("err.not_a_repo_hint")))
		os.Exit(1)
	}

	switch cmd {
	case "commit":
		ui.RunCommit()
	case "log":
		ui.RunLog(args)
	case "graph":
		ui.RunGraph()
	case "branch":
		ui.RunBranch()
	case "status":
		ui.RunStatus()
	case "stash":
		ui.RunStash()
	case "tag":
		ui.RunTag()
	case "remote":
		ui.RunRemote()
	case "sync":
		ui.RunSync()
	case "pr":
		ui.RunPR()
	case "diff":
		ui.RunDiff()
	case "reflog":
		ui.RunReflog()
	case "blame":
		ui.RunBlame(args)
	case "rebase":
		ui.RunRebase()
	case "cherry-pick":
		ui.RunCherryPick()
	case "conflict":
		ui.RunConflict()
	case "undo":
		ui.RunUndo()
	case "worktree":
		ui.RunWorktree()
	case "config":
		ui.RunConfig()
	case "hooks":
		ui.RunHooks()
	case "run":
		ui.RunHook(args)
	}
}

func isKnown(cmd string) bool {
	if hookCommands[cmd] {
		return true
	}
	for _, item := range ui.MenuItems {
		if item.Key == cmd {
			return true
		}
	}
	return false
}

func printHelp() {
	var sb strings.Builder
	sb.WriteString("gito - TUI git helper\n\n")
	sb.WriteString("Usage:\n")
	sb.WriteString("  gito            " + i18n.T("help.run_menu") + "\n")
	sb.WriteString("  gito <command>  " + i18n.T("help.run_command") + "\n\n")
	sb.WriteString("Commands:\n")
	for _, item := range ui.MenuItems {
		sb.WriteString(fmt.Sprintf("  gito %-8s %s\n", item.Key, item.Desc()))
	}
	sb.WriteString("\nArguments:\n")
	sb.WriteString("  gito log [option] [path...]  " + i18n.T("help.log_args") + "\n")
	sb.WriteString("  gito blame [file]            " + i18n.T("help.blame_args") + "\n")
	sb.WriteString("  gito run <name>              " + i18n.T("help.run") + "\n")
	sb.WriteString("  gito hooks                   " + i18n.T("help.hooks") + "\n")
	sb.WriteString("\nOther:\n")
	sb.WriteString("  gito doctor     " + i18n.T("help.doctor") + "\n")
	sb.WriteString("  gito completion bash|zsh|fish  " + i18n.T("help.completion") + "\n")
	sb.WriteString("  gito menu       " + i18n.T("help.menu") + "\n")
	sb.WriteString("  gito version    " + i18n.T("help.version") + "\n")
	sb.WriteString("  gito help       " + i18n.T("help.help") + "\n\n")
	sb.WriteString("Config (optional):\n")
	sb.WriteString("  ./gito.json  or  ~/.config/gito/config.json\n")
	sb.WriteString("  { \"lang\": \"en\", \"theme\": \"auto|light|dark\", \"commit_types\": [ {\"key\": \"feat\", \"label\": \"feat  ...\"} ] }\n")
	fmt.Print(sb.String())
}
