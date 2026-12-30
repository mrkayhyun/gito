#!/usr/bin/env bash
#
# install.sh — build gito from this repo and install it locally for zsh.
#
# What it does:
#   1. Builds the gito binary (with the version stamped from git).
#   2. Installs it to an install dir (default: ~/.local/bin).
#   3. Ensures that dir is on your PATH via a marked block in ~/.zshrc
#      (idempotent — running it again won't duplicate anything).
#
# Usage:
#   ./install.sh                 # build + install to ~/.local/bin
#   INSTALL_DIR=/usr/local/bin ./install.sh
#   ./install.sh --uninstall     # remove binary + the ~/.zshrc block
#
set -euo pipefail

# ── config ────────────────────────────────────────────────────────────────────
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
ZSHRC="${ZSHRC:-$HOME/.zshrc}"
BIN_NAME="gito"
MARK_BEGIN="# >>> gito installer >>>"
MARK_END="# <<< gito installer <<<"

# ── pretty output ───────────────────────────────────────────────────────────────
info()  { printf '\033[0;36m•\033[0m %s\n' "$*"; }
ok()    { printf '\033[0;32m✓\033[0m %s\n' "$*"; }
warn()  { printf '\033[0;33m!\033[0m %s\n' "$*"; }
die()   { printf '\033[0;31m✗ %s\033[0m\n' "$*" >&2; exit 1; }

# ── validate caller-supplied paths ──────────────────────────────────────────────
# INSTALL_DIR and ZSHRC are environment variables the caller controls. INSTALL_DIR
# is interpolated into a PATH line written to ~/.zshrc (export PATH="$INSTALL_DIR:…"),
# so a value containing a double-quote or a newline would break out of that line and
# inject arbitrary shell into the rc file. Reject those before any write. This is the
# "INSTALL_DIR/ZSHRC cause a write outside the intended file" scenario in SECURITY.md.
reject_unsafe_path() {
  local label="$1" value="$2"
  # A newline in the value can only be a break-out attempt for a single-line write.
  case "$value" in
    *$'\n'*) die "$label must not contain a newline" ;;
  esac
  # INSTALL_DIR lands inside a double-quoted shell string; a double quote escapes it.
  if [ "$label" = "INSTALL_DIR" ]; then
    case "$value" in
      *'"'*)  die "INSTALL_DIR must not contain a double-quote character" ;;
      *'`'*)  die "INSTALL_DIR must not contain a backtick" ;;
      *'$('*) die "INSTALL_DIR must not contain a command substitution" ;;
    esac
  fi
}
reject_unsafe_path "INSTALL_DIR" "$INSTALL_DIR"
reject_unsafe_path "ZSHRC" "$ZSHRC"

# ── uninstall ─────────────────────────────────────────────────────────────────
uninstall() {
  if [ -f "$INSTALL_DIR/$BIN_NAME" ]; then
    rm -f "$INSTALL_DIR/$BIN_NAME"
    ok "removed $INSTALL_DIR/$BIN_NAME"
  else
    warn "no binary at $INSTALL_DIR/$BIN_NAME"
  fi
  if [ -f "$ZSHRC" ] && grep -qF "$MARK_BEGIN" "$ZSHRC"; then
    # Delete the marked block. Lines after a begin marker are held back until
    # the end marker is seen; if it never comes (the user edited it away),
    # they are printed unchanged so nothing after the marker is lost.
    tmp="$(mktemp)"
    awk -v b="$MARK_BEGIN" -v e="$MARK_END" '
      !skip && $0==b {skip=1; held=$0 "\n"; next}
      skip && $0==e  {skip=0; held=""; next}
      skip           {held=held $0 "\n"; next}
                     {print}
      END            {if (skip) printf "%s", held}
    ' "$ZSHRC" > "$tmp" || { rm -f "$tmp"; die "could not rewrite $ZSHRC"; }
    if cmp -s "$tmp" "$ZSHRC"; then
      warn "$ZSHRC has a gito begin marker without an end marker; left unchanged"
    else
      # Copy the content back instead of renaming, so a symlinked rc file
      # stays a symlink and the file keeps its owner and permissions.
      cat "$tmp" > "$ZSHRC"
      ok "removed gito PATH block from $ZSHRC"
    fi
    rm -f "$tmp"
  fi
  info "done. open a new terminal (or 'source $ZSHRC') to apply."
  exit 0
}

[ "${1:-}" = "--uninstall" ] && uninstall

# ── preflight ─────────────────────────────────────────────────────────────────
command -v go >/dev/null 2>&1 || die "Go toolchain not found. Install Go first: https://go.dev/dl/"

cd "$SCRIPT_DIR"
[ -f go.mod ] || die "go.mod not found in $SCRIPT_DIR — run this from the gito repo."

# version: prefer an exact tag, else <tag>-<n>-g<hash>, else short hash, else 'dev'
VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"

# ── build ─────────────────────────────────────────────────────────────────────
info "building $BIN_NAME ($VERSION)"
mkdir -p "$INSTALL_DIR"
CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=$VERSION" \
  -o "$INSTALL_DIR/$BIN_NAME" .
ok "installed → $INSTALL_DIR/$BIN_NAME"

# ── ensure PATH in ~/.zshrc (idempotent) ───────────────────────────────────────
if grep -qF "$MARK_BEGIN" "$ZSHRC" 2>/dev/null; then
  ok "$ZSHRC already contains the gito PATH block (left unchanged)"
else
  {
    printf '\n%s\n' "$MARK_BEGIN"
    printf 'export PATH="%s:$PATH"\n' "$INSTALL_DIR"
    printf '%s\n' "$MARK_END"
  } >> "$ZSHRC"
  ok "added PATH block to $ZSHRC"
fi

# ── done ────────────────────────────────────────────────────────────────────────
echo
if command -v "$BIN_NAME" >/dev/null 2>&1 && [ "$(command -v "$BIN_NAME")" = "$INSTALL_DIR/$BIN_NAME" ]; then
  ok "gito is on your PATH: $("$BIN_NAME" version)"
else
  warn "gito installed, but not yet on the PATH of THIS shell."
  info "run:  source $ZSHRC   (or open a new terminal)"
fi
echo
info "try it:  gito            # launcher menu"
info "         gito status     # or a specific command"
