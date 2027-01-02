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
  version = "1.8.0";

  src = fetchFromGitHub {
    owner = "mrkayhyun";
    repo = "gito";
    tag = "v${finalAttrs.version}";
    # nix hash path of the unpacked v1.8.0 tarball (see packaging/README.md#nix).
    hash = "sha256-3W2bOalmkjrHgGuCEZ8m5p8x5oZlwoaS1ht8riCXrqs=";
  };

  # nix hash path of `go mod vendor` output for v1.8.0. Not yet confirmed by
  # an actual nix build.
  vendorHash = "sha256-rIfXG84YgIfObW+ZDoAmv7vyejCfJmLIGycxVOlAnHc=";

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
