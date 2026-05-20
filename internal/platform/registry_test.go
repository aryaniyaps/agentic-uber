package platform

import (
	"os"
	"strings"
	"testing"
)

func TestNewMarketplaceAdapterFromEnv_UberBrowserRequiresKey(t *testing.T) {
	t.Setenv("MARKETPLACE", "uber-browser")
	t.Setenv("UBER_BROWSER_SESSION_KEY", "")
	t.Setenv("GOOGLE_MAPS_API_KEY", "test-key")

	_, err := NewMarketplaceAdapterFromEnv()
	if err == nil {
		t.Fatal("NewMarketplaceAdapterFromEnv() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "UBER_BROWSER_SESSION_KEY") {
		t.Fatalf("error = %q, want mention of UBER_BROWSER_SESSION_KEY", err.Error())
	}
}

func TestNewMarketplaceAdapterFromEnv_UberBrowserPlaywrightDefaultDoesNotRequireBrowserUseAPIKey(t *testing.T) {
	t.Setenv("MARKETPLACE", "uber-browser")
	t.Setenv("UBER_BROWSER_SESSION_KEY", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	t.Setenv("BROWSER_USE_API_KEY", "")
	t.Setenv("UBER_BROWSER_RUNTIME", "")
	t.Setenv("GOOGLE_MAPS_API_KEY", "test-key")

	_, err := NewMarketplaceAdapterFromEnv()
	if err != nil {
		t.Fatalf("NewMarketplaceAdapterFromEnv() error = %v, want nil", err)
	}
}

func TestNewMarketplaceAdapterFromEnv_UberBrowserUseDisabledByDefault(t *testing.T) {
	t.Setenv("MARKETPLACE", "uber-browser")
	t.Setenv("UBER_BROWSER_RUNTIME", "browser-use-cloud")
	t.Setenv("UBER_BROWSER_SESSION_KEY", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	t.Setenv("BROWSER_USE_API_KEY", "test-key")
	t.Setenv("AGENTIC_UBER_ALLOW_BROWSER_USE", "")
	t.Setenv("GOOGLE_MAPS_API_KEY", "test-key")

	_, err := NewMarketplaceAdapterFromEnv()
	if err == nil {
		t.Fatal("NewMarketplaceAdapterFromEnv() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "playwright-mcp") {
		t.Fatalf("error = %q, want mention of playwright-mcp", err.Error())
	}
}

func TestNewMarketplaceAdapterFromEnv_UnsupportedMarketplace(t *testing.T) {
	t.Setenv("MARKETPLACE", "unknown")
	t.Setenv("GOOGLE_MAPS_API_KEY", "test-key")
	defer os.Unsetenv("MARKETPLACE")

	_, err := NewMarketplaceAdapterFromEnv()
	if err == nil {
		t.Fatal("NewMarketplaceAdapterFromEnv() error = nil, want non-nil")
	}
}
