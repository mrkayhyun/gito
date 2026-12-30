package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH is a stand-in for the gh CLI. It answers the GET paths metrics.sh
// asks for with the rows gh's --jq filter would print, and fails on anything
// else, so the test also proves the script makes no other request.
const fakeGH = `#!/usr/bin/env bash
[[ "$1" == "api" ]] || { echo "unexpected gh $*" >&2; exit 9; }
case "$2" in
repos/acme/tool) echo "42 7" ;;
repos/acme/tool/releases) printf 'v2.0.0\t30\nv1.0.0\t12\n' ;;
repos/acme/tool/issues\?*) printf '9\toutsider\t2026-10-05T10:00:00Z\n8\tlurker\t2026-11-01T00:00:00Z\n' ;;
repos/acme/tool/issues/9/comments\?*) echo "5" ;;
repos/acme/tool/issues/8/comments\?*) echo "" ;;
*) echo "unexpected path $2" >&2; exit 9 ;;
esac
`

func TestMetricsScriptReport(t *testing.T) {
	bash := bashOrSkip(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGH), 0o700); err != nil { // #nosec G306 -- test helper must be executable
		t.Fatal(err)
	}
	script := filepath.Join("docs", "plan", "metrics.sh")
	cmd := exec.Command(bash, script, "2026-10-01")
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GITO_REPO=acme/tool")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("metrics.sh failed: %v\n%s", err, out)
	}
	for _, want := range []string{
		"(2026-10-01 이후)",
		"| 스타 | 42 |",
		"| 포크 | 7 |",
		"| v2.0.0 다운로드 | 30 |",
		"| 릴리스 다운로드 합계 | 42 |",
		"| #9 | 2026-10-05 | 5시간 |",
		"| #8 | 2026-11-01 | 응답 없음 |",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestMetricsScriptRejectsBadInput(t *testing.T) {
	bash := bashOrSkip(t)
	script := filepath.Join("docs", "plan", "metrics.sh")
	for _, tc := range []struct{ arg, repo string }{
		{"", "acme/tool"},
		{"2026-10-01; rm -rf /", "acme/tool"},
		{"2026-10-01", "acme/tool\"; evil"},
	} {
		cmd := exec.Command(bash, script, tc.arg)
		cmd.Env = append(os.Environ(), "GITO_REPO="+tc.repo, "PATH=/nonexistent")
		if err := cmd.Run(); err == nil {
			t.Errorf("metrics.sh %q with GITO_REPO=%q succeeded", tc.arg, tc.repo)
		}
	}
}
