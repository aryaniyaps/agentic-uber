package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Token is the persisted OAuth token envelope for Uber.
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	Expiry       time.Time `json:"expiry,omitempty"`
}

// LoadTokenFromFile reads a token JSON document.
func LoadTokenFromFile(path string) (*Token, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tok Token
	if err := json.Unmarshal(b, &tok); err != nil {
		return nil, fmt.Errorf("auth: decode token file: %w", err)
	}
	if tok.AccessToken == "" {
		return nil, errors.New("auth: token file missing access_token")
	}
	return &tok, nil
}

// SaveTokenToFile writes token JSON with restricted permissions.
func SaveTokenToFile(path string, tok *Token) error {
	if tok == nil {
		return errors.New("auth: token is nil")
	}
	if tok.AccessToken == "" {
		return errors.New("auth: access token is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("auth: create token directory: %w", err)
	}
	b, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return fmt.Errorf("auth: encode token: %w", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("auth: write token file: %w", err)
	}
	return nil
}

// AccessTokenProvider provides an OAuth access token for API requests.
type AccessTokenProvider interface {
	Token(context.Context) (string, error)
}

// FileTokenProvider sources a token from disk on each request.
type FileTokenProvider struct {
	Path string
}

// Token loads the token and returns the access token string.
func (p FileTokenProvider) Token(_ context.Context) (string, error) {
	tok, err := LoadTokenFromFile(p.Path)
	if err != nil {
		return "", err
	}
	return tok.AccessToken, nil
}
