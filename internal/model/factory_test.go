package model

import (
	"os"
	"testing"
)

func TestLoadConfigFromEnv_defaultsOpenCode(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "")
	t.Setenv("LLM_MODEL", "")
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("OPENCODE_GO_API_KEY", "test-key")

	cfg := LoadConfigFromEnv()
	if cfg.Provider != ProviderOpenCode {
		t.Fatalf("Provider = %q, want opencode", cfg.Provider)
	}
	if cfg.Model != "deepseek-v4-pro" {
		t.Fatalf("Model = %q, want deepseek-v4-pro", cfg.Model)
	}
	if cfg.BaseURL != "https://opencode.ai/zen/go/v1" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.APIKey != "test-key" {
		t.Fatalf("APIKey not loaded from OPENCODE_GO_API_KEY")
	}
}

func TestLoadConfigFromEnv_openai(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "openai")
	t.Setenv("OPENAI_API_KEY", "sk-test")
	t.Setenv("LLM_MODEL", "gpt-4o")

	cfg := LoadConfigFromEnv()
	if cfg.Provider != ProviderOpenAI {
		t.Fatalf("Provider = %q, want openai", cfg.Provider)
	}
	if cfg.Model != "gpt-4o" {
		t.Fatalf("Model = %q", cfg.Model)
	}
	if cfg.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestLoadConfigFromEnv_openaiFallsBackToSharedKey(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "openai")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("LLM_API_KEY", "shared-key")
	t.Setenv("LLM_MODEL", "")

	cfg := LoadConfigFromEnv()
	if cfg.APIKey != "shared-key" {
		t.Fatalf("APIKey = %q, want shared-key", cfg.APIKey)
	}
	if cfg.Model != "gpt-4o-mini" {
		t.Fatalf("Model = %q, want gpt-4o-mini", cfg.Model)
	}
}

func TestLoadConfigFromEnv_gemini(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "gemini")
	t.Setenv("GOOGLE_API_KEY", "gemini-key")
	os.Unsetenv("GEMINI_API_KEY")

	cfg := LoadConfigFromEnv()
	if cfg.Provider != ProviderGemini {
		t.Fatalf("Provider = %q, want gemini", cfg.Provider)
	}
	if cfg.GeminiAPIKey != "gemini-key" {
		t.Fatalf("GeminiAPIKey not set")
	}
	if cfg.Model != "gemini-2.5-flash" {
		t.Fatalf("Model = %q, want default gemini-2.5-flash", cfg.Model)
	}
}

func TestLoadConfigFromEnv_geminiFallsBackToGeminiAPIKey(t *testing.T) {
	t.Setenv("LLM_PROVIDER", "gemini")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "gemini-fallback")
	t.Setenv("LLM_MODEL", "")

	cfg := LoadConfigFromEnv()
	if cfg.GeminiAPIKey != "gemini-fallback" {
		t.Fatalf("GeminiAPIKey = %q, want gemini-fallback", cfg.GeminiAPIKey)
	}
}

func TestParseProvider(t *testing.T) {
	if ParseProvider("") != ProviderOpenCode {
		t.Fatal("empty should default to opencode")
	}
	if ParseProvider("OPENAI") != ProviderOpenAI {
		t.Fatal("case insensitive")
	}
}
