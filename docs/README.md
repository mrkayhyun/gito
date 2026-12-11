# docs

`demo.gif` is generated from [`../demo.tape`](../demo.tape) with [VHS](https://github.com/charmbracelet/vhs):

```bash
vhs demo.tape   # run from the repo root; writes docs/demo.gif
```

Commit the regenerated `demo.gif` whenever the UI changes.

[`commands.md`](commands.md) lists the key bindings for every command. Update it when a screen's keys change.

[`ROADMAP.en.md`](ROADMAP.en.md) is the English summary of the roadmap
(the full roadmap, in Korean, is [`ROADMAP.md`](ROADMAP.md)). Update the
summary whenever the Korean roadmap changes.
## Design documents

Design proposals for large roadmap items (written in Korean, to match [`ROADMAP.md`](ROADMAP.md)):

- [`design/conflict-helper.md`](design/conflict-helper.md): conflict resolution helper (rebase, cherry-pick, merge).
- [`design/custom-hooks.md`](design/custom-hooks.md): custom command hooks and their security model.
