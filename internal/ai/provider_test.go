package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAICompatGenerate(t *testing.T) {
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"type\":\"Feat\",\"scope\":\"ai\",\"subject\":\"add provider\",\"body\":\"\"}"}}]}`))
	}))
	defer srv.Close()

	c := &OpenAICompatClient{BaseURL: srv.URL + "/", Model: "llama3"}
	s, err := c.GenerateCommitSuggestion(context.Background(), "diff --git a b")
	if err != nil {
		t.Fatal(err)
	}
	if s.Type != "feat" || s.Scope != "ai" || s.Subject != "add provider" {
		t.Fatalf("unexpected suggestion: %+v", s)
	}
	if gotPath != "/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "" {
		t.Fatalf("expected no auth header without key, got %q", gotAuth)
	}

	c.APIKey = "k"
	if _, err := c.GenerateCommitSuggestion(context.Background(), "d"); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer k" {
		t.Fatalf("auth = %q", gotAuth)
	}
}

func TestOpenAICompatErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := &OpenAICompatClient{BaseURL: srv.URL, Model: "m"}
	if _, err := c.GenerateCommitSuggestion(context.Background(), "d"); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected 500 error, got %v", err)
	}
	if _, err := c.GenerateCommitSuggestion(context.Background(), "  "); err == nil {
		t.Fatal("expected empty diff error")
	}
	var nilClient *OpenAICompatClient
	if _, err := nilClient.GenerateCommitSuggestion(context.Background(), "d"); err == nil {
		t.Fatal("expected nil client error")
	}
}

func TestNewProviderFromEnv(t *testing.T) {
	t.Setenv("GITO_AI_PROVIDER", "")
	t.Setenv("ORCAROUTER_API_KEY", "k")
	p, err := NewProviderFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.(*OrcaRouterClient); !ok {
		t.Fatalf("default provider = %T", p)
	}

	t.Setenv("GITO_AI_PROVIDER", "OpenAI")
	t.Setenv("GITO_AI_BASE_URL", "http://localhost:11434/v1/")
	t.Setenv("GITO_AI_MODEL", "llama3")
	p, err = NewProviderFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := p.(*OpenAICompatClient)
	if !ok || c.BaseURL != "http://localhost:11434/v1" || c.Model != "llama3" {
		t.Fatalf("unexpected provider %#v", p)
	}

	t.Setenv("GITO_AI_MODEL", "")
	if _, err := NewProviderFromEnv(); err == nil {
		t.Fatal("expected missing model error")
	}

	t.Setenv("GITO_AI_PROVIDER", "nope")
	if _, err := NewProviderFromEnv(); err == nil {
		t.Fatal("expected unknown provider error")
	}
}

func TestAvailable(t *testing.T) {
	for _, k := range []string{"GITO_AI_PROVIDER", "GITO_AI_BASE_URL", "GITO_AI_MODEL", "ORCAROUTER_API_KEY"} {
		t.Setenv(k, "")
	}
	if _, ok := Available(); ok {
		t.Error("nothing configured should not be available")
	}
	t.Setenv("ORCAROUTER_API_KEY", "k")
	if name, ok := Available(); !ok || name != "OrcaRouter AI" {
		t.Errorf("OrcaRouter: %q, %v", name, ok)
	}
	// A local server needs no key at all.
	t.Setenv("ORCAROUTER_API_KEY", "")
	t.Setenv("GITO_AI_PROVIDER", "openai")
	if _, ok := Available(); ok {
		t.Error("openai without a base URL should not be available")
	}
	t.Setenv("GITO_AI_BASE_URL", "http://localhost:11434/v1")
	t.Setenv("GITO_AI_MODEL", "llama3")
	if name, ok := Available(); !ok || name != "llama3" {
		t.Errorf("openai: %q, %v", name, ok)
	}
}

// A cloned repository's gito.json must not be able to switch off secret
// redaction: only the user config (or the environment) may opt in.
func TestRepoConfigCannotDisableRedaction(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "gito.json"), []byte(`{"ai":{"send_full_diff":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.Getwd()
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig)
	if userFullDiff() {
		t.Fatal("./gito.json turned off redaction")
	}
	userCfg := filepath.Join(home, ".config", "gito", "config.json")
	if err := os.MkdirAll(filepath.Dir(userCfg), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userCfg, []byte(`{"ai":{"send_full_diff":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !userFullDiff() {
		t.Fatal("the user config opt-in must still work")
	}
}
