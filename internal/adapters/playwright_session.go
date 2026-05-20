package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/auth"
)

func playwrightSessionDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".striderlabs", "uber")
}

// playwrightSessionLoggedIn matches MCP session.isLoggedIn(): both cookie and auth files exist.
func playwrightSessionLoggedIn() bool {
	dir := playwrightSessionDir()
	if dir == "" {
		return false
	}
	_, errCookies := os.Stat(filepath.Join(dir, "cookies.json"))
	_, errAuth := os.Stat(filepath.Join(dir, "auth.json"))
	return errCookies == nil && errAuth == nil
}

func authPollInterval() time.Duration {
	ms := envInt("UBER_BROWSER_AUTH_POLL_INTERVAL_MS", 500)
	if ms < 250 {
		ms = 250
	}
	if ms > 5000 {
		ms = 5000
	}
	return time.Duration(ms) * time.Millisecond
}

func readyPlaywrightArtifacts(metadata map[string]any) *auth.BrowserSessionArtifacts {
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["auth_stage"] = "ready"
	metadata["auth_provider"] = "playwright-mcp"
	return &auth.BrowserSessionArtifacts{
		LocalStorage: map[string]string{},
		SessionStore: map[string]string{},
		Metadata:     metadata,
	}
}

// persistedPlaywrightAuthReady is true when Playwright MCP has a saved Uber session on disk.
func persistedPlaywrightAuthReady(_ map[string]any) bool {
	return playwrightSessionLoggedIn()
}

func playwrightSessionExpiresAt() time.Time {
	days := envInt("UBER_BROWSER_SESSION_TTL_DAYS", 90)
	if days < 1 {
		days = 1
	}
	if days > 365 {
		days = 365
	}
	return time.Now().UTC().Add(time.Duration(days) * 24 * time.Hour)
}

// invalidatePlaywrightSession removes persisted Playwright Uber session files.
func invalidatePlaywrightSession() {
	dir := playwrightSessionDir()
	if dir == "" {
		return
	}
	for _, name := range []string{"cookies.json", "auth.json", "route.json", "cookies.import.json"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

func isPreviewRideOption(id, productName string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	productName = strings.ToLower(strings.TrimSpace(productName))
	return strings.Contains(id, "preview") || strings.Contains(productName, "preview")
}

func isUberAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	markers := []string{
		"not logged in",
		"sign in",
		"sign-in",
		"login",
		"authenticate",
		"authentication",
		"auth required",
		"session expired",
		"finish sign-in",
		"browser-auth",
	}
	for _, marker := range markers {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
