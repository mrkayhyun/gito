# docs

## Record the demo

Install [VHS 2](https://github.com/charmbracelet/vhs), FFmpeg, Go, Git and Bash. From the repository root, build this checkout and put the resulting binary first on the recording's `PATH` so an older installed gito cannot appear in the GIF.

```bash
go build -o gito .
vhs validate demo.tape
PATH="$PWD:$PATH" vhs demo.tape
```

[`demo.tape`](../demo.tape) runs [a disposable example](demo-setup.sh) in a temporary repository. Check that only the logging hunk is staged, that searching for `timeout` finds one of five commits, and that the patch opens. Commit [the GIF](demo.gif) with the tape whenever the UI changes.

## Guides

[`ROADMAP.en.md`](ROADMAP.en.md) is the English summary of the Korean [`ROADMAP.md`](ROADMAP.md).

[`commands.md`](commands.md) lists the key bindings for every command. Update it when a screen's keys change.

[`destructive-actions.md`](destructive-actions.md) lists every action that can lose work and how it is confirmed.

[`translation-guide.md`](translation-guide.md) explains how to add a UI language and check for missing translations. [한국어 번역 가이드](translation-guide.ko.md)

## Release notes

Hand-written highlights and upgrade notes for upcoming releases live in [`release/`](release/), starting with the [v1.6.0 draft](release/v1.6.0.md). The full list of changes stays in [`CHANGELOG.md`](../CHANGELOG.md).

## Design documents

Design proposals for large roadmap items (written in Korean, to match [`ROADMAP.md`](ROADMAP.md)):

- [`design/conflict-helper.md`](design/conflict-helper.md): conflict resolution helper (rebase, cherry-pick, merge).
- [`design/custom-hooks.md`](design/custom-hooks.md): custom command hooks and their security model.
