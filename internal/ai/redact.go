package ai

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// RedactionMarker replaces every string that looks like a secret.
const RedactionMarker = "[REDACTED]"

// EnvFullDiff is the environment variable that opts in to sending the full
// diff without redaction. Any of 1, true, yes or on (case-insensitive) enables it.
const EnvFullDiff = "GITO_AI_FULL_DIFF"

// FullDiffFromEnv reports whether GITO_AI_FULL_DIFF opts in to the full diff.
func FullDiffFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvFullDiff))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

type redactRule struct {
	re   *regexp.Regexp
	repl string
}

// redactRules run in order. Redaction is best-effort pattern matching, not a
// guarantee: secrets that match none of these shapes are sent unchanged.
var redactRules = []redactRule{
	// PEM private key blocks, including the base64 body across lines.
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`), RedactionMarker},
	// A header whose END line is missing (for example a cut-off diff hunk).
	{regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[^\n]*(?:\n[+\- ]?[A-Za-z0-9+/=]{16,}[^\n]*)*`), RedactionMarker},
	// JWT-like strings: three base64url parts, the first starting with eyJ.
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]*`), RedactionMarker},
	// GitHub tokens: ghp_, gho_, ghu_, ghs_, ghr_ and fine-grained github_pat_.
	{regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`), RedactionMarker},
	// AWS access key IDs.
	{regexp.MustCompile(`\b(?:AKIA|ASIA|AGPA|AIDA|AROA|ANPA|ANVA|AIPA)[0-9A-Z]{16}\b`), RedactionMarker},
	// Authorization bearer values.
	{regexp.MustCompile(`(?i)\b(bearer\s+)[A-Za-z0-9._~+/=-]{20,}`), "${1}" + RedactionMarker},
	// key = value pairs whose name contains a secret-like word.
	{regexp.MustCompile(`(?i)\b([A-Za-z0-9_.-]*(?:password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)[A-Za-z0-9_.-]*["']?\s*(?::=|=|:)\s*)(?:"[^"\n]+"|'[^'\n]+'|[^\s"',;]+)`), "${1}" + RedactionMarker},
}

// RedactSecrets replaces secret-like strings with RedactionMarker and returns
// the new text and the number of replacements. It is idempotent.
func RedactSecrets(s string) (string, int) {
	count := 0
	for _, r := range redactRules {
		s = r.re.ReplaceAllStringFunc(s, func(m string) string {
			out := r.re.ReplaceAllString(m, r.repl)
			if out != m {
				count++
			}
			return out
		})
	}
	return s, count
}

// PreparedDiff is the text that will be sent to a provider, with the facts a
// preview needs.
type PreparedDiff struct {
	Text          string
	Redactions    int
	Truncated     bool
	OriginalBytes int
	SentBytes     int
	FullDiff      bool
}

// PrepareDiff applies redaction (unless fullDiff is true) and the size cap.
// Both providers call it, so what a preview shows is what is sent.
// The size cap applies even when fullDiff is true.
func PrepareDiff(diff string, fullDiff bool) PreparedDiff {
	p := PreparedDiff{OriginalBytes: len(diff), FullDiff: fullDiff}
	text := diff
	if !fullDiff {
		text, p.Redactions = RedactSecrets(text)
	}
	if len(text) > maxDiffBytes {
		cut := maxDiffBytes
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + fmt.Sprintf("\n\n[diff truncated by gito: first %d of %d bytes sent]", cut, len(text))
		p.Truncated = true
	}
	p.Text = text
	p.SentBytes = len(text)
	return p
}
