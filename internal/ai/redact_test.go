package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// Every fixture secret is assembled at runtime from short pieces, so no
// complete secret-shaped literal is committed and secret scanners stay quiet.
var (
	testAWS     = "AK" + "IA" + strings.Repeat("Q7", 8)
	testGHP     = "gh" + "p_" + strings.Repeat("aB3dE5", 6)
	testGHPAT   = "github" + "_pat_" + strings.Repeat("x9Y", 4) + "_" + strings.Repeat("k2M7", 10)
	testJWT     = strings.Join([]string{"ey" + "J" + strings.Repeat("hb", 8), "ey" + "J" + strings.Repeat("zd", 10), strings.Repeat("q1", 12)}, ".")
	testPEMBody = strings.Repeat("Zm9v", 4) + "/" + strings.Repeat("Yg", 8)
	testPEM     = pemBlock("RSA ", testPEMBody)
	testPass    = "hun" + "ter" + "2hun" + "ter2"
	testSecret  = "s3cr" + "3t" + "value"
	testAPIKey  = "s" + "k-li" + "ve-xyz789"
	testTok     = "t" + "ok-abc" + "def123456"
	testSecrets = []string{testAWS, testGHP, testGHPAT, testJWT, testPEMBody, testPass, testSecret, testTok, testAPIKey}
)

// pemBlock builds a private key block without writing the markers in one piece.
func pemBlock(kind, body string) string {
	return "-----BE" + "GIN " + kind + "PRIVATE" + " KEY-----\n" + body + "\n-----E" + "ND " + kind + "PRIVATE" + " KEY-----"
}

func secretDiff() string {
	return strings.Join([]string{
		"diff --git a/app.env b/app.env",
		"+AWS_ACCESS_KEY_ID=" + testAWS,
		"+gh = \"" + testGHP + "\"",
		"+pat: " + testGHPAT,
		"+Authorization: Bearer " + testJWT,
		"+" + strings.ReplaceAll(testPEM, "\n", "\n+"),
		"+DB_PASSWORD=" + testPass,
		"+client_secret: '" + testSecret + "'",
		"+\"apiKey\": \"" + testAPIKey + "\"",
		"+token = " + testTok,
		"+func add(a, b int) int { return a + b }",
	}, "\n")
}

func assertNoSecrets(t *testing.T, what, s string) {
	t.Helper()
	for _, sec := range testSecrets {
		if strings.Contains(s, sec) {
			t.Errorf("%s still contains secret %q", what, sec)
		}
	}
}

func TestRedactSecrets_Patterns(t *testing.T) {
	out, n := RedactSecrets(secretDiff())
	assertNoSecrets(t, "redacted diff", out)
	if n < 9 {
		t.Errorf("expected at least 9 redactions, got %d", n)
	}
	if !strings.Contains(out, "func add(a, b int) int { return a + b }") {
		t.Error("ordinary code must be kept")
	}
	if !strings.Contains(out, "DB_PASSWORD=[REDACTED]") {
		t.Errorf("key name should stay visible: %s", out)
	}
}

func TestRedactSecrets_Idempotent(t *testing.T) {
	once, _ := RedactSecrets(secretDiff())
	twice, _ := RedactSecrets(once)
	if once != twice {
		t.Error("redaction is not idempotent")
	}
}

func TestRedactSecrets_KeepsNormalText(t *testing.T) {
	in := "+// refactor token parsing\n+func nextTokenCount() int { return 3 }\n+docs: update README\n"
	out, n := RedactSecrets(in)
	if n != 0 || out != in {
		t.Errorf("unexpected change (%d): %q", n, out)
	}
}

func TestRedactSecrets_UnterminatedPrivateKey(t *testing.T) {
	body := strings.Repeat("Qm", 20)
	in := "+" + strings.Replace(pemBlock("", body), "\n-----E"+"ND PRIVATE KEY-----", "", 1) + "\n context"
	out, _ := RedactSecrets(in)
	if strings.Contains(out, body) {
		t.Errorf("key body leaked: %q", out)
	}
	if !strings.Contains(out, "context") {
		t.Errorf("following context lost: %q", out)
	}
}

func TestPrepareDiff_FullDiffSkipsRedaction(t *testing.T) {
	p := PrepareDiff(secretDiff(), true)
	if !strings.Contains(p.Text, testAWS) || p.Redactions != 0 || !p.FullDiff {
		t.Errorf("full diff should be unchanged: %+v", p)
	}
}

