package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// docFiles are the Markdown files whose relative links are checked.
func docFiles(t *testing.T) []string {
	t.Helper()
	files := []string{"README.md", "README.ko.md", "CONTRIBUTING.md", "SECURITY.md", "CHANGELOG.md", "packaging/README.md"}
	for _, pattern := range []string{"docs/*.md", "docs/*/*.md"} {
		m, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	return files
}

var mdLinkRe = regexp.MustCompile(`\]\(([^)\s]+)\)`)

// TestDocsRelativeLinksResolve keeps the README, FAQ, comparison and other
// docs from pointing at files or headings that do not exist. External URLs are
// not fetched.
func TestDocsRelativeLinksResolve(t *testing.T) {
	anchors := map[string]map[string]bool{}
	anchorsOf := func(path string) map[string]bool {
		if a, ok := anchors[path]; ok {
			return a
		}
		a := headingAnchors(t, path)
		anchors[path] = a
		return a
	}
	for _, file := range docFiles(t) {
		data, err := os.ReadFile(file) // #nosec G304 -- fixed list of repository docs
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		inFence := false
		for n, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
				target := m[1]
				if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				pathPart, frag, _ := strings.Cut(target, "#")
				resolved := file
				if pathPart != "" {
					resolved = filepath.Join(filepath.Dir(file), pathPart)
					if _, err := os.Stat(resolved); err != nil {
						t.Errorf("%s:%d: link %q: %v", file, n+1, target, err)
						continue
					}
				}
				if frag == "" || !strings.HasSuffix(resolved, ".md") {
					continue
				}
				if !anchorsOf(resolved)[frag] {
					t.Errorf("%s:%d: link %q: no heading with anchor #%s in %s", file, n+1, target, frag, resolved)
				}
			}
		}
	}
}

// headingAnchors returns the GitHub-style anchors of the headings in a
// Markdown file: lower case, punctuation removed, spaces turned into hyphens,
// and "-1", "-2" ... appended to repeats.
func headingAnchors(t *testing.T, path string) map[string]bool {
	t.Helper()
	f, err := os.Open(path) // #nosec G304 -- path is a repository doc named by a link
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	out := map[string]bool{}
	seen := map[string]int{}
	inFence := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(line, "#") {
			continue
		}
		text := strings.TrimSpace(strings.TrimLeft(line, "#"))
		slug := githubSlug(text)
		if c := seen[slug]; c > 0 {
			out[slug+"-"+strconv.Itoa(c)] = true
		} else {
			out[slug] = true
		}
		seen[slug]++
	}
	return out
}

func githubSlug(heading string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r == ' ':
			sb.WriteRune('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r):
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func TestGithubSlug(t *testing.T) {
	cases := map[string]string{
		"Stage part of a file":                        "stage-part-of-a-file",
		"Git 저장소에서 시작하기":                              "git-저장소에서-시작하기",
		"`gito doctor` (new)":                         "gito-doctor-new",
		"Is the AUR package `gito-bin` this project?": "is-the-aur-package-gito-bin-this-project",
	}
	for in, want := range cases {
		if got := githubSlug(in); got != want {
			t.Errorf("githubSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestOnboardingDocsLinkedFromReadme keeps the FAQ and the lazygit/gitui
// comparison reachable from both READMEs, where first-time visitors start.
func TestOnboardingDocsLinkedFromReadme(t *testing.T) {
	for _, readme := range []string{"README.md", "README.ko.md"} {
		data, err := os.ReadFile(readme) // #nosec G304 -- fixed file name
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range []string{"](docs/faq.md)", "](docs/comparison.md)"} {
			if !strings.Contains(string(data), link) {
				t.Errorf("%s does not link %s", readme, strings.Trim(link, "]()"))
			}
		}
	}
}

// TestDocsGoVersionMatchesGoMod keeps the "Go 1.x" that the install docs and
// the newest release notes give for building from source in step with the
// go directive in go.mod.
func TestDocsGoVersionMatchesGoMod(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	minor, ok := goModMinor(string(data))
	if !ok {
		t.Fatal("go.mod has no go directive")
	}
	want := "Go " + minor

	_, sections := readChangelog(t)
	if len(sections) < 2 {
		t.Fatal("CHANGELOG.md has no release section")
	}
	files := []string{"README.md", "README.ko.md", "CONTRIBUTING.md", "docs/faq.md", "docs/release/v" + sections[1].label + ".md"}
	goVersionRe := regexp.MustCompile(`Go (\d+\.\d+)(\.\d+)?\b`)
	for _, file := range files {
		data, err := os.ReadFile(file) // #nosec G304 -- fixed list of repository docs
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		text := string(data)
		if !strings.Contains(text, want) {
			t.Errorf("%s: does not mention %s, the go.mod minimum", file, want)
		}
		if file == "docs/release/v"+sections[1].label+".md" {
			continue // release notes may name the old minimum and the release toolchain
		}
		for _, got := range goVersionRe.FindAllStringSubmatch(text, -1) {
			if "Go "+got[1] != want {
				t.Errorf("%s: mentions %s, but go.mod requires %s", file, got[0], want)
			}
		}
	}
}

var goDirectiveRe = regexp.MustCompile(`(?m)^go (\d+\.\d+)(\.\d+)?\r?$`)

// goModMinor returns the major.minor of the go directive in a go.mod file,
// which has CRLF line endings in Windows checkouts.
func goModMinor(gomod string) (string, bool) {
	m := goDirectiveRe.FindStringSubmatch(gomod)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func TestGoModMinor(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"module x\n\ngo 1.25.0\n", "1.25"},
		{"module x\r\n\r\ngo 1.25.0\r\n", "1.25"},
		{"module x\ngo 1.26\n", "1.26"},
	} {
		if got, ok := goModMinor(tc.in); !ok || got != tc.want {
			t.Errorf("goModMinor(%q) = %q, %v; want %q", tc.in, got, ok, tc.want)
		}
	}
	if _, ok := goModMinor("module x\n"); ok {
		t.Error("goModMinor found a go directive in a go.mod without one")
	}
}
