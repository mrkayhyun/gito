package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const prSystemPrompt = "You write clear, factual GitHub pull request descriptions for software changes."

// prPrompt asks for a title and a Markdown body.
const prPrompt = `Write a pull request title and description from the commits and diff below.
Return ONLY a JSON object with exactly these string fields:
{"title":"imperative title, max 72 chars","body":"Markdown description: a short summary, then a bullet list of the main changes"}
Do not use markdown fences around the JSON. Do not invent changes that are not in the input.`

// PRDraft is an AI-written pull request title and body.
type PRDraft struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// PRDrafter writes a pull request draft. Both built-in providers implement it.
type PRDrafter interface {
	GeneratePRDraft(ctx context.Context, commits []string, diff string) (PRDraft, error)
}

var (
	_ PRDrafter = (*OrcaRouterClient)(nil)
	_ PRDrafter = (*OpenAICompatClient)(nil)
)

// NewPRDrafterFromEnv returns the provider NewProviderFromEnv selects, with
// the same redaction setting, as a PRDrafter.
func NewPRDrafterFromEnv() (PRDrafter, error) {
	p, err := NewProviderFromEnv()
	if err != nil {
		return nil, err
	}
	d, ok := p.(PRDrafter)
	if !ok {
		return nil, fmt.Errorf("AI provider %T cannot write pull request descriptions", p)
	}
	return d, nil
}

// prInput is the text sent to the provider before redaction and the size
// cap. Commit subjects go through the same redaction as the diff.
func prInput(commits []string, diff string) string {
	var sb strings.Builder
	sb.WriteString("COMMITS (oldest first):\n")
	for _, c := range commits {
		sb.WriteString("- " + c + "\n")
	}
	sb.WriteString("\nDIFF:\n" + diff)
	return sb.String()
}

func checkPRInput(commits []string, diff string) error {
	if len(commits) == 0 && strings.TrimSpace(diff) == "" {
		return errors.New("no commits or diff to describe")
	}
	return nil
}

// GeneratePRDraft sends the commit subjects and diff, redacted unless
// FullDiff is set, and returns the provider's draft.
func (c *OrcaRouterClient) GeneratePRDraft(ctx context.Context, commits []string, diff string) (PRDraft, error) {
	if c == nil || strings.TrimSpace(c.APIKey) == "" {
		return PRDraft{}, errors.New("OrcaRouter API key is empty")
	}
	if err := checkPRInput(commits, diff); err != nil {
		return PRDraft{}, err
	}
	text := PrepareDiff(prInput(commits, diff), c.FullDiff).Text
	content, err := postChat(ctx, c.HTTPClient, "OrcaRouter", c.BaseURL, c.APIKey, c.Model, prSystemPrompt, prPrompt+"\n\n"+text)
	if err != nil {
		return PRDraft{}, err
	}
	return parsePRDraft(content)
}

// GeneratePRDraft sends the commit subjects and diff, redacted unless
// FullDiff is set, and returns the provider's draft.
func (c *OpenAICompatClient) GeneratePRDraft(ctx context.Context, commits []string, diff string) (PRDraft, error) {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" {
		return PRDraft{}, errors.New("AI base URL is empty")
	}
	if err := checkPRInput(commits, diff); err != nil {
		return PRDraft{}, err
	}
	text := PrepareDiff(prInput(commits, diff), c.FullDiff).Text
	content, err := postChat(ctx, c.HTTPClient, "AI provider", c.BaseURL, c.APIKey, c.Model, prSystemPrompt, prPrompt+"\n\n"+text)
	if err != nil {
		return PRDraft{}, err
	}
	return parsePRDraft(content)
}

// postChat sends one chat completion request and returns the first choice's
// content. label names the provider in errors.
func postChat(ctx context.Context, httpClient *http.Client, label, baseURL, apiKey, model, system, user string) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model:       model,
		Messages:    []chatMessage{{Role: "system", Content: system}, {Role: "user", Content: user}},
		Temperature: 0.2,
		MaxTokens:   800,
	})
	if err != nil {
		return "", fmt.Errorf("encode %s request: %w", label, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build %s request: %w", label, err)
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "gito-ai-pr")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 35 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call %s: %w", label, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read %s response: %w", label, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%s returned %s: %s", label, resp.Status, strings.TrimSpace(string(respBody)))
	}
	var decoded chatResponse
	if err := json.Unmarshal(respBody, &decoded); err != nil {
		return "", fmt.Errorf("decode %s response: %w", label, err)
	}
	if decoded.Error != nil && decoded.Error.Message != "" {
		return "", errors.New(decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 {
		return "", fmt.Errorf("%s returned no choices", label)
	}
	return decoded.Choices[0].Message.Content, nil
}

func parsePRDraft(content string) (PRDraft, error) {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	var d PRDraft
	if err := json.Unmarshal([]byte(strings.TrimSpace(content)), &d); err != nil {
		return PRDraft{}, fmt.Errorf("parse AI pull request draft: %w", err)
	}
	d.Title = strings.Join(strings.Fields(d.Title), " ")
	d.Body = strings.TrimSpace(d.Body)
	if d.Title == "" {
		return PRDraft{}, errors.New("AI pull request draft has an empty title")
	}
	return d, nil
}