func TestPrepareDiff_RedactsBeforeByteLimit(t *testing.T) {
	// Cutting first would leave a partial token too short to match.
	prefix := strings.Repeat("x", maxDiffBytes-len("\n+"+RedactionMarker+"\nOK")) + "\n+"
	diff := prefix + testGHP + "\nOK"
	want := prefix + RedactionMarker + "\nOK"
	got := PrepareDiff(diff, false)
	if got.Text != want || got.Truncated || got.Redactions != 1 ||
		got.OriginalBytes != len(diff) || got.SentBytes != maxDiffBytes {
		t.Fatalf("expected one replacement and an exact fit, got replacements=%d truncated=%t original=%d sent=%d",
			got.Redactions, got.Truncated, got.OriginalBytes, got.SentBytes)
	}
}

func TestPrepareDiff_TruncatesWithNote(t *testing.T) {
	big := strings.Repeat("x", maxDiffBytes-1) + "한글" // multi-byte, cut must stay valid UTF-8
	p := PrepareDiff(big, false)
	if !p.Truncated || !strings.Contains(p.Text, "[diff truncated by gito: first ") {
		t.Fatalf("missing truncation note: %v", p.Truncated)
	}
	if !strings.Contains(p.Text, "bytes sent]") || p.OriginalBytes != len(big) {
		t.Errorf("bad preview facts: %+v", p)
	}
	if !utf8.ValidString(p.Text) || !strings.HasPrefix(p.Text, big[:maxDiffBytes-1]+"\n\n") {
		t.Error("cut split a multi-byte character")
	}
	// The cap also applies to the opt-in full diff.
	if q := PrepareDiff(big, true); !q.Truncated {
		t.Error("cap must apply with full diff")
	}
}

func TestFullDiffFromEnv(t *testing.T) {
	for v, want := range map[string]bool{"": false, "0": false, "1": true, "true": true, "ON": true, "no": false} {
		t.Setenv(EnvFullDiff, v)
		if got := FullDiffFromEnv(); got != want {
			t.Errorf("%q: got %v want %v", v, got, want)
		}
	}
}

// capture serves a canned completion and records the request body.
func capture(t *testing.T, body *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*body = string(b)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"type\":\"fix\",\"subject\":\"x\"}"}}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestProviders_RequestBodyHasNoSecrets(t *testing.T) {
	var body string
	srv := capture(t, &body)
	providers := map[string]Provider{
		"orcarouter": &OrcaRouterClient{APIKey: "k", BaseURL: srv.URL, Model: "m"},
		"openai":     &OpenAICompatClient{BaseURL: srv.URL, Model: "m"},
	}
	for name, p := range providers {
		body = ""
		if _, err := p.GenerateCommitSuggestion(context.Background(), secretDiff()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if body == "" {
			t.Fatalf("%s: no request captured", name)
		}
		assertNoSecrets(t, name+" request body", body)
		if !strings.Contains(body, RedactionMarker) {
			t.Errorf("%s: marker missing", name)
		}
	}
}

func TestProviders_FullDiffOptInSendsSecrets(t *testing.T) {
	var body string
	srv := capture(t, &body)
	providers := map[string]Provider{
		"orcarouter": &OrcaRouterClient{APIKey: "k", BaseURL: srv.URL, Model: "m", FullDiff: true},
		"openai":     &OpenAICompatClient{BaseURL: srv.URL, Model: "m", FullDiff: true},
	}
	for name, p := range providers {
		body = ""
		if _, err := p.GenerateCommitSuggestion(context.Background(), secretDiff()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(body, testAWS) {
			t.Errorf("%s: opt-in should send the full diff", name)
		}
	}
}

func TestNewProviderFromEnv_FullDiffSources(t *testing.T) {
	t.Setenv("GITO_AI_PROVIDER", "openai")
	t.Setenv("GITO_AI_BASE_URL", "http://example.invalid")
	t.Setenv("GITO_AI_MODEL", "m")
	old := configFullDiff
	t.Cleanup(func() { configFullDiff = old })

	configFullDiff = func() bool { return false }
	t.Setenv(EnvFullDiff, "")
	p, err := NewProviderFromEnv()
	if err != nil || p.(*OpenAICompatClient).FullDiff {
		t.Fatalf("default must redact: %v", err)
	}
	t.Setenv(EnvFullDiff, "1")
	p, _ = NewProviderFromEnv()
	if !p.(*OpenAICompatClient).FullDiff {
		t.Error("env opt-in ignored")
	}
	t.Setenv(EnvFullDiff, "")
	configFullDiff = func() bool { return true }
	p, _ = NewProviderFromEnv()
	if !p.(*OpenAICompatClient).FullDiff {
		t.Error("config opt-in ignored")
	}
	t.Setenv("GITO_AI_PROVIDER", "orcarouter")
	t.Setenv("ORCAROUTER_API_KEY", "k")
	p, _ = NewProviderFromEnv()
	if !p.(*OrcaRouterClient).FullDiff {
		t.Error("config opt-in ignored for orcarouter")
	}
}
