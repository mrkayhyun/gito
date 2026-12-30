package ai

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mrkayhyun/gito/internal/config"
)

// commitPrompt is the instruction shared by every provider.
const commitPrompt = `Analyze the staged git diff and propose one Conventional Commit message.
Return ONLY a JSON object with exactly these string fields:
{"type":"feat|fix|docs|style|refactor|test|chore","scope":"optional short scope","subject":"imperative subject, max 50 chars","body":"optional concise body"}
Do not use markdown fences. Do not include commentary. Base the answer only on the diff.`

// Provider generates a commit message suggestion from a staged diff.
// Implement it to plug in a backend other than OrcaRouter.
type Provider interface {
	GenerateCommitSuggestion(ctx context.Context, diff string) (Suggestion, error)
}

// Provider names accepted by GITO_AI_PROVIDER.
const (
	ProviderOrcaRouter = "orcarouter"
	ProviderOpenAI     = "openai"
)

// NewProviderFromEnv selects a provider using GITO_AI_PROVIDER.
// An empty value selects OrcaRouter, which keeps the previous behavior.
//
// Secret redaction is on unless GITO_AI_FULL_DIFF or ai.send_full_diff opts in.
func NewProviderFromEnv() (Provider, error) {
	p, err := newProviderFromEnv()
	if err != nil {
		return nil, err
	}
	if configFullDiff() {
		switch c := p.(type) {
		case *OrcaRouterClient:
			c.FullDiff = true
		case *OpenAICompatClient:
			c.FullDiff = true
		}
	}
	return p, nil
}

// configFullDiff reads ai.send_full_diff. It is a variable so tests can
// replace it.
var configFullDiff = userFullDiff

// userFullDiff reads ai.send_full_diff from the user config only. A
// repository's ./gito.json is attacker controlled in a cloned repository and
// must not be able to switch off secret redaction.
func userFullDiff() bool {
	path, err := config.UserPath()
	if err != nil {
		return false
	}
	cfg, err := config.Read(path)
	return err == nil && cfg.AI.SendFullDiff
}

func newProviderFromEnv() (Provider, error) {
	name := strings.ToLower(strings.TrimSpace(os.Getenv("GITO_AI_PROVIDER")))
	switch name {
	case "", ProviderOrcaRouter:
		return NewOrcaRouterFromEnv()
	case ProviderOpenAI:
		return NewOpenAICompatFromEnv()
	default:
		return nil, fmt.Errorf("unknown GITO_AI_PROVIDER %q (use %q or %q)", name, ProviderOrcaRouter, ProviderOpenAI)
	}
}

// Available reports whether the selected provider is configured, and the name
// to show for it, so the user can see where the diff would go.
func Available() (name string, ok bool) {
	p, err := newProviderFromEnv()
	if err != nil {
		return "", false
	}
	if c, isOpenAI := p.(*OpenAICompatClient); isOpenAI {
		return c.Model, true
	}
	return "OrcaRouter AI", true
}
