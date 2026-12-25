// Package hooks prepares custom hook execution: placeholder substitution,
// environment building and executable resolution. It has no UI dependencies.
// See docs/design/custom-hooks.md for the security model.
package hooks

import (
	"fmt"
	"strings"

	"github.com/mrkayhyun/gito/internal/config"
)

// Values holds the data behind the closed placeholder list.
type Values struct {
	Repo   string
	Branch string
	Head   string
	File   string
	Commit string
}

// Substitute replaces placeholders in each arg. Every arg stays a single
// argument, and substituted text is never scanned again. Branch, file and
// commit values starting with '-' are rejected so they cannot become options.
func Substitute(args []string, vals Values) ([]string, error) {
	out := make([]string, len(args))
	for i, a := range args {
		s, err := substituteOne(a, vals)
		if err != nil {
			return nil, fmt.Errorf("args[%d]: %w", i, err)
		}
		out[i] = s
	}
	return out, nil
}

func substituteOne(s string, vals Values) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			b.WriteByte(s[i])
			continue
		}
		end := strings.IndexByte(s[i:], '}')
		if end < 0 {
			return "", fmt.Errorf("unclosed '{' in %q", s)
		}
		tok := s[i : i+end+1]
		v, err := valueFor(tok, vals)
		if err != nil {
			return "", err
		}
		b.WriteString(v)
		i += end
	}
	return b.String(), nil
}

func valueFor(tok string, vals Values) (string, error) {
	var v string
	optionGuard := false
	switch tok {
	case "{repo}":
		v = vals.Repo
	case "{branch}":
		v, optionGuard = vals.Branch, true
	case "{head}":
		v = vals.Head
	case "{file}":
		v, optionGuard = vals.File, true
	case "{commit}":
		v, optionGuard = vals.Commit, true
	default:
		return "", fmt.Errorf("unknown placeholder %s (allowed: %s)", tok, strings.Join(config.Placeholders, " "))
	}
	if strings.ContainsRune(v, 0) {
		return "", fmt.Errorf("value of %s contains NUL", tok)
	}
	if optionGuard && strings.HasPrefix(v, "-") {
		return "", fmt.Errorf("value of %s starts with '-' and could be read as an option", tok)
	}
	return v, nil
}
