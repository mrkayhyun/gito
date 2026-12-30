#!/usr/bin/env bash
#
# update-manifests.sh — regenerate the package manifests in packaging/ for a
# published gito release.
#
# Every file is rebuilt from the release's checksums.txt, so the manifests can
# never drift from the archives GoReleaser uploaded. Run it after the release
# workflow has finished, review the diff and commit it:
#
#   packaging/update-manifests.sh 1.6.0
#
# Environment:
#   CHECKSUMS_FILE  read checksums from this file instead of downloading them
#                   (used by the tests; must be the release's checksums.txt)
#   OUT_DIR         write the manifests here instead of packaging/
#
set -euo pipefail

REPO="mrkayhyun/gito"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT_DIR="${OUT_DIR:-$SCRIPT_DIR}"

die() { printf 'update-manifests: %s\n' "$*" >&2; exit 1; }

[ $# -eq 1 ] || die "usage: $0 <version>   (for example 1.6.0, without the v)"
VERSION="$1"
# The version is interpolated into URLs and file contents; accept plain semver only.
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "version must look like 1.6.0, got '$VERSION'"

BASE_URL="https://github.com/${REPO}/releases/download/v${VERSION}"

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
if [ -n "${CHECKSUMS_FILE:-}" ]; then
  cp "$CHECKSUMS_FILE" "$tmp"
else
  command -v curl >/dev/null 2>&1 || die "curl is required (or set CHECKSUMS_FILE)"
  curl -fsSL "${BASE_URL}/checksums.txt" -o "$tmp" || die "could not download ${BASE_URL}/checksums.txt"
fi

# sha <os> <arch> <ext> prints the SHA-256 of one archive from checksums.txt.
sha() {
  local name="gito_${VERSION}_$1_$2.$3" sum
  sum="$(awk -v n="$name" '$2 == n { print $1 }' "$tmp")"
  [[ "$sum" =~ ^[0-9a-f]{64}$ ]] || die "no SHA-256 for $name in checksums.txt"
  printf '%s' "$sum"
}
upper() { printf '%s' "$1" | tr 'a-f' 'A-F'; }

LINUX_AMD64="$(sha linux amd64 tar.gz)"
LINUX_ARM64="$(sha linux arm64 tar.gz)"
WIN_AMD64="$(sha windows amd64 zip)"
WIN_ARM64="$(sha windows arm64 zip)"

mkdir -p "$OUT_DIR/scoop" "$OUT_DIR/winget" "$OUT_DIR/aur"
if [ "$tmp" -ef "$OUT_DIR/checksums.txt" ]; then :; else cp "$tmp" "$OUT_DIR/checksums.txt"; fi

# ── Scoop (issue #43) ──────────────────────────────────────────────────────────
cat > "$OUT_DIR/scoop/gito.json" <<JSON
{
    "version": "${VERSION}",
    "description": "A fast, subcommand-based Git TUI for people who live in the terminal.",
    "homepage": "https://github.com/${REPO}",
    "license": "MIT",
    "notes": "gito needs Git on your PATH. Run 'gito version' to check the installation.",
    "suggest": {
        "Git": "git"
    },
    "architecture": {
        "64bit": {
            "url": "${BASE_URL}/gito_${VERSION}_windows_amd64.zip",
            "hash": "${WIN_AMD64}"
        },
        "arm64": {
            "url": "${BASE_URL}/gito_${VERSION}_windows_arm64.zip",
            "hash": "${WIN_ARM64}"
        }
    },
    "bin": "gito.exe",
    "checkver": "github",
    "autoupdate": {
        "architecture": {
            "64bit": {
                "url": "https://github.com/${REPO}/releases/download/v\$version/gito_\$version_windows_amd64.zip"
            },
            "arm64": {
                "url": "https://github.com/${REPO}/releases/download/v\$version/gito_\$version_windows_arm64.zip"
            }
        },
        "hash": {
            "url": "\$baseurl/checksums.txt"
        }
    }
}
JSON

# ── winget (issue #46) ─────────────────────────────────────────────────────────
# Copy these three files to manifests/m/mrkayhyun/gito/<version>/ in a fork of
# microsoft/winget-pkgs, run `winget validate` on that folder and open a PR.
WINGET_ID="mrkayhyun.gito"
WINGET_SCHEMA="1.28.0"

cat > "$OUT_DIR/winget/${WINGET_ID}.yaml" <<YAML
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.version.${WINGET_SCHEMA}.schema.json
PackageIdentifier: ${WINGET_ID}
PackageVersion: ${VERSION}
DefaultLocale: en-US
ManifestType: version
ManifestVersion: ${WINGET_SCHEMA}
YAML

cat > "$OUT_DIR/winget/${WINGET_ID}.installer.yaml" <<YAML
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.installer.${WINGET_SCHEMA}.schema.json
PackageIdentifier: ${WINGET_ID}
PackageVersion: ${VERSION}
InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
  - RelativeFilePath: gito.exe
    PortableCommandAlias: gito
Commands:
  - gito
Dependencies:
  PackageDependencies:
    - PackageIdentifier: Git.Git
Installers:
  - Architecture: x64
    InstallerUrl: ${BASE_URL}/gito_${VERSION}_windows_amd64.zip
    InstallerSha256: $(upper "$WIN_AMD64")
  - Architecture: arm64
    InstallerUrl: ${BASE_URL}/gito_${VERSION}_windows_arm64.zip
    InstallerSha256: $(upper "$WIN_ARM64")
ManifestType: installer
ManifestVersion: ${WINGET_SCHEMA}
YAML

cat > "$OUT_DIR/winget/${WINGET_ID}.locale.en-US.yaml" <<YAML
# yaml-language-server: \$schema=https://aka.ms/winget-manifest.defaultLocale.${WINGET_SCHEMA}.schema.json
PackageIdentifier: ${WINGET_ID}
PackageVersion: ${VERSION}
PackageLocale: en-US
Publisher: mrkayhyun
PublisherUrl: https://github.com/mrkayhyun
PublisherSupportUrl: https://github.com/${REPO}/issues
PackageName: gito
PackageUrl: https://github.com/${REPO}
License: MIT
LicenseUrl: https://github.com/${REPO}/blob/main/LICENSE
ShortDescription: A fast, subcommand-based Git TUI for people who live in the terminal.
Tags:
  - git
  - tui
  - terminal
  - cli
ReleaseNotesUrl: https://github.com/${REPO}/releases/tag/v${VERSION}
ManifestType: defaultLocale
ManifestVersion: ${WINGET_SCHEMA}
YAML

# ── AUR (issue #44) ────────────────────────────────────────────────────────────
# "gito-bin" on the AUR already belongs to an unrelated project
# (github.com/AlvaroHoux/gito), so this package uses a different name and
# conflicts with it: both install /usr/bin/gito. The name is provisional until
# the maintainer registers it.
AUR_PKG="gito-tui-bin"
AUR_DESC="A fast, subcommand-based Git TUI for people who live in the terminal"

cat > "$OUT_DIR/aur/PKGBUILD" <<PKG
# Maintainer: mrkayhyun <https://github.com/mrkayhyun>
# Generated by packaging/update-manifests.sh in github.com/${REPO}.
pkgname=${AUR_PKG}
pkgver=${VERSION}
pkgrel=1
pkgdesc="${AUR_DESC}"
arch=('x86_64' 'aarch64')
url="https://github.com/${REPO}"
license=('MIT')
depends=('git')
conflicts=('gito-bin')
# The release binary is already stripped (-s -w) and has no debug info.
options=('!debug' '!strip')
source_x86_64=("\${pkgname}-\${pkgver}-x86_64.tar.gz::${BASE_URL}/gito_${VERSION}_linux_amd64.tar.gz")
source_aarch64=("\${pkgname}-\${pkgver}-aarch64.tar.gz::${BASE_URL}/gito_${VERSION}_linux_arm64.tar.gz")
sha256sums_x86_64=('${LINUX_AMD64}')
sha256sums_aarch64=('${LINUX_ARM64}')

package() {
  install -Dm755 gito "\${pkgdir}/usr/bin/gito"
  install -Dm644 LICENSE "\${pkgdir}/usr/share/licenses/\${pkgname}/LICENSE"
  install -Dm644 README.md "\${pkgdir}/usr/share/doc/\${pkgname}/README.md"
}
PKG

# Same content makepkg --printsrcinfo produces; kept in sync by the tests.
cat > "$OUT_DIR/aur/.SRCINFO" <<SRC
pkgbase = ${AUR_PKG}
	pkgdesc = ${AUR_DESC}
	pkgver = ${VERSION}
	pkgrel = 1
	url = https://github.com/${REPO}
	arch = x86_64
	arch = aarch64
	license = MIT
	depends = git
	conflicts = gito-bin
	options = !debug
	options = !strip
	source_x86_64 = ${AUR_PKG}-${VERSION}-x86_64.tar.gz::${BASE_URL}/gito_${VERSION}_linux_amd64.tar.gz
	sha256sums_x86_64 = ${LINUX_AMD64}
	source_aarch64 = ${AUR_PKG}-${VERSION}-aarch64.tar.gz::${BASE_URL}/gito_${VERSION}_linux_arm64.tar.gz
	sha256sums_aarch64 = ${LINUX_ARM64}

pkgname = ${AUR_PKG}
SRC

printf 'update-manifests: wrote manifests for %s to %s\n' "$VERSION" "$OUT_DIR"
