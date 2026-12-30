package ai

import (
	"strings"
	"testing"
)

func clearAIEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"GITO_AI_PROVIDER", "GITO_AI_MODEL", "GITO_AI_BASE_URL", "GITO_AI_API_KEY",
		"ORCAROUTER_API_KEY", "ORCAROUTER_BASE_URL", EnvFullDiff} {
		t.Setenv(k, "")
	}
}

func TestSafeURL(t *testing.T) {
	ok := map[string]string{
		"https://api.example.com/v1":                       "https://api.example.com/v1",
		"http://user:pass@localhost:11434/v1?key=abc#frag": "http://localhost:11434/v1",
		"https://[::1]:8080":                               "https://[::1]:8080",
	}
	for in, want := range ok {
		got, err := SafeURL(in)
		if err != nil || got != want {
			t.Errorf("SafeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"localhost:11434", "ftp://x/y", "https://", "ht tp://a:secret@x", "/v1"} {
		_, err := SafeURL(bad)
		if err == nil {
			t.Errorf("SafeURL(%q) accepted a bad URL", bad)
			continue
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("SafeURL(%q) error echoes the input: %v", bad, err)
		}
	}
}

func TestInspectEnvDefaultIsOrcaRouterWithoutKey(t *testing.T) {
	clearAIEnv(t)
	s := InspectEnv()
	if s.Provider != ProviderOrcaRouter || s.Explicit || !s.Known || s.KeySet || s.Ready() {
		t.Fatalf("unexpected settings %+v", s)
	}
	if s.Model != defaultOrcaRouterModel || s.BaseURL != defaultOrcaRouterBaseURL {
		t.Errorf("defaults not applied: %+v", s)
	}
	if len(s.Missing) != 1 || s.Missing[0] != "ORCAROUTER_API_KEY" {
		t.Errorf("Missing = %v", s.Missing)
	}
}

// TestInspectEnvMatchesProviderConstruction keeps InspectEnv in step with
// NewProviderFromEnv: Ready must be true exactly when construction succeeds.
func TestInspectEnvMatchesProviderConstruction(t *testing.T) {
	cases := []map[string]string{
		{},
		{"ORCAROUTER_API_KEY": "k"},
		{"GITO_AI_PROVIDER": "OpenAI", "GITO_AI_BASE_URL": "http://localhost:1/v1", "GITO_AI_MODEL": "m"},
		{"GITO_AI_PROVIDER": "openai", "GITO_AI_MODEL": "m"},
		{"GITO_AI_PROVIDER": "openai", "GITO_AI_BASE_URL": "http://x"},
		{"GITO_AI_PROVIDER": "bogus", "ORCAROUTER_API_KEY": "k"},
	}
	for _, env := range cases {
		clearAIEnv(t)
		for k, v := range env {
			t.Setenv(k, v)
		}
		_, err := NewProviderFromEnv()
		if got := InspectEnv().Ready(); got != (err == nil) {
			t.Errorf("env %v: Ready() = %v, construction error = %v", env, got, err)
		}
	}
}

func TestInspectEnvPlainHTTP(t *testing.T) {
	clearAIEnv(t)
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_MODEL", "m")
	for url, want := range map[string]bool{
		"http://llm.example.com/v1": true,
		"http://127.0.0.1:8080/v1":  false,
		"http://localhost/v1":       false,
		"https://llm.example.com":   false,
	} {
		t.Setenv("GITO_AI_BASE_URL", url)
		if got := InspectEnv().PlainHTTP(); got != want {
			t.Errorf("PlainHTTP for %s = %v, want %v", url, got, want)
		}
	}
}
