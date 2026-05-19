package model

import "strings"

// Provider selects which LLM backend to use at runtime.
type Provider string

const (
	ProviderOpenCode Provider = "opencode"
	ProviderOpenAI   Provider = "openai"
	ProviderGemini   Provider = "gemini"
)

// ParseProvider normalizes LLM_PROVIDER; empty defaults to opencode.
func ParseProvider(raw string) Provider {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(ProviderOpenAI):
		return ProviderOpenAI
	case string(ProviderGemini):
		return ProviderGemini
	case string(ProviderOpenCode), "":
		return ProviderOpenCode
	default:
		return Provider(raw)
	}
}
