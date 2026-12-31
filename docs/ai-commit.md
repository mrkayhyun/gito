# AI-assisted commit messages (OrcaRouter)

`gito commit` can optionally generate a Conventional Commit suggestion from the **staged diff** using OrcaRouter.

This feature is opt-in. Existing local/manual Git workflows are unchanged when no OrcaRouter API key is configured.

## Setup

```bash
export ORCAROUTER_API_KEY="..."
```

Optional overrides:

```bash
export GITO_AI_MODEL="orcarouter/auto"
export ORCAROUTER_BASE_URL="https://api.orcarouter.ai/v1"
```

## Other providers

OrcaRouter is the default. To use any OpenAI-compatible endpoint (OpenAI, Ollama, LM Studio), set:

```bash
export GITO_AI_PROVIDER="openai"
export GITO_AI_BASE_URL="http://localhost:11434/v1"
export GITO_AI_MODEL="llama3"
export GITO_AI_API_KEY="..."   # optional for local servers
```

New providers implement the `ai.Provider` interface in `internal/ai`.

## Usage

Stage the exact changes you want the model to inspect, then run:

```bash
git add <files>
gito commit
```

On the commit type screen press `a` to generate a suggestion. gito fills the commit type, scope, subject, and body, then shows the normal confirmation screen.

- `y` / `enter`: commit the suggestion
- `e`: edit it manually
- `r`: regenerate with OrcaRouter
- `n`: cancel

### Pull request drafts

The same provider can write a pull request title and description. In the new pull request form of [`gito pr`](commands.md#pr), press `ctrl+g`. gito sends the subjects of the commits since the base branch and the diff against it (`git diff <base>...HEAD`), with the redaction and size cap described below. Nothing is sent until you press `ctrl+g`. Without a provider, `ctrl+g` builds the body from the commit list without any network request.

## Privacy and cost

For a commit message, only the output of `git diff --cached` is sent. Unstaged and untracked changes are not included. For a pull request draft, the commit subjects and the diff against the base branch are sent.

Review staged changes before using AI generation. A staged diff can contain source code, credentials, customer data, or other sensitive information. API usage may incur charges according to your OrcaRouter account and selected model.

For latency and cost control, gito truncates very large staged diffs (over 60 KB) before sending them to the model and appends a note such as `[diff truncated by gito: first 61440 of 90210 bytes sent]`.

### Secret redaction

Before sending, gito replaces strings that look like secrets with `[REDACTED]`. This is on by default and applies to every provider. It covers:

- AWS access key IDs (`AKIA...`, `ASIA...`)
- GitHub tokens (`ghp_`, `gho_`, `ghu_`, `ghs_`, `ghr_`, `github_pat_`)
- private key blocks (`-----BEGIN ... PRIVATE KEY-----`)
- JWT-like strings (`eyJ...` with three parts) and `Bearer` values
- values assigned to names containing `password`, `secret`, `token`, `api_key`, `access_key` or `private_key` (`name=value`, `name: value`, `"name": "value"`)

**Redaction is best-effort, not a guarantee.** It matches known shapes only. A secret in another format, or a short or unlabeled value, is sent as is. It can also hide harmless text that looks like a secret, which may make a suggestion less precise. Keep reviewing what you stage.

To send the full diff without redaction (an explicit opt-in; the size cap still applies), use either:

```bash
export GITO_AI_FULL_DIFF=1          # also accepts true, yes, on
```

```json
{ "ai": { "send_full_diff": true } }
```

The JSON goes in `~/.config/gito/config.json` only. A repository's `gito.json` cannot turn redaction off, because a cloned repository could otherwise switch it off for you. `gito config` leaves the `ai` section as it is. The preview of the exact text before sending is not available in the UI yet (see the roadmap, G1).
