package auth

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBrowserSessionStore_SaveLoadRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "session.enc")
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

	store, err := NewBrowserSessionStore(path, key)
	if err != nil {
		t.Fatalf("NewBrowserSessionStore() error = %v", err)
	}
	in := BrowserSession{
		SchemaVersion: BrowserSessionSchemaVersion,
		Artifacts: BrowserSessionArtifacts{
			Cookies: []map[string]any{
				{"name": "sid", "value": "abc"},
			},
			LocalStorage: map[string]string{"token": "secret"},
			SessionStore: map[string]string{"step": "2fa"},
		},
	}
	if err := store.Save(in); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	out, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if out.SchemaVersion != BrowserSessionSchemaVersion {
		t.Fatalf("SchemaVersion = %d, want %d", out.SchemaVersion, BrowserSessionSchemaVersion)
	}
	if len(out.Artifacts.Cookies) != 1 {
		t.Fatalf("Cookies length = %d, want 1", len(out.Artifacts.Cookies))
	}
	if got := out.Artifacts.LocalStorage["token"]; got != "secret" {
		t.Fatalf("LocalStorage[token] = %q, want %q", got, "secret")
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat() error = %v", err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("file mode = %#o, want %#o", got, 0o600)
		}
	}
}

func TestNewBrowserSessionStore_InvalidKey(t *testing.T) {
	t.Parallel()

	_, err := NewBrowserSessionStore("x", "not-base64")
	if err == nil {
		t.Fatal("NewBrowserSessionStore() error = nil, want non-nil")
	}
}
