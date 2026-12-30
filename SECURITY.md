# Security Policy

## Supported versions

gito is a single-binary CLI with no server component. Only the latest released
version receives security fixes. Please upgrade before reporting an issue.

| Version | Supported |
| ------- | --------- |
| latest release | ✅ |
| older releases | ❌ |

## Reporting a vulnerability

Please **do not** open a public issue for a security problem.

Use GitHub's private reporting instead:
[**Report a vulnerability**](https://github.com/mrkayhyun/gito/security/advisories/new).

If private reporting is unavailable to you, email **mrkayhyun@gmail.com** with
`[gito security]` in the subject.

Please include:

- the gito version (`gito version`) and OS/arch,
- the `git` version (`git --version`),
- a minimal reproduction — ideally the exact ref name, path, or repository
  state that triggers the behaviour,
- what you believe an attacker gains.

**Response expectations.** This is a small volunteer-maintained project, so
please treat these as good-faith targets rather than guarantees: an
acknowledgement within 7 days, an assessment within 14 days, and a fix released
before public disclosure where the report is confirmed. Reporters are credited
in the release notes unless they ask otherwise.

## Threat model

gito is a TUI wrapper that builds argument lists and executes the system `git`
binary. It does not open sockets, does not phone home, and holds no credentials
of its own. The realistic attack surface is therefore narrow and specific:

### 1. Argument construction for `git` (primary surface)

Every git operation is an `exec.Command("git", ...)` call with an explicitly
constructed argument slice — gito never builds a shell string, so there is no
shell metacharacter interpretation and no `sh -c` involved. The residual risk is
**option injection**: a value that reaches git in argument position but begins
with `-` would be parsed as a flag rather than as data.

Three mitigations apply, and they are defence in depth rather than alternatives:

- **`--end-of-options`** is passed before user-influenced ref arguments
  (`git checkout --end-of-options <name>`, `git show --end-of-options <hash>`,
  and similar), so git treats what follows as an operand regardless of content.
- **`--`** separates options from pathspecs on path-taking commands
  (`git add -- <path>`, `git restore -- <path>`).
- **`ValidateRefName`** (`internal/git/validate.go`) rejects names that are
  empty, begin with `-`, contain whitespace or ASCII control characters, contain
  git ref metacharacters (`..`, `@{`, `~`, `^`, `:`, `?`, `*`, `[`, `\`), start
  or end with `/`, end with `.lock`, or have a path component starting with `.`.
  It is a pure function with unit tests in `validate_test.go`.

Reports we are especially interested in: **a code path that passes a
user-controlled value to git without either `--end-of-options`/`--` or
`ValidateRefName`.** Not every call site needs all three, but a ref-accepting
path that has none of them is a bug worth reporting.

Note that gosec's **G204** (subprocess launched with variable arguments) is
excluded in CI. That exclusion is deliberate and documented inline in
`.github/workflows/ci.yml`: gito's entire purpose is to exec `git` with
constructed arguments, so G204 fires on essentially every call site and cannot
distinguish the guarded ones. All other gosec rules remain active. If you
believe the exclusion is masking a genuine finding, say so in your report — that
is a legitimate thing to challenge.

### 2. `install.sh` modifying shell configuration

`install.sh` builds the binary, installs it to `INSTALL_DIR` (default
`~/.local/bin`), and **appends a PATH block to `~/.zshrc`** between
`# >>> gito installer >>>` / `# <<< gito installer <<<` markers. Writing to a
user's shell rc file is a genuinely sensitive operation, so it is in scope:

- the block is idempotent (re-running does not duplicate it) and
  `./install.sh --uninstall` removes both the binary and the block;
- `INSTALL_DIR` and `ZSHRC` are caller-supplied environment variables — a
  scenario where they cause a write outside the intended file, or where the
  marker-block `awk` rewrite corrupts or truncates an existing `~/.zshrc`, is a
  valid report;
- the script requires a local Go toolchain and is intended to be run from a
  checked-out clone that the user has already inspected. We do not publish a
  `curl | sh` one-liner, and adding one is not planned.

### 3. Rendering untrusted repository content

gito renders git output — commit messages, branch names, diffs, blame output,
author names — into a terminal. Repository content is attacker-controllable in
the case of a cloned hostile repository. Terminal escape sequences that survive
rendering and alter terminal state, spoof UI chrome, or affect the clipboard
integration are in scope.

### 4. Custom hooks (user-defined commands)

Hooks run external commands that you register in a config file, so this is the
one place where gito executes something other than `git`. A hook runs only when
you select it from the launcher menu or run `gito run <name>`. Nothing runs at
startup, while loading config, or on a git event. The command runs with your
privileges.

- **No shell.** `command` and `args` are passed to `exec.Command` as an argument
  slice. Placeholders (`{repo}`, `{branch}`, `{head}`) are substituted into
  single arguments only, and a substituted value that begins with `-` is
  rejected.
- **User hooks are trusted, repository hooks are not.** Hooks in
  `~/.config/gito/config.json` are your own. Hooks in a repository's `gito.json`
  are ignored unless `hooks_policy.allow_repo_hooks` is `true` in your user
  config (a `hooks_policy` in `gito.json` has no effect), and each repository
  must also be trusted from `gito hooks` (`t`). Repository hooks always ask for
  confirmation, and a shell interpreter with `-c`-style options is rejected
  for them. That check is a heuristic and can be bypassed, for example by a
  wrapper script.
- **Trust covers only the hooks section.** Trust is stored in
  `~/.config/gito/trusted-hooks.json` as the repository path plus the SHA-256 of
  the normalized `hooks` section. If that section changes, trust is dropped and
  you are asked again. **The contents of the files a hook points to are not
  verified.** If you trust a hook that runs `./scripts/x.sh`, a later
  `git pull` can change what that script does without a new approval. Review
  the scripts, not only the hook definition.
- **No sandbox.** gito does not use containers, seccomp or similar. An approved
  hook can do anything your account can do.
- **Limited environment.** The child process gets a small allowlist (`PATH`,
  `HOME`, `LANG`, `LC_*`, `TERM`, `TMPDIR`, `USER`, and the Windows equivalents)
  plus `GITO_*` variables. Variables such as `ORCAROUTER_API_KEY`,
  `GITO_AI_API_KEY` and names ending in `_TOKEN`, `_SECRET`, `_KEY` or
  `_PASSWORD` are not passed unless you list them in a user hook's
  `env_passthrough`. Repository hooks cannot use `env_passthrough` or set
  `PATH`, `IFS`, `LD_*`, `DYLD_*`, `GIT_*`, `GITO_*`, or variables that make a
  shell or interpreter load other code (`BASH_ENV`, `ENV`, `NODE_OPTIONS`,
  `PYTHONPATH`, `PERL5OPT`, `RUBYOPT`, `JAVA_TOOL_OPTIONS` and similar; the full
  list is in `internal/config/hooks.go`). The trust and confirmation screens
  show each hook's `env` and `cwd`.
- **Resource limits (`output: "capture"`).** Default timeout is 60 seconds
  (`timeout_sec`, at most 600). Captured output is capped at 1 MiB and the rest
  is discarded. On timeout or cancel (`esc`), the whole process tree is killed
  (process group on POSIX, `taskkill /T /F` on Windows). Displayed output has
  terminal control characters stripped.
- **Terminal mode has no timeout.** With `output: "terminal"` the hook owns the
  terminal until it exits, and gito can neither time it out nor cancel it. Output
  is not captured or sanitized by gito.

In scope: a way to run a repository hook without the opt-in and trust, a trust
bypass that survives a change to the `hooks` section, shell interpretation of
arguments, leaking a filtered environment variable to a hook, or unsanitized
output reaching the terminal in capture mode. Out of scope: what an approved
hook or the script it calls does with your privileges.

### Out of scope

- Vulnerabilities in `git` itself — report those to the git project.
- Vulnerabilities in Go module dependencies with no gito-specific exploit path;
  Dependabot already tracks these (`.github/dependabot.yml`). A dependency
  advisory that *is* reachable through gito is in scope, so do report it.
- Anything requiring an attacker to already have write access to your shell,
  your `PATH`, your `~/.gitconfig`, or the gito binary itself.
- Destructive-but-intended behaviour. gito performs real git operations,
  including ones that lose work (branch delete, stash drop, hard restore).
  Confirmation prompts are a UX guard, not a security boundary. A *missing*
  confirmation on a destructive action is a valid bug report — please file it as
  a normal issue rather than a security advisory.
