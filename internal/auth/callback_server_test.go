package auth

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestParseRedirectURI(t *testing.T) {
	t.Parallel()

	addr, path, err := parseRedirectURI("http://127.0.0.1:8765/callback")
	if err != nil {
		t.Fatalf("parseRedirectURI returned error: %v", err)
	}
	if addr != "127.0.0.1:8765" {
		t.Fatalf("unexpected addr %q", addr)
	}
	if path != "/callback" {
		t.Fatalf("unexpected path %q", path)
	}
}

func TestParseRedirectURIRejectsNonHTTP(t *testing.T) {
	t.Parallel()

	_, _, err := parseRedirectURI("https://127.0.0.1:8765/callback")
	if err == nil || !strings.Contains(err.Error(), "http scheme") {
		t.Fatalf("expected http scheme error, got %v", err)
	}
}

func TestCallbackServerWaitReceivesCodeAndState(t *testing.T) {
	addr := reserveAddr(t)
	redirectURI := "http://" + addr + "/callback"

	srv, err := NewCallbackServer(redirectURI)
	if err != nil {
		t.Fatalf("NewCallbackServer error: %v", err)
	}
	defer closeServer(t, srv)

	resp, err := http.Get(redirectURI + "?code=abc123&state=state-1")
	if err != nil {
		t.Fatalf("callback request failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected callback status: %d", resp.StatusCode)
	}

	waitCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	payload, err := srv.Wait(waitCtx)
	if err != nil {
		t.Fatalf("wait error: %v", err)
	}
	if payload.Code != "abc123" {
		t.Fatalf("unexpected code: %q", payload.Code)
	}
	if payload.State != "state-1" {
		t.Fatalf("unexpected state: %q", payload.State)
	}
}

func TestCallbackPayloadValidateErrorAndState(t *testing.T) {
	t.Parallel()

	err := (CallbackPayload{
		Error:            "access_denied",
		ErrorDescription: "user rejected",
	}).Validate("state-1")
	if err == nil || !strings.Contains(err.Error(), "oauth denied") {
		t.Fatalf("expected oauth denied error, got %v", err)
	}

	err = (CallbackPayload{
		Code:  "code-1",
		State: "different-state",
	}).Validate("state-1")
	if err == nil || !strings.Contains(err.Error(), "state mismatch") {
		t.Fatalf("expected state mismatch error, got %v", err)
	}
}

func TestCallbackServerCloseUnblocksWait(t *testing.T) {
	addr := reserveAddr(t)
	srv, err := NewCallbackServer("http://" + addr + "/callback")
	if err != nil {
		t.Fatalf("NewCallbackServer error: %v", err)
	}

	closeCtx, cancelClose := context.WithTimeout(context.Background(), time.Second)
	defer cancelClose()
	if err := srv.Close(closeCtx); err != nil {
		t.Fatalf("close error: %v", err)
	}

	waitCtx, cancelWait := context.WithTimeout(context.Background(), time.Second)
	defer cancelWait()
	_, err = srv.Wait(waitCtx)
	if err == nil || !strings.Contains(err.Error(), "callback server closed") {
		t.Fatalf("expected callback server closed error, got %v", err)
	}
}

func reserveAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve addr failed: %v", err)
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatalf("reserve addr close failed: %v", err)
	}
	return addr
}

func closeServer(t *testing.T, srv *CallbackServer) {
	t.Helper()
	closeCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Close(closeCtx); err != nil {
		t.Fatalf("callback server close failed: %v", err)
	}
}
