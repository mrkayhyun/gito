// Package commitlint checks a commit message against the Conventional Commits
// format ("type(scope)!: description"). It only reports problems; callers
// decide whether to warn or block.
package commitlint

import (
	"strings"
	"unicode"
)

// Issue codes returned by Check. The UI maps each code to a localized message
// with the i18n key "commitlint.<code>".
const (
	CodeFormat       = "format"        // header is not "type(scope): description"
	CodeUnknownType  = "unknown_type"  // type is not one of the allowed types
	CodeEmptyDesc    = "empty_desc"    // description after the colon is empty
	CodeBadScope     = "bad_scope"     // scope is empty or contains spaces or brackets
	CodeBodySeparate = "body_separate" // no blank line between header and body
)

// Issue is one problem found in a message. Detail carries the offending value
// (for example the unknown type) and may be empty.
type Issue struct {
	Code   string
	Detail string
}

// Check validates msg. When validTypes is empty any well-formed type is
// accepted, otherwise the type must be one of validTypes. It returns nil when
// the message conforms.
func Check(msg string, validTypes []string) []Issue {
	msg = strings.ReplaceAll(msg, "\r\n", "\n")
	lines := strings.Split(msg, "\n")
	header := lines[0]

	idx := strings.Index(header, ":")
	if idx <= 0 {
		return []Issue{{Code: CodeFormat}}
	}
	head, desc := header[:idx], header[idx+1:]
	head = strings.TrimSuffix(head, "!")

	typ, scope, hasScope, ok := splitHead(head)
	if !ok || typ == "" || strings.ContainsFunc(typ, unicode.IsSpace) {
		return []Issue{{Code: CodeFormat}}
	}

	var issues []Issue
	if len(validTypes) > 0 && !contains(validTypes, typ) {
		issues = append(issues, Issue{Code: CodeUnknownType, Detail: typ})
	}
	if hasScope && (scope == "" || strings.ContainsAny(scope, " \t()")) {
		issues = append(issues, Issue{Code: CodeBadScope, Detail: scope})
	}
	if strings.TrimSpace(desc) == "" {
		issues = append(issues, Issue{Code: CodeEmptyDesc})
	}
	if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
		issues = append(issues, Issue{Code: CodeBodySeparate})
	}
	return issues
}

// splitHead splits "type" or "type(scope)" into its parts. ok is false when
// the brackets are unbalanced or text follows the closing bracket.
func splitHead(head string) (typ, scope string, hasScope, ok bool) {
	open := strings.Index(head, "(")
	if open < 0 {
		return head, "", false, !strings.Contains(head, ")")
	}
	if !strings.HasSuffix(head, ")") {
		return "", "", false, false
	}
	return head[:open], head[open+1 : len(head)-1], true, true
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
