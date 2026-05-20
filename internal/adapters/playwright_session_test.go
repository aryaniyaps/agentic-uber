package adapters

import (
	"errors"
	"testing"
)

func TestIsUberAuthError(t *testing.T) {
	t.Parallel()
	if isUberAuthError(nil) {
		t.Fatal("nil should not be auth error")
	}
	if !isUberAuthError(errors.New("please sign in to continue")) {
		t.Fatal("expected sign-in message to match")
	}
	if isUberAuthError(errors.New("network timeout")) {
		t.Fatal("unexpected auth classification")
	}
}

func TestPersistedPlaywrightAuthReadyWithoutHostSession(t *testing.T) {
	t.Parallel()
	if playwrightSessionLoggedIn() {
		t.Skip("host has playwright uber session files")
	}
	if persistedPlaywrightAuthReady(nil) {
		t.Fatal("expected false without session files")
	}
}
