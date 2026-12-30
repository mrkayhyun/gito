package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrkayhyun/gito/internal/i18n"
)

// doctorEnvVars are cleared in every doctor test so the developer's own
// settings never leak into the result.
var doctorEnvVars = []string{
	"GITO_AI_PROVIDER", "GITO_AI_MODEL", "GITO_AI_BASE_URL", "GITO_AI_API_KEY",
	"ORCAROUTER_API_KEY", "ORCAROUTER_BASE_URL", "GITO_AI_FULL_DIFF",
	"GITO_THEME", "GITO_LANG",
}

// fakeDoctor runs doctor in an empty temporary directory with a temporary
// home, a healthy git and no repository unless the test changes deps.
func fakeDoctor(t *testing.T) (doctorDeps, string) {
	t.Helper()
	for _, k := range doctorEnvVars {
		t.Setenv(k, "")
	}
	i18n.SetLang(i18n.En)
	t.Chdir(t.TempDir())
	home := t.TempDir()
	return doctorDeps{
		gitVersion: func() (string, error) { return "git version 2.45.1", nil },
		repoRoot:   func() (string, error) { return "", errors.New("not a repo") },
		gitConfig:  func(string) string { return "someone" },
		homeDir:    func() (string, error) { return home, nil },
		trustPath:  func() (string, error) { return filepath.Join(home, "trust.json"), nil },
	}, home
}

func doctorOutput(t *testing.T, d doctorDeps) (string, int) {
	t.Helper()
	var buf bytes.Buffer
	code := runDoctor(&buf, nil, d)
	return buf.String(), code
}

