package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"golang.org/x/oauth2"
)

const (
	uberLoginBase        = "https://login.uber.com"
	uberSandboxLoginBase = "https://sandbox-login.uber.com"
)

// OAuthConfig captures env-driven OAuth settings.
type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Scopes       []string
}

// OAuthConfigFromEnv builds OAuth config from environment.
func OAuthConfigFromEnv() OAuthConfig {
	return OAuthConfig{
		ClientID:     strings.TrimSpace(os.Getenv("UBER_CLIENT_ID")),
		ClientSecret: strings.TrimSpace(os.Getenv("UBER_CLIENT_SECRET")),
		RedirectURL:  envOr("UBER_REDIRECT_URI", "http://127.0.0.1:8765/callback"),
		Scopes:       []string{"profile", "request", "offline_access"},
	}
}

// Validate ensures required fields are present.
func (c OAuthConfig) Validate() error {
	if c.ClientID == "" {
		return fmt.Errorf("auth: UBER_CLIENT_ID is required")
	}
	if c.ClientSecret == "" {
		return fmt.Errorf("auth: UBER_CLIENT_SECRET is required")
	}
	if c.RedirectURL == "" {
		return fmt.Errorf("auth: redirect URL is required")
	}
	return nil
}

// AuthorizeURL builds the interactive OAuth URL and state.
func (c OAuthConfig) AuthorizeURL() (url string, state string, err error) {
	if err := c.Validate(); err != nil {
		return "", "", err
	}
	o := c.oauth2Config()
	state, err = randomState()
	if err != nil {
		return "", "", err
	}
	return o.AuthCodeURL(state, oauth2.AccessTypeOffline), state, nil
}

// ExchangeCode exchanges an auth code for a token.
func (c OAuthConfig) ExchangeCode(ctx context.Context, code string) (*Token, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(code) == "" {
		return nil, fmt.Errorf("auth: code is required")
	}
	raw, err := c.oauth2Config().Exchange(ctx, strings.TrimSpace(code))
	if err != nil {
		return nil, fmt.Errorf("auth: exchange authorization code: %w", err)
	}
	return &Token{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		TokenType:    raw.TokenType,
		Expiry:       raw.Expiry,
	}, nil
}

func (c OAuthConfig) oauth2Config() *oauth2.Config {
	loginBase := uberLoginBase
	if strings.EqualFold(strings.TrimSpace(os.Getenv("UBER_ENVIRONMENT")), "sandbox") {
		loginBase = uberSandboxLoginBase
	}

	return &oauth2.Config{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:  loginBase + "/oauth/v2/authorize",
			TokenURL: loginBase + "/oauth/v2/token",
		},
		RedirectURL: c.RedirectURL,
		Scopes:      c.Scopes,
	}
}

func randomState() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("auth: generate oauth state: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
