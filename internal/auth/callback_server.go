package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const callbackServeShutdownTimeout = 2 * time.Second

// CallbackPayload contains OAuth callback query values.
type CallbackPayload struct {
	Code             string
	State            string
	Error            string
	ErrorDescription string
}

// Validate checks callback payload integrity for OAuth completion.
func (p CallbackPayload) Validate(expectedState string) error {
	if p.Error != "" {
		if p.ErrorDescription != "" {
			return fmt.Errorf("auth: oauth denied: %s (%s)", p.Error, p.ErrorDescription)
		}
		return fmt.Errorf("auth: oauth denied: %s", p.Error)
	}
	if strings.TrimSpace(p.Code) == "" {
		return errors.New("auth: callback missing code")
	}
	if strings.TrimSpace(expectedState) == "" {
		return errors.New("auth: expected oauth state is empty")
	}
	if p.State != expectedState {
		return fmt.Errorf("auth: state mismatch: expected %q, got %q", expectedState, p.State)
	}
	return nil
}

// CallbackServer listens for a single OAuth redirect callback.
type CallbackServer struct {
	server    *http.Server
	listener  net.Listener
	path      string
	payloadCh chan CallbackPayload
	errCh     chan error
	closeOnce sync.Once
}

// NewCallbackServer starts a callback server for the provided redirect URI.
func NewCallbackServer(redirectURI string) (*CallbackServer, error) {
	addr, path, err := parseRedirectURI(redirectURI)
	if err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("auth: start callback server at %s: %w", addr, err)
	}

	s := &CallbackServer{
		listener:  ln,
		path:      path,
		payloadCh: make(chan CallbackPayload, 1),
		errCh:     make(chan error, 1),
	}

	mux := http.NewServeMux()
	mux.HandleFunc(path, s.handleCallback)
	s.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		if err := s.server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case s.errCh <- fmt.Errorf("auth: callback server failed: %w", err):
			default:
			}
		}
	}()

	return s, nil
}

func parseRedirectURI(redirectURI string) (addr, path string, err error) {
	if strings.TrimSpace(redirectURI) == "" {
		return "", "", errors.New("auth: redirect URI is required")
	}
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", "", fmt.Errorf("auth: parse redirect URI: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return "", "", fmt.Errorf("auth: redirect URI must use http scheme, got %q", u.Scheme)
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", "", errors.New("auth: redirect URI must include host")
	}

	return u.Host, firstPathOrRoot(u.Path), nil
}

func firstPathOrRoot(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// Wait blocks until either the callback payload arrives or context/server fails.
func (s *CallbackServer) Wait(ctx context.Context) (CallbackPayload, error) {
	if s == nil {
		return CallbackPayload{}, errors.New("auth: callback server is nil")
	}
	select {
	case payload := <-s.payloadCh:
		return payload, nil
	case err := <-s.errCh:
		return CallbackPayload{}, err
	case <-ctx.Done():
		return CallbackPayload{}, fmt.Errorf("auth: waiting for callback: %w", ctx.Err())
	}
}

// Close shuts down the callback server.
func (s *CallbackServer) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), callbackServeShutdownTimeout)
		defer cancel()
	}
	err := s.server.Shutdown(ctx)
	s.closeOnce.Do(func() {
		select {
		case s.errCh <- errors.New("auth: callback server closed"):
		default:
		}
	})
	return err
}

func (s *CallbackServer) handleCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	payload := CallbackPayload{
		Code:             strings.TrimSpace(q.Get("code")),
		State:            strings.TrimSpace(q.Get("state")),
		Error:            strings.TrimSpace(q.Get("error")),
		ErrorDescription: strings.TrimSpace(q.Get("error_description")),
	}

	select {
	case s.payloadCh <- payload:
	default:
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if payload.Error != "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintln(w, "OAuth authorization was denied. You can close this tab and retry.")
		return
	}
	if payload.Code == "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintln(w, "OAuth callback did not include a code. You can close this tab and retry.")
		return
	}
	_, _ = fmt.Fprintln(w, "Authorization received. You can close this tab and return to the terminal.")
}
