# Translation guide

English · [한국어](translation-guide.ko.md)

This guide explains how to add a new UI language (locale) to gito and how to find missing translations. It follows how `internal/i18n` works today. The package has no external files: every message lives in Go maps in [`internal/i18n/messages.go`](../internal/i18n/messages.go).

Currently supported: `en`, `ko`, `ja`, `zh`. English is the canonical set.

## How it works

- **Catalog.** `messages.go` has one `map[string]string` per language (`en`, `ko`, `ja`, `zh`) and a `catalog` map from `Lang` to its table. Keys are stable dotted ids such as `menu.tag` or `err.not_a_repo`.
- **Lookup.** `i18n.T(key)` reads the active language, then falls back to English, then returns the key itself. A gap is therefore visible on screen but never blank. `i18n.Tf(key, args...)` is `T` followed by `fmt.Sprintf`, so keep the `%s` and `%d` verbs of the English text, in a compatible order and count.
- **Detection.** `i18n.Detect()` checks `GITO_LANG`, then `LC_ALL`, `LC_MESSAGES` and `LANG`, and the first non-empty value that `parse` recognizes wins. `parse` lowercases the value and cuts everything after the first `.`, `@`, `_` or `-`, so `ja_JP.UTF-8` and `zh-Hant` become `ja` and `zh`. Unknown values fall back to English.
- **Config override.** The `lang` field in `gito.json` goes through `i18n.SetLang(i18n.Parse(cfg.Lang))` in `main.go`. `SetLang` ignores languages that are not in its `switch`.
- **Config screen.** `gito config` cycles through `config.Languages` (`internal/config/save.go`), and saving validates `lang` against the same list.

## Add a new locale

The example adds German (`de`). Replace the code and the identifier with yours. Use the two-letter ISO 639-1 code.

1. **Open an issue first** (or comment on an existing one) so two people do not translate the same language.
2. **Declare the language in `internal/i18n/i18n.go`.**
   - Add a constant: `De Lang = "de"` next to `En`, `Ko`, `Ja`, `Zh`.
   - Add it to the `case` list in `SetLang`: `case En, Ko, Ja, Zh, De:`.
   - Add a case to `parse`: `case "de": return De, true`.
   - Update the package comment at the top of the file, which lists the supported languages.
3. **Add the table in `internal/i18n/messages.go`.**
   - Register it in `catalog`: `De: de,`.
   - Add `var de = map[string]string{ ... }`. Copy the `en` map and translate the values. Keep the keys and the section comments unchanged.
   - Keep format verbs (`%s`, `%d`) and keyboard hints such as `enter` or `esc` as they are in English. Those are key names, not prose.
   - Every key must exist. For text you cannot translate yet, keep the English value as a placeholder and say so in the PR.
4. **Add the code to `config.Languages`** in `internal/config/save.go`, and to the example list in the `Lang` field comment of `internal/config/config.go`. Without this, `gito config` cannot select the language and saving `"lang": "de"` is rejected as invalid.
5. **Add test cases to `internal/i18n/i18n_test.go`.** Add rows to `TestParse` such as `{"de", De}` and `{"de_DE.UTF-8", De}`. The existing `TestSetLang` and `TestT_ActiveLanguageAndFallback` show how to assert a translated key.
6. **Update the places that list languages.** Search with `grep -rn "en, ko, ja" --include=*.md --include=*.go .` and `grep -rn "ko.*ja.*zh" README.md CONTRIBUTING.md .github`. Today these are:
   - `README.md`: the feature list, the comparison table, the `lang` sentence in the configuration section and the architecture tree.
   - `CONTRIBUTING.md`: the architecture list and the "Strings" step of "Adding a new command" (which says "all four maps").
   - `.github/PULL_REQUEST_TEMPLATE.md`: the locale checklist.
7. **Run the checks** below, then try the language by hand: `GITO_LANG=de go run .`.

Shell completion does not need a change. It lists commands, and their descriptions come from `i18n.T`.

## Check for missing keys

`TestCatalogKeyParity` compares every table in `catalog` with `en`. It fails for each key that a language lacks and for each key that English lacks:

```bash
go test ./internal/i18n/... -run TestCatalogKeyParity -v
```

Each failure names the language and the key, for example `language de is missing key "diff.step_base"`. Keep fixing until it passes. The test is the only tool for this; the T fallback hides gaps at run time by showing English.

To review your translation in the terminal, set `GITO_LANG` (it overrides your system locale) and open the screens:

```bash
GITO_LANG=de go run .
GITO_LANG=de go run . status
```

A raw key on screen (for example `menu.tag`) means the key is missing from both your table and English.

## Test and verify

```bash
gofmt -l .                  # must print nothing
go build ./...
go vet ./...
go test ./internal/i18n/... # parity, parsing, detection, fallback
go test -race ./...         # full suite, as CI runs it
```

The commands above are the ones in [CONTRIBUTING.md](../CONTRIBUTING.md#before-you-open-a-pull-request). Run all of them before you open the PR. `gofmt` also aligns the values in your map, so run `gofmt -w internal/i18n/messages.go` if it lists the file.

## Pull request

- Title with the `feat:` prefix, for example `feat: add German (de) locale`.
- List any keys still in English, so a native speaker can follow up.
- Tick the locale checklist in the PR template.
- Keep translation changes in a PR of their own, apart from code changes.
- Do not edit `CHANGELOG.md`; maintainers add entries at release time.