func TestDoctorHealthyEnvironment(t *testing.T) {
	d, _ := fakeDoctor(t)
	out, code := doctorOutput(t, d)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, out)
	}
	for _, want := range []string{"git 2.45.1", "no config file", "AI suggestions are off (ORCAROUTER_API_KEY is not set)", "No problems found."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestDoctorRejectsArguments(t *testing.T) {
	d, _ := fakeDoctor(t)
	var buf bytes.Buffer
	if code := runDoctor(&buf, []string{"x"}, d); code != 2 {
		t.Errorf("exit code = %d, want 2", code)
	}
}

func TestDoctorGitProblems(t *testing.T) {
	d, _ := fakeDoctor(t)
	d.gitVersion = func() (string, error) { return "", errors.New("exec: not found") }
	out, code := doctorOutput(t, d)
	if code != 1 || !strings.Contains(out, "[fail] git was not found on PATH.") {
		t.Errorf("missing git: code %d\n%s", code, out)
	}
	if strings.Contains(out, "user.name") {
		t.Errorf("identity checks must be skipped without git:\n%s", out)
	}

	d.gitVersion = func() (string, error) { return "git version 2.20.1", nil }
	out, code = doctorOutput(t, d)
	if code != 1 || !strings.Contains(out, "git 2.20.1 is older than 2.23.0") {
		t.Errorf("old git: code %d\n%s", code, out)
	}

	d.gitVersion = func() (string, error) { return "git version 2.45.1", nil }
	d.gitConfig = func(key string) string {
		if key == "user.email" {
			return ""
		}
		return "x"
	}
	out, code = doctorOutput(t, d)
	if code != 0 || !strings.Contains(out, "[warn] git user.email is not set") {
		t.Errorf("missing identity should warn, not fail: code %d\n%s", code, out)
	}
}

func TestDoctorConfigProblems(t *testing.T) {
	d, home := fakeDoctor(t)
	if err := os.WriteFile("gito.json", []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	userDir := filepath.Join(home, ".config", "gito")
	if err := os.MkdirAll(userDir, 0o700); err != nil {
		t.Fatal(err)
	}
	userCfg := `{"theme":"neon","protected_branches":["release/["]}`
	if err := os.WriteFile(filepath.Join(userDir, "config.json"), []byte(userCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITO_LANG", "xx_YY")
	out, code := doctorOutput(t, d)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	for _, want := range []string{
		"[fail] gito.json is not valid JSON",
		"using " + filepath.Join(userDir, "config.json"),
		`invalid theme "neon"`,
		`protected_branches entry "release/[" is not a valid glob`,
		`GITO_LANG="xx_YY" is not one of`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestDoctorAIUnknownAndMissing(t *testing.T) {
	d, _ := fakeDoctor(t)
	t.Setenv("GITO_AI_PROVIDER", "claude")
	out, code := doctorOutput(t, d)
	if code != 1 || !strings.Contains(out, `unknown GITO_AI_PROVIDER "claude"`) {
		t.Errorf("unknown provider: code %d\n%s", code, out)
	}

	t.Setenv("GITO_AI_PROVIDER", "openai")
	out, code = doctorOutput(t, d)
	if code != 1 || !strings.Contains(out, "provider openai is missing: GITO_AI_BASE_URL, GITO_AI_MODEL") {
		t.Errorf("explicit openai without settings must fail: code %d\n%s", code, out)
	}

	t.Setenv("GITO_AI_PROVIDER", "orcarouter")
	out, code = doctorOutput(t, d)
	if code != 1 || !strings.Contains(out, "provider orcarouter is missing: ORCAROUTER_API_KEY") {
		t.Errorf("explicit orcarouter without key must fail: code %d\n%s", code, out)
	}
}

// TestDoctorNeverPrintsSecrets is the core promise of gito doctor: keys and
// credentials embedded in a base URL are reported as set, never echoed.
func TestDoctorNeverPrintsSecrets(t *testing.T) {
	d, _ := fakeDoctor(t)
	secrets := []string{"sk-live-SECRETKEY123", "hunter2", "QUERYSECRET", "ORSECRET987"}
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_BASE_URL", "http://alice:hunter2@llm.example.com/v1?api_key=QUERYSECRET#frag")
	t.Setenv("GITO_AI_MODEL", "gpt-test")
	t.Setenv("GITO_AI_API_KEY", "sk-live-SECRETKEY123")
	t.Setenv("ORCAROUTER_API_KEY", "ORSECRET987")
	t.Setenv("GITO_AI_FULL_DIFF", "1")
	out, code := doctorOutput(t, d)
	for _, s := range secrets {
		if strings.Contains(out, s) {
			t.Errorf("doctor printed secret %q:\n%s", s, out)
		}
	}
	for _, want := range []string{
		"provider openai, model gpt-test, endpoint http://llm.example.com/v1",
		"GITO_AI_API_KEY: set",
		"[warn] the API key would be sent over plain HTTP",
		"[warn] secret redaction is off",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if code != 0 {
		t.Errorf("warnings alone must not fail: code %d", code)
	}

	// A URL that does not parse must not be echoed either.
	t.Setenv("GITO_AI_BASE_URL", "ht!tp://bob:hunter2@x/%zz")
	out, code = doctorOutput(t, d)
	if code != 1 || strings.Contains(out, "hunter2") {
		t.Errorf("bad URL: code %d, output:\n%s", code, out)
	}
}

func TestDoctorLocalHTTPIsFine(t *testing.T) {
	d, _ := fakeDoctor(t)
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_BASE_URL", "http://localhost:11434/v1")
	t.Setenv("GITO_AI_MODEL", "llama3")
	out, code := doctorOutput(t, d)
	if code != 0 || strings.Contains(out, "plain HTTP") || !strings.Contains(out, "GITO_AI_API_KEY: not set") {
		t.Errorf("local Ollama setup: code %d\n%s", code, out)
	}
}

func TestDoctorRepoHooksWaitingForTrust(t *testing.T) {
	d, home := fakeDoctor(t)
	repo := t.TempDir()
	d.repoRoot = func() (string, error) { return repo, nil }
	userDir := filepath.Join(home, ".config", "gito")
	if err := os.MkdirAll(userDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userDir, "config.json"), []byte(`{"hooks_policy":{"allow_repo_hooks":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	repoCfg := `{"hooks":[{"name":"lint","command":"make","args":["lint"]}]}`
	if err := os.WriteFile(filepath.Join(repo, "gito.json"), []byte(repoCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := doctorOutput(t, d)
	if code != 0 || !strings.Contains(out, "[warn] 1 repository hooks wait for trust.") {
		t.Errorf("code %d\n%s", code, out)
	}
}

func TestParseGitVersion(t *testing.T) {
	cases := map[string][3]int{
		"git version 2.45.1":                 {2, 45, 1},
		"git version 2.39.3 (Apple Git-145)": {2, 39, 3},
		"git version 2.45.1.windows.1":       {2, 45, 1},
		"git version 2.23":                   {2, 23, 0},
		"git version 3.0.0-rc0":              {3, 0, 0},
	}
	for in, want := range cases {
		got, ok := parseGitVersion(in)
		if !ok || got != want {
			t.Errorf("parseGitVersion(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	if _, ok := parseGitVersion("no digits here"); ok {
		t.Error("parseGitVersion accepted a string without a version")
	}
	if !versionLess([3]int{2, 22, 9}, minGitVersion) || versionLess(minGitVersion, minGitVersion) {
		t.Error("versionLess is wrong around the minimum")
	}
}

func TestDoctorIsDocumentedCommand(t *testing.T) {
	out := captureStdout(t, printHelp)
	if !strings.Contains(out, "gito doctor") {
		t.Error("gito help does not list doctor")
	}
	found := false
	for _, c := range completionCommands() {
		if c.name == "doctor" {
			found = true
		}
	}
	if !found {
		t.Error("completion does not offer doctor")
	}
}

// ai.send_full_diff only counts in the user config, matching ai.userFullDiff:
// a repository gito.json that sets it is ignored and must not be reported.
func TestDoctorFullDiffReadsUserConfigOnly(t *testing.T) {
	d, home := fakeDoctor(t)
	t.Setenv("ORCAROUTER_API_KEY", "set-for-test")
	const fullDiff = "secret redaction is off"
	if err := os.WriteFile("gito.json", []byte(`{"ai":{"send_full_diff":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := doctorOutput(t, d); strings.Contains(out, fullDiff) {
		t.Errorf("repository gito.json must not turn redaction off:\n%s", out)
	}

	userDir := filepath.Join(home, ".config", "gito")
	if err := os.MkdirAll(userDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userDir, "config.json"), []byte(`{"ai":{"send_full_diff":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := doctorOutput(t, d); !strings.Contains(out, "[warn] "+fullDiff) {
		t.Errorf("user config send_full_diff should warn:\n%s", out)
	}
}
