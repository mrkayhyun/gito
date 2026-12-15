# docs

`demo.gif` is generated from [`../demo.tape`](../demo.tape) with [VHS](https://github.com/charmbracelet/vhs):

```bash
vhs demo.tape   # run from the repo root; writes docs/demo.gif
```

Commit the regenerated `demo.gif` whenever the UI changes.

[`ROADMAP.en.md`](ROADMAP.en.md) is the English summary of the Korean [`ROADMAP.md`](ROADMAP.md).

[`commands.md`](commands.md) lists the key bindings for every command. Update it when a screen's keys change.

[`translation-guide.md`](translation-guide.md) explains how to add a UI language and check for missing translations. [한국어 번역 가이드](translation-guide.ko.md)

## Design documents

Design proposals for large roadmap items (written in Korean, to match [`ROADMAP.md`](ROADMAP.md)):

- [`design/conflict-helper.md`](design/conflict-helper.md): conflict resolution helper (rebase, cherry-pick, merge).
- [`design/custom-hooks.md`](design/custom-hooks.md): custom command hooks and their security model.
