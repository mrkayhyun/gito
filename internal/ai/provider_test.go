package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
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
