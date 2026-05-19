package model

import (
	"context"
	"fmt"
	"os"

	adkopenai "github.com/huytd/adk-openai-go"
	"google.golang.org/adk/model"
	"google.golang.org/adk/model/gemini"
	"google.golang.org/genai"
)

// Config holds shared and provider-specific LLM settings (typically from env).
type Config struct {
	Provider Provider
	Model    string

	// OpenAI-compatible (opencode + openai providers)
	APIKey  string
	BaseURL string

	// Gemini
	GeminiAPIKey string
}

// LoadConfigFromEnv reads LLM settings. Provider defaults to opencode.
func LoadConfigFromEnv() Config {
	provider := ParseProvider(os.Getenv("LLM_PROVIDER"))
	cfg := Config{
		Provider: provider,
		Model:    os.Getenv("LLM_MODEL"),
	}

	switch provider {
	case ProviderGemini:
		cfg.GeminiAPIKey = firstNonEmpty(
			os.Getenv("GOOGLE_API_KEY"),
			os.Getenv("GEMINI_API_KEY"),
		)
		if cfg.Model == "" {
			cfg.Model = "gemini-2.5-flash"
		}
	case ProviderOpenAI:
		cfg.APIKey = firstNonEmpty(
			os.Getenv("OPENAI_API_KEY"),
			os.Getenv("LLM_API_KEY"),
		)
		cfg.BaseURL = envOr("LLM_BASE_URL", "https://api.openai.com/v1")
		if cfg.Model == "" {
			cfg.Model = "gpt-4o-mini"
		}
	default: // opencode
		cfg.APIKey = firstNonEmpty(
			os.Getenv("OPENCODE_GO_API_KEY"),
			os.Getenv("LLM_API_KEY"),
		)
		cfg.BaseURL = envOr("LLM_BASE_URL", "https://opencode.ai/zen/go/v1")
		if cfg.Model == "" {
			cfg.Model = "deepseek-v4-pro"
		}
	}

	return cfg
}

// NewFromEnv creates an ADK model.LLM from environment variables.
func NewFromEnv(ctx context.Context) (model.LLM, error) {
	return New(ctx, LoadConfigFromEnv())
}

// New creates an ADK model.LLM for the given configuration.
func New(ctx context.Context, cfg Config) (model.LLM, error) {
	switch cfg.Provider {
	case ProviderGemini:
		return newGemini(ctx, cfg)
	case ProviderOpenAI, ProviderOpenCode:
		return newOpenAICompatible(ctx, cfg)
	default:
		return nil, fmt.Errorf("model: unknown LLM_PROVIDER %q (want opencode, openai, or gemini)", cfg.Provider)
	}
}

func newGemini(ctx context.Context, cfg Config) (model.LLM, error) {
	if cfg.GeminiAPIKey == "" {
		return nil, fmt.Errorf("model: gemini provider requires GOOGLE_API_KEY or GEMINI_API_KEY")
	}
	return gemini.NewModel(ctx, cfg.Model, &genai.ClientConfig{
		APIKey: cfg.GeminiAPIKey,
	})
}

func newOpenAICompatible(ctx context.Context, cfg Config) (model.LLM, error) {
	if cfg.APIKey == "" {
		switch cfg.Provider {
		case ProviderOpenAI:
			return nil, fmt.Errorf("model: openai provider requires OPENAI_API_KEY or LLM_API_KEY")
		default:
			return nil, fmt.Errorf("model: opencode provider requires OPENCODE_GO_API_KEY or LLM_API_KEY")
		}
	}
	_ = ctx
	return adkopenai.NewModel(cfg.Model, &adkopenai.Config{
		APIKey:  cfg.APIKey,
		BaseURL: cfg.BaseURL,
	}), nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
