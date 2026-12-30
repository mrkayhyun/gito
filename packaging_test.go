package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The manifests in packaging/ point package managers at release archives by
// name and SHA-256. A typo in either installs nothing or, worse, fails only on
// the user's machine. These tests pin the files to the copy of the release's
// checksums.txt they were generated from, and to the archive names GoReleaser
// produces.

const releaseBase = "https://github.com/mrkayhyun/gito/releases/download/v"

// readChecksums parses packaging/checksums.txt ("<sha256>  <file>" per line).
func readChecksums(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(filepath.Join("packaging", "checksums.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sums := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		sums[fields[1]] = fields[0]
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(sums) == 0 {
		t.Fatal("packaging/checksums.txt has no entries")
	}
	return sums
}

type scoopManifest struct {
	Version      string `json:"version"`
	Bin          string `json:"bin"`
	Architecture map[string]struct {
		URL  string `json:"url"`
		Hash string `json:"hash"`
	} `json:"architecture"`
}

func readScoop(t *testing.T) scoopManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("packaging", "scoop", "gito.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m scoopManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("scoop manifest is not valid JSON: %v", err)
	}
	return m
}

// yamlValues returns every value of a top-level or list-item "key: value" line.
func yamlValues(t *testing.T, path, key string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if v, ok := strings.CutPrefix(line, key+":"); ok {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

func TestGoReleaserArchiveNameMatchesManifests(t *testing.T) {
	data, err := os.ReadFile(".goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// The manifests hard-code gito_<version>_<os>_<arch>.<ext>. If the archive
	// name template changes, regenerate them with packaging/update-manifests.sh
	// after updating the script.
	const tmpl = "{{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}"
	if !strings.Contains(string(data), tmpl) {
		t.Fatalf(".goreleaser.yaml no longer uses the archive name %q that packaging/ relies on", tmpl)
	}
}

func TestScoopManifestMatchesChecksums(t *testing.T) {
	sums := readChecksums(t)
	m := readScoop(t)
	if m.Bin != "gito.exe" {
		t.Errorf("bin = %q, want gito.exe", m.Bin)
	}
	for arch, goarch := range map[string]string{"64bit": "amd64", "arm64": "arm64"} {
		entry, ok := m.Architecture[arch]
		if !ok {
			t.Errorf("scoop manifest has no %s entry", arch)
			continue
		}
		name := "gito_" + m.Version + "_windows_" + goarch + ".zip"
		if want := releaseBase + m.Version + "/" + name; entry.URL != want {
			t.Errorf("%s url = %q, want %q", arch, entry.URL, want)
		}
		if want := sums[name]; want == "" || entry.Hash != want {
			t.Errorf("%s hash = %q, want %q from checksums.txt", arch, entry.Hash, want)
		}
	}
}

func TestWingetManifestsMatchChecksums(t *testing.T) {
	sums := readChecksums(t)
	version := readScoop(t).Version
	dir := filepath.Join("packaging", "winget")
	files := []string{"mrkayhyun.gito.yaml", "mrkayhyun.gito.installer.yaml", "mrkayhyun.gito.locale.en-US.yaml"}
	for _, f := range files {
		path := filepath.Join(dir, f)
		// The first match is the top-level key; the installer manifest also
		// names Git.Git as a dependency further down.
		if got := yamlValues(t, path, "PackageIdentifier"); len(got) == 0 || got[0] != "mrkayhyun.gito" {
			t.Errorf("%s: PackageIdentifier = %v", f, got)
		}
		if got := yamlValues(t, path, "PackageVersion"); len(got) != 1 || got[0] != version {
			t.Errorf("%s: PackageVersion = %v, want %s (same as the Scoop manifest)", f, got, version)
		}
	}

	installer := filepath.Join(dir, "mrkayhyun.gito.installer.yaml")
	urls := yamlValues(t, installer, "InstallerUrl")
	hashes := yamlValues(t, installer, "InstallerSha256")
	if len(urls) != 2 || len(hashes) != 2 {
		t.Fatalf("want 2 installers, got %d urls and %d hashes", len(urls), len(hashes))
	}
	for i, goarch := range []string{"amd64", "arm64"} {
		name := "gito_" + version + "_windows_" + goarch + ".zip"
		if want := releaseBase + version + "/" + name; urls[i] != want {
			t.Errorf("installer %d url = %q, want %q", i, urls[i], want)
		}
		if want := strings.ToUpper(sums[name]); want == "" || hashes[i] != want {
			t.Errorf("installer %d sha256 = %q, want %q", i, hashes[i], want)
		}
	}
}

func bashOrSkip(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("update-manifests.sh is a maintainer script run on macOS or Linux")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	return bash
}

// TestUpdateManifestsReproducesCommittedFiles regenerates every manifest from
// packaging/checksums.txt and requires the result to equal the committed files,
// so hand edits that the script would overwrite are caught here.
func TestUpdateManifestsReproducesCommittedFiles(t *testing.T) {
	bash := bashOrSkip(t)
	out := t.TempDir()
	cmd := exec.Command(bash, filepath.Join("packaging", "update-manifests.sh"), readScoop(t).Version)
	cmd.Env = append(os.Environ(),
		"CHECKSUMS_FILE="+filepath.Join("packaging", "checksums.txt"),
		"OUT_DIR="+out,
	)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("update-manifests.sh failed: %v\n%s", err, b)
	}
	n := 0
	err := filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(out, path)
		got, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		want, err := os.ReadFile(filepath.Join("packaging", rel))
		if err != nil {
			t.Errorf("script writes %s, which is not committed: %v", rel, err)
			return nil
		}
		if string(got) != string(want) {
			t.Errorf("packaging/%s differs from what update-manifests.sh generates; rerun the script instead of editing by hand", rel)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("update-manifests.sh wrote no files")
	}
}

func TestUpdateManifestsRejectsUnsafeVersion(t *testing.T) {
	bash := bashOrSkip(t)
	for _, v := range []string{"", "v1.6.0", "1.6", "1.6.0;touch x", "1.6.0\n"} {
		cmd := exec.Command(bash, filepath.Join("packaging", "update-manifests.sh"), v)
		cmd.Env = append(os.Environ(),
			"CHECKSUMS_FILE="+filepath.Join("packaging", "checksums.txt"),
			"OUT_DIR="+t.TempDir(),
		)
		if err := cmd.Run(); err == nil {
			t.Errorf("version %q was accepted", v)
		}
	}
}

func TestAURPackageMatchesChecksums(t *testing.T) {
	sums := readChecksums(t)
	version := readScoop(t).Version
	data, err := os.ReadFile(filepath.Join("packaging", "aur", ".SRCINFO"))
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string][]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), " = "); ok {
			fields[k] = append(fields[k], v)
		}
	}
	if got := fields["pkgver"]; len(got) != 1 || got[0] != version {
		t.Errorf("pkgver = %v, want %s (same as the Scoop manifest)", got, version)
	}
	// gito-bin on the AUR is an unrelated project that also installs /usr/bin/gito.
	if got := fields["conflicts"]; len(got) != 1 || got[0] != "gito-bin" {
		t.Errorf("conflicts = %v, want [gito-bin]", got)
	}
	for arch, goarch := range map[string]string{"x86_64": "amd64", "aarch64": "arm64"} {
		name := "gito_" + version + "_linux_" + goarch + ".tar.gz"
		src := fields["source_"+arch]
		if len(src) != 1 || !strings.HasSuffix(src[0], "::"+releaseBase+version+"/"+name) {
			t.Errorf("source_%s = %v, want a download of %s", arch, src, name)
		}
		if got := fields["sha256sums_"+arch]; len(got) != 1 || got[0] != sums[name] || sums[name] == "" {
			t.Errorf("sha256sums_%s = %v, want %s", arch, got, sums[name])
		}
	}
}

