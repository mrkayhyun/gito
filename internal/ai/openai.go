package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var _ Provider = (*OpenAICompatClient)(nil)

// OpenAICompatClient calls any OpenAI-compatible chat completions endpoint,
// such as OpenAI, Ollama or LM Studio. APIKey is optional for local servers.
type OpenAICompatClient struct {
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
	// FullDiff sends the diff without redaction. Off by default; set from
	// GITO_AI_FULL_DIFF or ai.send_full_diff by the constructors.
	FullDiff bool
}

// NewOpenAICompatFromEnv builds a client from environment variables.
// GITO_AI_BASE_URL and GITO_AI_MODEL are required. GITO_AI_API_KEY is optional.
func NewOpenAICompatFromEnv() (*OpenAICompatClient, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("GITO_AI_BASE_URL")), "/")
	if baseURL == "" {
		return nil, errors.New("GITO_AI_BASE_URL is not set")
	}
	model := strings.TrimSpace(os.Getenv("GITO_AI_MODEL"))
	if model == "" {
		return nil, errors.New("GITO_AI_MODEL is not set")
	}
	return &OpenAICompatClient{
		APIKey:     strings.TrimSpace(os.Getenv("GITO_AI_API_KEY")),
		BaseURL:    baseURL,
		Model:      model,
		HTTPClient: &http.Client{Timeout: 35 * time.Second},
		FullDiff:   FullDiffFromEnv(),
	}, nil
}

// GenerateCommitSuggestion sends only the staged diff supplied by the caller.
func (c *OpenAICompatClient) GenerateCommitSuggestion(ctx context.Context, diff string) (Suggestion, error) {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" {
		return Suggestion{}, errors.New("AI base URL is empty")
	}
	if strings.TrimSpace(diff) == "" {
		return Suggestion{}, errors.New("staged diff is empty")
	}
	diff = PrepareDiff(diff, c.FullDiff).Text

	body, err := json.Marshal(chatRequest{
		Model: c.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "You write precise Conventional Commit messages for software changes."},
			{Role: "user", Content: commitPrompt + "\n\nSTAGED DIFF:\n" + diff},
		},
		Temperature: 0.2,
		MaxTokens:   300,
	})
	if err != nil {
		return Suggestion{}, fmt.Errorf("encode AI request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Suggestion{}, fmt.Errorf("build AI request: %w", err)
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "gito-ai-commit")

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 35 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return Suggestion{}, fmt.Errorf("call AI provider: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Suggestion{}, fmt.Errorf("read AI response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Suggestion{}, fmt.Errorf("AI provider returned %s: %s", resp.Status, strings.TrimSpace(string(respBody)))
	}

	var decoded chatResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return Suggestion{}, fmt.Errorf("decode AI response: %w", err)
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return Suggestion{}, errors.New(decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 {
		return Suggestion{}, errors.New("AI provider returned no choices")
	}
	return parseSuggestion(decoded.Choices[0].Message.Content)
}
