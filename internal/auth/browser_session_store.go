package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const BrowserSessionSchemaVersion = 1

// BrowserSessionArtifacts stores browser state needed to restore an authenticated session.
type BrowserSessionArtifacts struct {
	Cookies      []map[string]any  `json:"cookies,omitempty"`
	LocalStorage map[string]string `json:"local_storage,omitempty"`
	SessionStore map[string]string `json:"session_storage,omitempty"`
	Metadata     map[string]any    `json:"metadata,omitempty"`
}

// BrowserSession stores persisted, encrypted browser authentication state.
type BrowserSession struct {
	SchemaVersion int                     `json:"schema_version"`
	SavedAt       time.Time               `json:"saved_at"`
	ExpiresAt     time.Time               `json:"expires_at,omitempty"`
	Artifacts     BrowserSessionArtifacts `json:"artifacts"`
}

type browserSessionEnvelope struct {
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

// BrowserSessionStore encrypts/decrypts browser session artifacts to/from disk.
type BrowserSessionStore struct {
	path string
	key  []byte
}

// NewBrowserSessionStore creates an encrypted file-backed browser session store.
func NewBrowserSessionStore(path string, rawKey string) (*BrowserSessionStore, error) {
	if path == "" {
		return nil, errors.New("auth: browser session path is required")
	}
	key, err := decodeSessionKey(rawKey)
	if err != nil {
		return nil, err
	}
	return &BrowserSessionStore{
		path: path,
		key:  key,
	}, nil
}

// Path returns the backing encrypted session file path.
func (s *BrowserSessionStore) Path() string {
	return s.path
}

// Save encrypts and writes the browser session to disk.
func (s *BrowserSessionStore) Save(session BrowserSession) error {
	if len(s.key) == 0 {
		return errors.New("auth: browser session encryption key is not configured")
	}
	if session.SchemaVersion == 0 {
		session.SchemaVersion = BrowserSessionSchemaVersion
	}
	if session.SavedAt.IsZero() {
		session.SavedAt = time.Now().UTC()
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("auth: create browser session directory: %w", err)
	}

	plain, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("auth: encode browser session: %w", err)
	}
	env, err := s.encrypt(plain)
	if err != nil {
		return err
	}
	payload, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("auth: encode browser session envelope: %w", err)
	}
	if err := os.WriteFile(s.path, payload, 0o600); err != nil {
		return fmt.Errorf("auth: write browser session file: %w", err)
	}
	return nil
}

// Load decrypts and returns the persisted browser session.
func (s *BrowserSessionStore) Load() (BrowserSession, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return BrowserSession{}, err
	}
	var env browserSessionEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return BrowserSession{}, fmt.Errorf("auth: decode browser session envelope: %w", err)
	}
	plain, err := s.decrypt(env)
	if err != nil {
		return BrowserSession{}, err
	}
	var session BrowserSession
	if err := json.Unmarshal(plain, &session); err != nil {
		return BrowserSession{}, fmt.Errorf("auth: decode browser session payload: %w", err)
	}
	if session.SchemaVersion <= 0 {
		return BrowserSession{}, errors.New("auth: browser session payload missing schema_version")
	}
	return session, nil
}

func (s *BrowserSessionStore) encrypt(plain []byte) (browserSessionEnvelope, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return browserSessionEnvelope{}, fmt.Errorf("auth: create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return browserSessionEnvelope{}, fmt.Errorf("auth: create gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return browserSessionEnvelope{}, fmt.Errorf("auth: generate browser session nonce: %w", err)
	}
	ciphertext := gcm.Seal(nil, nonce, plain, nil)
	return browserSessionEnvelope{
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

func (s *BrowserSessionStore) decrypt(env browserSessionEnvelope) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, fmt.Errorf("auth: create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("auth: create gcm: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, fmt.Errorf("auth: decode nonce: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("auth: decode ciphertext: %w", err)
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("auth: decrypt browser session: %w", err)
	}
	return plain, nil
}

func decodeSessionKey(raw string) ([]byte, error) {
	if raw == "" {
		return nil, errors.New("auth: UBER_BROWSER_SESSION_KEY is required")
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("auth: UBER_BROWSER_SESSION_KEY must be base64: %w", err)
	}
	switch len(decoded) {
	case 16, 24, 32:
		return decoded, nil
	default:
		return nil, fmt.Errorf("auth: UBER_BROWSER_SESSION_KEY decoded length %d is invalid (must be 16, 24, or 32 bytes)", len(decoded))
	}
}
