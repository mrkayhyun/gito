package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	changelogHeadingRe = regexp.MustCompile(`^## \[([^\]]+)\](.*)$`)
	changelogVersionRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)
	changelogSuffixRe  = regexp.MustCompile(`^ - (\d{4}-\d{2}-\d{2}|Unreleased)$`)
)

type changelogSection struct {
	label, heading string
	line           int
}

func readChangelog(t *testing.T) (string, []changelogSection) {
	t.Helper()
	data, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	text, sections, problems := parseChangelog(string(data))
	for _, p := range problems {
		t.Error(p)
	}
	return text, sections
}

// parseChangelog returns the text with LF line endings, the "## [...]"
// sections and any heading format problems.
func parseChangelog(raw string) (string, []changelogSection, []string) {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	var sections []changelogSection
	var problems []string
	for n, line := range strings.Split(text, "\n") {
		m := changelogHeadingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		sections = append(sections, changelogSection{label: m[1], heading: strings.TrimPrefix(line, "## "), line: n + 1})
		if m[1] == "Unreleased" {
			if m[2] != "" {
				problems = append(problems, fmt.Sprintf("CHANGELOG.md:%d: [Unreleased] takes no suffix, got %q", n+1, m[2]))
			}
			continue
		}
		if !changelogVersionRe.MatchString(m[1]) {
			problems = append(problems, fmt.Sprintf("CHANGELOG.md:%d: %q is not a x.y.z version", n+1, m[1]))
		}
		if !changelogSuffixRe.MatchString(m[2]) {
			problems = append(problems, fmt.Sprintf("CHANGELOG.md:%d: want \" - YYYY-MM-DD\" or \" - Unreleased\" after [%s], got %q", n+1, m[1], m[2]))
		}
	}
	return text, sections, problems
}

func semver(t *testing.T, v string) [3]int {
	t.Helper()
	m := changelogVersionRe.FindStringSubmatch(v)
	if m == nil {
		t.Fatalf("not a version: %q", v)
	}
	var out [3]int
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

func semverLess(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// TestChangelogStructure keeps the release sections, their compare links and
// the release notes draft in step, so a release PR cannot add a version
// heading without the link definition or the notes file it needs.
func TestChangelogStructure(t *testing.T) {
	text, sections := readChangelog(t)
	if len(sections) < 2 || sections[0].label != "Unreleased" {
		t.Fatalf("CHANGELOG.md must start with [Unreleased] followed by versions, got %v", sections)
	}

	// Every heading has a link definition.
	for _, s := range sections {
		if !strings.Contains(text, "\n["+s.label+"]: https://github.com/mrkayhyun/gito/") {
			t.Errorf("CHANGELOG.md:%d: no link definition for [%s]", s.line, s.label)
		}
	}

	// Versions are listed newest first. 0.2.0 sits on a side branch and is
	// listed last on purpose (see its section).
	var versions []string
	for _, s := range sections[1:] {
		if s.label != "0.2.0" {
			versions = append(versions, s.label)
		}
	}
	for i := 1; i < len(versions); i++ {
		if !semverLess(semver(t, versions[i]), semver(t, versions[i-1])) {
			t.Errorf("CHANGELOG.md: [%s] is listed after [%s]; keep versions newest first", versions[i-1], versions[i])
		}
	}

	newest, previous := versions[0], versions[1]
	for _, want := range []string{
		"[Unreleased]: https://github.com/mrkayhyun/gito/compare/v" + newest + "...HEAD\n",
		"[" + newest + "]: https://github.com/mrkayhyun/gito/compare/v" + previous + "...v" + newest + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("CHANGELOG.md: missing link definition %q", strings.TrimSpace(want))
		}
	}

	// The newest version has release notes that link back to its section.
	notesPath := "docs/release/v" + newest + ".md"
	notes, err := os.ReadFile(notesPath) // #nosec G304 -- path built from a CHANGELOG version
	if err != nil {
		t.Fatalf("release notes for %s: %v", newest, err)
	}
	anchor := "CHANGELOG.md#" + githubSlug(sections[1].heading)
	if !strings.Contains(string(notes), anchor) {
		t.Errorf("%s does not link %s", notesPath, anchor)
	}
}

// TestChangelogStructureCRLF covers Windows checkouts, where core.autocrlf
// turns every line ending into "\r\n".
func TestChangelogStructureCRLF(t *testing.T) {
	data, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	lf := strings.ReplaceAll(string(data), "\r\n", "\n")
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	wantText, want, wantProblems := parseChangelog(lf)
	gotText, got, gotProblems := parseChangelog(crlf)
	if len(wantProblems) != 0 || len(gotProblems) != 0 {
		t.Errorf("problems: LF %v, CRLF %v", wantProblems, gotProblems)
	}
	if gotText != wantText {
		t.Error("CRLF text is not normalized to LF")
	}
	if len(got) != len(want) {
		t.Fatalf("CRLF: %d sections, LF: %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("section %d: CRLF %+v, LF %+v", i, got[i], want[i])
		}
	}
}
