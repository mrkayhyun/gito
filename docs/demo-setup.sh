#!/usr/bin/env bash
# Run only in the disposable VHS session. All fixture data stays in a temporary directory.
set -eu
demo=$(mktemp -d)
trap 'rm -rf -- "$demo"' EXIT
cd "$demo"
unset NO_COLOR CI GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_CONFIG_GLOBAL GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_CONFIG_COUNT
export XDG_CONFIG_HOME="$demo/.config"
export TERM=xterm-256color COLORTERM=truecolor TZ=UTC
export HOME="$demo" GIT_CONFIG_NOSYSTEM=1 GITO_THEME=dark GITO_LANG=en
export GIT_AUTHOR_DATE='2026-10-06T09:00:00Z' GIT_COMMITTER_DATE='2026-10-06T09:00:00Z'
git init -q -b main
git config user.name Mira
git config user.email mira@example.invalid
printf '%s\n' '# Atlas' > README.md
git add README.md
git commit -qm 'docs: introduce Atlas'
cat > server.toml <<'EOF'
[server]
port = 8080
workers = 4
timeout = 10

[cache]
enabled = true
ttl = 300

[logging]
level = "info"
EOF
git add server.toml
git commit -qm 'feat: configure the HTTP server'
sed 's/timeout = 10/timeout = 30/' server.toml > next && mv next server.toml
git commit -qam 'fix: increase request timeout'
echo '*.log' > .gitignore
git add .gitignore
git commit -qm 'chore: ignore local logs'
echo 'Run locally on port 8080.' >> README.md
git commit -qam 'docs: add local setup'
sed 's/workers = 4/workers = 8/; s/"info"/"debug"/' server.toml > next && mv next server.toml
echo 'Check worker count before release.' > NOTES.md
export PS1='\[\e[1;36m\]atlas\[\e[0m\] $ '
bash --noprofile --norc -i
