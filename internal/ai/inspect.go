package ai

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// Settings describes the AI provider configuration read from the environment.
// It never holds a secret value: API keys are reported only as set or not set,
// and BaseURL has any user info, query and fragment removed. gito doctor
// prints it.
type Settings struct {
	// Provider is the normalized GITO_AI_PROVIDER value ("orcarouter" when
	// unset). For an unknown value it holds that value as typed.
	Provider string
	// Explicit reports whether GITO_AI_PROVIDER was set.
	Explicit bool
	// Known reports whether Provider is one gito supports.
	Known bool
	// Model is the model that would be requested ("" when it is required and
	// missing).
	Model string
	// BaseURL is the endpoint with credentials, query and fragment stripped.
	BaseURL string
	// BaseURLErr is set when the configured base URL cannot be used.
	BaseURLErr error
	// KeyVar names the API key variable for the provider.
	KeyVar string
	// KeySet reports whether KeyVar holds a non-empty value.
	KeySet bool
	// KeyRequired reports whether the provider refuses to run without a key.
	KeyRequired bool
	// Missing lists required variables that are empty.
	Missing []string
	// FullDiffEnv reports whether GITO_AI_FULL_DIFF turns redaction off.
	FullDiffEnv bool
}

// Ready reports whether the provider would be built without error.
func (s Settings) Ready() bool {
	return s.Known && len(s.Missing) == 0 && s.BaseURLErr == nil
}

// PlainHTTP reports whether requests would go over unencrypted HTTP to a host
// other than the local machine.
func (s Settings) PlainHTTP() bool {
	u, err := url.Parse(s.BaseURL)
	if err != nil || u.Scheme != "http" {
		return false
	}
	return !isLoopback(u.Hostname())
}

// InspectEnv reads the same variables as NewProviderFromEnv and describes the
// result without contacting the provider.
func InspectEnv() Settings {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("GITO_AI_PROVIDER")))
	s := Settings{Provider: raw, Explicit: raw != "", FullDiffEnv: FullDiffFromEnv()}
	model := strings.TrimSpace(os.Getenv("GITO_AI_MODEL"))
	var baseURL string
	switch raw {
	case "", ProviderOrcaRouter:
		s.Provider, s.Known = ProviderOrcaRouter, true
		s.KeyVar, s.KeyRequired = "ORCAROUTER_API_KEY", true
		if model == "" {
			model = defaultOrcaRouterModel
		}
		baseURL = strings.TrimSpace(os.Getenv("ORCAROUTER_BASE_URL"))
		if baseURL == "" {
			baseURL = defaultOrcaRouterBaseURL
		}
	case ProviderOpenAI:
		s.Known = true
		s.KeyVar = "GITO_AI_API_KEY"
		baseURL = strings.TrimSpace(os.Getenv("GITO_AI_BASE_URL"))
		if baseURL == "" {
			s.Missing = append(s.Missing, "GITO_AI_BASE_URL")
		}
		if model == "" {
			s.Missing = append(s.Missing, "GITO_AI_MODEL")
		}
	default:
		return s
	}
	s.Model = model
	s.KeySet = strings.TrimSpace(os.Getenv(s.KeyVar)) != ""
	if s.KeyRequired && !s.KeySet {
		s.Missing = append([]string{s.KeyVar}, s.Missing...)
	}
	if baseURL != "" {
		s.BaseURL, s.BaseURLErr = SafeURL(strings.TrimRight(baseURL, "/"))
	}
	return s
}

// SafeURL checks that raw is an absolute http or https URL and returns it with
// user info, query and fragment removed, so it can be printed without leaking
// credentials embedded in the URL.
func SafeURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		// url.Error repeats the input, which may contain credentials.
		return "", fmt.Errorf("not a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("scheme must be http or https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("missing host")
	}
	clean := url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}
	return clean.String(), nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
