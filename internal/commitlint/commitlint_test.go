package commitlint

import (
	"reflect"
	"testing"
)

func codes(issues []Issue) []string {
	var out []string
	for _, i := range issues {
		out = append(out, i.Code)
	}
	return out
}

func TestCheck(t *testing.T) {
	types := []string{"feat", "fix", "docs"}
	tests := []struct {
		name  string
		msg   string
		types []string
		want  []string
	}{
		{"plain", "feat: add login", types, nil},
		{"scope", "fix(ui): crash on resize", types, nil},
		{"breaking", "feat(api)!: drop v1", types, nil},
		{"body", "docs: update\n\nlonger text", types, nil},
		{"crlf body", "docs: update\r\n\r\nlonger", types, nil},
		{"korean desc", "feat: 로그인 추가", types, nil},
		{"no types accepts any", "wip: stuff", nil, nil},
		{"no colon", "add login", types, []string{CodeFormat}},
		{"empty header", "", types, []string{CodeFormat}},
		{"colon first", ": add", types, []string{CodeFormat}},
		{"space in type", "my feat: add", types, []string{CodeFormat}},
		{"unclosed scope", "feat(ui: add", types, []string{CodeFormat}},
		{"text after scope", "feat(ui)x: add", types, []string{CodeFormat}},
		{"stray bracket", "feat): add", types, []string{CodeFormat}},
		{"unknown type", "chore: tidy", types, []string{CodeUnknownType}},
		{"empty desc", "feat:   ", types, []string{CodeEmptyDesc}},
		{"empty scope", "feat(): add", types, []string{CodeBadScope}},
		{"scope with space", "feat(a b): add", types, []string{CodeBadScope}},
		{"nested scope", "feat(a(b)): add", types, []string{CodeBadScope}},
		{"no blank line", "feat: add\nbody", types, []string{CodeBodySeparate}},
		{"multiple", "chore:\nbody", types, []string{CodeUnknownType, CodeEmptyDesc, CodeBodySeparate}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := codes(Check(tt.msg, tt.types))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Check(%q) = %v, want %v", tt.msg, got, tt.want)
			}
		})
	}
}

func TestCheck_Detail(t *testing.T) {
	got := Check("chore: x", []string{"feat"})
	if len(got) != 1 || got[0].Detail != "chore" {
		t.Errorf("got %+v", got)
	}
}
