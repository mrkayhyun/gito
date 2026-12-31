# Draft nixpkgs-style derivation for gito (issue #45).
#
# Build locally:  nix-build packaging/nix
# See packaging/README.md#nix for how the hashes were computed and what is
# still unverified.
{
  lib,
  buildGoModule,
  fetchFromGitHub,
  git,
}:

buildGoModule (finalAttrs: {
  pname = "gito";
  version = "1.6.1";

  src = fetchFromGitHub {
    owner = "mrkayhyun";
    repo = "gito";
    tag = "v${finalAttrs.version}";
    # nix hash path of the unpacked v1.6.1 tarball (see packaging/README.md#nix).
    hash = "sha256-AkDsTqz8zk9VxDuMeHwDZK2DOjCrBsKYID1aiQNH5zA=";
  };

  # nix hash path of `go mod vendor` output for v1.6.1. Not yet confirmed by
  # an actual nix build.
  vendorHash = "sha256-6PYyTa6baT2L86Rn0iZpqZ4ICc56sj+mNIQpEFDYlg4=";

  ldflags = [
    "-s"
    "-w"
    "-X main.version=${finalAttrs.version}"
  ];

  # The git layer is tested against real temporary repositories.
  nativeCheckInputs = [ git ];

  meta = {
    description = "Keyboard-driven Git interface for the terminal";
    homepage = "https://github.com/mrkayhyun/gito";
    changelog = "https://github.com/mrkayhyun/gito/blob/v${finalAttrs.version}/CHANGELOG.md";
    license = lib.licenses.mit;
    mainProgram = "gito";
    platforms = lib.platforms.unix ++ lib.platforms.windows;
  };
})
