package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// prServer answers with content and records the last request body and
// Authorization header.
func prServer(t *testing.T, content string, body, auth *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*body = string(b)
		*auth = r.Header.Get("Authorization")
		resp, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
		_, _ = w.Write(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGeneratePRDraftBothProviders(t *testing.T) {
	var body, auth string
	srv := prServer(t, "```json\n{\"title\":\"feat: PR screen\\nsecond line\",\"body\":\"## Summary\\n- adds it\"}\n```", &body, &auth)
	drafters := map[string]PRDrafter{
		"orcarouter": &OrcaRouterClient{APIKey: "k", BaseURL: srv.URL, Model: "m"},
		"openai":     &OpenAICompatClient{BaseURL: srv.URL, Model: "m"},
	}
	commits := []string{"feat: add PR screen", "fix: leak " + testGHP}
	for name, d := range drafters {
		body = ""
		got, err := d.GeneratePRDraft(context.Background(), commits, secretDiff())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.Title != "feat: PR screen second line" || got.Body != "## Summary\n- adds it" {
			t.Errorf("%s: draft %+v", name, got)
		}
		// The same redaction as the commit message path, on commits and diff.
		assertNoSecrets(t, name+" request body", body)
		if !strings.Contains(body, RedactionMarker) || !strings.Contains(body, "feat: add PR screen") {
			t.Errorf("%s: body %s", name, body)
		}
		if want := map[string]string{"orcarouter": "Bearer k", "openai": ""}[name]; auth != want {
			t.Errorf("%s: Authorization %q, want %q", name, auth, want)
		}
	}
}

func TestGeneratePRDraftFullDiffOptIn(t *testing.T) {
	var body, auth string
	srv := prServer(t, `{"title":"t","body":"b"}`, &body, &auth)
	d := &OpenAICompatClient{BaseURL: srv.URL, Model: "m", FullDiff: true}
	if _, err := d.GeneratePRDraft(context.Background(), nil, secretDiff()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, testAWS) {
		t.Error("opt-in should send the full diff")
	}
}

func TestGeneratePRDraftErrors(t *testing.T) {
	var body, auth string
	srv := prServer(t, `{"title":"","body":"b"}`, &body, &auth)
	d := &OpenAICompatClient{BaseURL: srv.URL, Model: "m"}
	if _, err := d.GeneratePRDraft(context.Background(), []string{"x"}, "diff"); err == nil {
		t.Error("an empty title must fail")
	}
	if _, err := d.GeneratePRDraft(context.Background(), nil, "  "); err == nil {
		t.Error("no commits and no diff must fail")
	}
	if _, err := (&OrcaRouterClient{BaseURL: srv.URL}).GeneratePRDraft(context.Background(), []string{"x"}, "d"); err == nil {
		t.Error("OrcaRouter without a key must fail")
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer bad.Close()
	d.BaseURL = bad.URL
	if _, err := d.GeneratePRDraft(context.Background(), []string{"x"}, "d"); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("err = %v", err)
	}
}

func TestNewPRDrafterFromEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	for _, k := range []string{"GITO_AI_PROVIDER", "GITO_AI_BASE_URL", "GITO_AI_MODEL", "GITO_AI_API_KEY", "ORCAROUTER_API_KEY"} {
		t.Setenv(k, "")
	}
	if _, err := NewPRDrafterFromEnv(); err == nil {
		t.Error("no provider configured must fail")
	}
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("GITO_AI_MODEL", "m")
	if d, err := NewPRDrafterFromEnv(); err != nil || d == nil {
		t.Fatalf("%v %v", d, err)
	}
}