// TestNixDerivationDraft keeps packaging/nix/package.nix in step with the
// other manifests: same version, the tag built from it, the version stamped
// into the binary, and real SRI hashes rather than lib.fakeHash. It cannot
// check that a hash is current; that needs nix (see packaging/README.md#nix).
func TestNixDerivationDraft(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("packaging", "nix", "package.nix"))
	if err != nil {
		t.Fatal(err)
	}
	nix := string(data)
	version := readScoop(t).Version
	for _, want := range []string{
		`version = "` + version + `";`,
		`tag = "v${finalAttrs.version}";`,
		`"-X main.version=${finalAttrs.version}"`,
		`owner = "mrkayhyun";`,
		`repo = "gito";`,
		`mainProgram = "gito";`,
		`license = lib.licenses.mit;`,
	} {
		if !strings.Contains(nix, want) {
			t.Errorf("package.nix lacks %s", want)
		}
	}
	if strings.Contains(nix, "fakeHash") {
		t.Error("package.nix still uses lib.fakeHash")
	}
	sri := regexp.MustCompile(`(?m)^\s*(hash|vendorHash) = "sha256-[A-Za-z0-9+/]{43}=";`)
	if got := len(sri.FindAllString(nix, -1)); got != 2 {
		t.Errorf("want hash and vendorHash as sha256 SRI strings, found %d", got)
	}
}
