# Contributing to gito

Thanks for taking the time. Issues and pull requests are both welcome — a bug
report with a clear reproduction is as useful as a patch.

By participating you agree to the [Code of Conduct](CODE_OF_CONDUCT.md).
For security problems, do **not** open a public issue — follow
[SECURITY.md](SECURITY.md) instead.

## Getting set up

You need Go 1.24+ and git.

```bash
git clone https://github.com/mrkayhyun/gito
cd gito
go build ./...
go test ./...
go run . status      # run a subcommand straight from source
```

To install your working copy onto your PATH, `./install.sh` builds the binary
into `~/.local/bin` and adds a marked PATH block to `~/.zshrc`;
`./install.sh --uninstall` reverses both.

## Before you open a pull request

Everything CI enforces, you can run locally:

```bash
gofmt -l .              # must print nothing
go build ./...
go vet ./...
go test -race ./...
```

CI additionally runs [gosec](https://github.com/securego/gosec) with `G204`
excluded, and a `go install github.com/mrkayhyun/gito@<sha>` smoke test that
proves the module is installable at its declared path.

## Architecture

The shape of the codebase is deliberately repetitive — the consistency is the
point, and it is what makes a new command easy to add.

```
main.go              subcommand dispatch + help text
internal/git/        git wrappers — exec `git`, parse output. no TUI code.
internal/ui/         one Bubble Tea model per command
internal/i18n/       message catalog (en, ko, ja, zh) + locale detection
internal/style/      shared lipgloss styles
internal/config/     ~/.config/gito/config.json
```

Two rules keep the layers honest:

- `internal/git` never imports Bubble Tea or lipgloss. It returns data and
  errors; it does not render.
- `internal/ui` never calls `exec` directly. Every git invocation goes through
  `internal/git` so that validation and the `--end-of-options` guards live in
  exactly one place.

### Adding a new command

`tag` is the worked example below. Names in `code` are real; swap `Tag` and
`tag` for your command. `stash.go` is a simpler template if you only need a
list and a detail view.

1. **Git wrapper and tests, in `internal/git`.** Add exported functions that
   run `git` and return data or an error, as `GetTags`, `CreateTag`,
   `DeleteTag` and `ShowTag` do in `git.go`. Validate user-supplied names with
   `ValidateRefName` and follow the rules in
   [Working with git arguments](#working-with-git-arguments). Test them against
   a real temporary repository: `setupRepo(t)` (defined in `tag_test.go`)
   creates a repo with one commit and chdirs into it, and `run(t, dir, args...)`
   runs git inside it. See `TestTagLifecycle` in `internal/git/tag_test.go`.
2. **Model in `internal/ui`.** Create `internal/ui/tag.go` with a `tagModel`
   struct that implements `Init`, `Update` and `View`, plus an exported
   `RunTag()` that builds the model and starts `tea.NewProgram(m,
   tea.WithAltScreen())`. Follow the layout of `tag.go`:
   - a pane enum (`tagPaneList`, `tagPaneShow`, `tagPaneCreate`) and one
     `updateXxx` method per pane, called from `Update`;
   - `tea.Cmd` helpers such as `doTagLoad()` that call `internal/git` and
     return messages (`tagListMsg`, `tagErrMsg`, `tagShowMsg`). The UI never
     runs `exec` itself.
3. **Strings in `internal/i18n/messages.go`.** Add a `menu.<name>` key for the
   launcher description and one `<name>.*` key per user-facing string (for tag:
   `menu.tag`, `tag.hint_list`, `tag.none`, `tag.created`). Add each key to
   all four maps: `en`, `ko`, `ja` and `zh`. Read them with `i18n.T(key)`, or
   `i18n.Tf(key, args...)` when the string contains `%s`. A key missing from a
   locale falls back to English and then to the key itself, so gaps are
   visible but not fatal.
4. **Menu entry in `internal/ui/menu.go`.** Append a `MenuItem` to `MenuItems`:
   `{"tag", "⌂", "menu.tag"}` is the subcommand name, an icon, and the
   description key from step 3. The launcher, `gito help`, `isKnown` in
   `main.go` and shell completion (`completion.go`) all read `MenuItems`, so
   none of them need a separate edit. The order sets the number shortcuts: 1
   to 9 select the first nine items and 0 selects the tenth.
5. **Dispatch in `main.go`.** Add a case to the `switch cmd` in `dispatch`:
   `case "tag": ui.RunTag()`. Without it the command is listed but does
   nothing. Commands reject positional arguments unless they are in
   `argCommands` (currently `log` and `blame`).
6. **UI tests in `internal/ui`.** Add `tag_test.go`. Build the model by hand
   (`newTagListModel()` returns a `tagModel` on the list pane with fixed
   entries), then drive `Update` with the helpers in `uitest_test.go`
   (`keyMsg`, `enterKey`, `escKey`, `ctrlCKey`) and assert on the returned
   model and on `View()`. This tests key handling and rendering without a git
   repository. `menu_test.go` already covers `MenuItems`, and
   `completion_test.go` checks that completion lists every item.
7. **Run the checks** from [Before you open a pull request](#before-you-open-a-pull-request),
   then run `go run . <name>` once by hand.

If you only speak one of the four locales, add English text for the rest and
say so in the PR. A native speaker can follow up, and that is much better than
a missing key.

To add a whole new language, see the [translation guide](docs/translation-guide.md).

### Working with git arguments

This is the one area where a careless change has security consequences, so it
has its own rules — the reasoning is in [SECURITY.md](SECURITY.md#threat-model).

- Never build a shell string. Always pass an argument slice to `exec.Command`.
- Pass `--end-of-options` before any user-influenced ref, and `--` before any
  pathspec.
- Run user-supplied branch and tag names through `git.ValidateRefName` before
  they reach a command that creates or moves a ref.

### Destructive operations

Commands that can lose work (branch delete, stash drop, hard restore, tag
delete) must go through a confirmation step, and the confirm UI must accept
`esc` to cancel. A new destructive command without a confirm will be asked to
add one in review.

## Roadmap

Looking for something to work on? See the [roadmap](docs/ROADMAP.en.md) (an English summary of the
Korean [full roadmap](docs/ROADMAP.md)) for prioritized items with rough sizes and acceptance hints. Open an
issue to agree on the approach before starting a larger item.

## Commits and pull requests

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/)
— `feat:`, `fix:`, `docs:`, `chore:`, `ci:`, `test:`, `refactor:`. This is not
cosmetic: `.goreleaser.yaml` groups the release changelog by these prefixes, and
`docs:`/`chore:`/`ci:`/`test:` are filtered out of it entirely.

Keep a PR to one logical change, describe what you changed and how you verified
it, and mention any locale strings you could not translate. Small PRs get
reviewed faster.

## Releases

Maintainers only. Releases are tag-driven: pushing a `vX.Y.Z` tag triggers
`.github/workflows/release.yml`, which runs GoReleaser to build the
cross-platform archives, publish the GitHub release, and push the Homebrew
formula to `mrkayhyun/homebrew-tap`.

### Release cadence and changelog

We aim for a release every 4 to 6 weeks, or sooner for a security fix. User-facing
changes are recorded in [CHANGELOG.md](CHANGELOG.md) under `## [Unreleased]` in
the same PR that makes the change (`feat:` and `fix:` changes; `docs:`, `test:`,
`chore:` and `ci:` are skipped, matching the filters in `.goreleaser.yaml`). To
cut a release, a maintainer renames `Unreleased` to the new version and date,
adds a fresh empty `Unreleased` section, updates the compare links at the bottom,
and then pushes the tag. GoReleaser generates the GitHub release notes from the
same commits.
