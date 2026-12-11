package ai

import (
	"context"
	"fmt"
	"os"
	"strings"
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
func NewProviderFromEnv() (Provider, error) {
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
