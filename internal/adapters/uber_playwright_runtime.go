package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aryaniyaps/agentic-uber/internal/auth"
)

type uberPlaywrightRuntime struct {
	loginURL     string
	loginWaitSec int
	maxRetries   int
	client       *playwrightMCPClient
}

func newUberPlaywrightRuntime(cfg uberBrowserRuntimeConfig) (*uberPlaywrightRuntime, error) {
	command := strings.TrimSpace(cfg.Command)
	if command == "" {
		command = "npx"
	}
	args := cfg.CommandArgs
	if len(args) == 0 {
		args = []string{"-y", "@striderlabs/mcp-uber"}
	}
	loginTimeout := cfg.LoginTimeout
	if loginTimeout <= 0 {
		loginTimeout = 4 * time.Minute
	}
	bookingTimeout := cfg.BookingTimeout
	if bookingTimeout <= 0 {
		bookingTimeout = 5 * time.Minute
	}
	client, err := newPlaywrightMCPClient(playwrightMCPConfig{
		Command:         command,
		Args:            args,
		Timeout:         cfg.Timeout,
		BookingTimeout:  bookingTimeout,
		LoginTimeout:    loginTimeout,
		Env: map[string]string{
			"PLAYWRIGHT_MCP_EXECUTABLE_PATH": strings.TrimSpace(cfg.Executable),
			"PLAYWRIGHT_BOOKING_TIMEOUT_MS":  fmt.Sprintf("%d", bookingTimeout.Milliseconds()),
			"UBER_BROWSER_BOOKING_TIMEOUT_MS": fmt.Sprintf("%d", bookingTimeout.Milliseconds()),
		},
	})
	if err != nil {
		return nil, err
	}
	maxRetries := cfg.MaxRetries
	if maxRetries <= 0 {
		maxRetries = 2
	}
	loginURL := strings.TrimSpace(cfg.LoginURL)
	if loginURL == "" {
		loginURL = "https://m.uber.com/go/home"
	}
	loginWaitSec := envInt("UBER_BROWSER_LOGIN_WAIT_SECONDS", 180)
	if loginWaitSec < 30 {
		loginWaitSec = 30
	}
	return &uberPlaywrightRuntime{
		loginURL:     loginURL,
		loginWaitSec: loginWaitSec,
		maxRetries:   maxRetries,
		client:       client,
	}, nil
}

func (r *uberPlaywrightRuntime) Bootstrap(ctx context.Context, existing *auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(existing)
	if persistedPlaywrightAuthReady(metadata) {
		metadata["auth_stage"] = "ready"
		return browserRuntimeResult{
			Artifacts: readyPlaywrightArtifacts(metadata),
			ExpiresAt: playwrightSessionExpiresAt(),
		}, nil
	}
	if ready, res, err := r.bootstrapIfAuthenticated(ctx, metadata); ready {
		return res, err
	}

	metadata["playwright_login_url"] = r.loginURL
	metadata["auth_stage"] = "pending_manual_login"

	deadline := time.Now().Add(r.client.loginTimeout)

	errCh := make(chan error, 1)
	go func() {
		_, err := r.client.callToolMapWithTimeout(ctx, "login", map[string]any{
			"headless":     false,
			"wait_seconds": r.loginWaitSec,
		}, r.client.loginTimeout)
		errCh <- err
	}()

	poll := authPollInterval()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	drainLogin := func() {
		go func() {
			select {
			case <-errCh:
			case <-time.After(r.client.loginTimeout + 30*time.Second):
			}
		}()
	}

	for {
		if playwrightSessionLoggedIn() {
			if ready, res, resErr := r.bootstrapIfAuthenticated(ctx, metadata); ready {
				drainLogin()
				return res, resErr
			}
		}

		select {
		case <-ctx.Done():
			return browserRuntimeResult{}, ctx.Err()
		case err := <-errCh:
			if ready, res, resErr := r.bootstrapIfAuthenticated(ctx, metadata); ready {
				return res, resErr
			}
			if err != nil {
				if isBrowserClosedError(err) && r.maxRetries > 0 {
					return r.retryBootstrapLogin(ctx, metadata, existing)
				}
				return browserRuntimeResult{}, fmt.Errorf("uber-browser: playwright login bootstrap failed: %w", err)
			}
			if ready, res, resErr := r.bootstrapIfAuthenticated(ctx, metadata); ready {
				return res, resErr
			}
			return browserRuntimeResult{}, errors.New("uber-browser: login finished but session is not authenticated")
		case <-ticker.C:
			if ready, res, resErr := r.bootstrapIfAuthenticated(ctx, metadata); ready {
				drainLogin()
				return res, resErr
			}
			if time.Now().After(deadline) {
				return browserRuntimeResult{}, fmt.Errorf(
					"uber-browser: login not completed before timeout (%s)",
					r.client.loginTimeout,
				)
			}
		}
	}
}

func (r *uberPlaywrightRuntime) retryBootstrapLogin(ctx context.Context, metadata map[string]any, existing *auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	invalidatePlaywrightSession()
	metadata["auth_stage"] = "pending_manual_login"
	_, err := r.client.callToolMapWithTimeout(ctx, "login", map[string]any{
		"headless":     false,
		"wait_seconds": r.loginWaitSec,
	}, r.client.loginTimeout)
	if err != nil {
		return browserRuntimeResult{}, fmt.Errorf("uber-browser: playwright login retry failed: %w", err)
	}
	if ready, res, resErr := r.bootstrapIfAuthenticated(ctx, metadata); ready {
		return res, resErr
	}
	return browserRuntimeResult{}, errors.New("uber-browser: login retry finished but session is not authenticated")
}

func isBrowserClosedError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "has been closed") ||
		strings.Contains(msg, "target page") ||
		strings.Contains(msg, "browser has been closed")
}

func (r *uberPlaywrightRuntime) closePlaywrightBrowser(ctx context.Context) {
	_, _ = r.client.callToolMap(ctx, "close_browser", map[string]any{})
}

func (r *uberPlaywrightRuntime) bootstrapIfAuthenticated(ctx context.Context, metadata map[string]any) (bool, browserRuntimeResult, error) {
	if persistedPlaywrightAuthReady(metadata) {
		metadata["auth_stage"] = "ready"
		return true, browserRuntimeResult{
			Artifacts: readyPlaywrightArtifacts(metadata),
			ExpiresAt: playwrightSessionExpiresAt(),
		}, nil
	}
	statusPayload, err := r.client.callToolMap(ctx, "status", map[string]any{})
	if err == nil && isAuthenticated(statusPayload) {
		metadata["auth_stage"] = "ready"
		return true, browserRuntimeResult{
			Artifacts: readyPlaywrightArtifacts(metadata),
			ExpiresAt: playwrightSessionExpiresAt(),
		}, nil
	}
	return false, browserRuntimeResult{}, nil
}

func (r *uberPlaywrightRuntime) ValidatePickup(ctx context.Context, address string) error {
	if address == "" {
		return errors.New("uber-browser: pickup address is required")
	}
	_, err := r.client.callToolMapWithTimeout(ctx, "set_pickup", map[string]any{"address": address}, r.client.timeout)
	return err
}

func (r *uberPlaywrightRuntime) ValidateDestination(ctx context.Context, address string) error {
	if address == "" {
		return errors.New("uber-browser: destination address is required")
	}
	_, err := r.client.callToolMapWithTimeout(ctx, "set_destination", map[string]any{"address": address}, r.client.timeout)
	return err
}

func (r *uberPlaywrightRuntime) ListOptions(ctx context.Context, pickupQuery, dropoffQuery string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	if err := r.ValidatePickup(ctx, pickupQuery); err != nil {
		return browserRuntimeResult{}, err
	}
	if err := r.ValidateDestination(ctx, dropoffQuery); err != nil {
		return browserRuntimeResult{}, err
	}
	var out map[string]any
	var err error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		out, err = r.client.callToolMapWithTimeout(ctx, "get_ride_options", map[string]any{
			"pickup":      pickupQuery,
			"destination": dropoffQuery,
		}, r.client.bookingTimeout)
		if err == nil {
			break
		}
	}
	if err != nil {
		return browserRuntimeResult{}, err
	}
	options, normErr := normalizeRuntimeOptions(extractOutputMap(out))
	if normErr != nil {
		return browserRuntimeResult{}, normErr
	}
	metadata["auth_stage"] = "ready"
	return browserRuntimeResult{
		Options: options,
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: playwrightSessionExpiresAt(),
	}, nil
}

func (r *uberPlaywrightRuntime) CreateBooking(ctx context.Context, optionID string, session auth.BrowserSessionArtifacts, acceptSurge bool) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	out, err := r.client.callToolMapWithTimeout(ctx, "request_ride", map[string]any{
		"option_id":    optionID,
		"confirm":      true,
		"accept_surge": acceptSurge,
	}, r.client.bookingTimeout)
	if err != nil {
		return browserRuntimeResult{}, err
	}
	result := extractOutputMap(out)
	status := stringFromAny(result["status"])
	if strings.EqualFold(status, "fare_updated") {
		return browserRuntimeResult{}, surgeReconfirmationFromMap(optionID, result)
	}
	if err := ValidateRealBookingResult(status, stringFromAny(result["message"])); err != nil {
		return browserRuntimeResult{}, err
	}
	bookingID := stringCoalesce(
		stringFromAny(result["request_id"]),
		stringFromAny(result["booking_id"]),
		uuid.NewString(),
	)
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:         bookingID,
			Status:     defaultIfEmpty(stringFromAny(result["status"]), "booked"),
			OptionID:   optionID,
			Currency:   defaultIfEmpty(stringFromAny(result["currency"]), "INR"),
			PriceCents: intFromAny(result["price_cents"]),
		},
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: playwrightSessionExpiresAt(),
	}, nil
}

func (r *uberPlaywrightRuntime) GetBooking(ctx context.Context, bookingID string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	out, err := r.client.callToolMap(ctx, "get_ride_status", map[string]any{})
	if err != nil {
		return browserRuntimeResult{}, err
	}
	result := extractOutputMap(out)
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:         defaultIfEmpty(stringFromAny(result["request_id"]), bookingID),
			Status:     defaultIfEmpty(stringFromAny(result["status"]), "unknown"),
			OptionID:   stringFromAny(result["option_id"]),
			Currency:   defaultIfEmpty(stringFromAny(result["currency"]), "INR"),
			PriceCents: intFromAny(result["price_cents"]),
		},
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: playwrightSessionExpiresAt(),
	}, nil
}

func (r *uberPlaywrightRuntime) CancelBooking(ctx context.Context, bookingID string, reason string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	out, err := r.client.callToolMap(ctx, "cancel_ride", map[string]any{
		"confirm":  true,
		"reason":   reason,
		"headless": false,
	})
	if err != nil {
		return browserRuntimeResult{}, err
	}
	result := extractOutputMap(out)
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:           defaultIfEmpty(stringFromAny(result["request_id"]), bookingID),
			Status:       defaultIfEmpty(stringFromAny(result["status"]), "cancelled"),
			CancelReason: defaultIfEmpty(stringFromAny(result["cancel_reason"]), reason),
		},
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: playwrightSessionExpiresAt(),
	}, nil
}

func isAuthenticated(payload map[string]any) bool {
	result := extractOutputMap(payload)
	if ok, found := extractBool(result, "authenticated"); found {
		return ok
	}
	if ok, found := extractBool(payload, "authenticated"); found {
		return ok
	}
	return false
}

type playwrightMCPConfig struct {
	Command         string
	Args            []string
	Timeout         time.Duration
	BookingTimeout  time.Duration
	LoginTimeout    time.Duration
	Env             map[string]string
}

type playwrightMCPClient struct {
	command         string
	args            []string
	timeout         time.Duration
	bookingTimeout  time.Duration
	loginTimeout    time.Duration
	env             map[string]string

	mu      sync.Mutex
	client  *mcp.Client
	session *mcp.ClientSession
}

func newPlaywrightMCPClient(cfg playwrightMCPConfig) (*playwrightMCPClient, error) {
	command := strings.TrimSpace(cfg.Command)
	if command == "" {
		return nil, errors.New("uber-browser: PLAYWRIGHT_MCP_COMMAND is required")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	bookingTimeout := cfg.BookingTimeout
	if bookingTimeout <= 0 {
		bookingTimeout = 5 * time.Minute
	}
	loginTimeout := cfg.LoginTimeout
	if loginTimeout <= 0 {
		loginTimeout = 4 * time.Minute
	}
	return &playwrightMCPClient{
		command:         command,
		args:            cfg.Args,
		timeout:         timeout,
		bookingTimeout:  bookingTimeout,
		loginTimeout:    loginTimeout,
		env:             cfg.Env,
		client: mcp.NewClient(
			&mcp.Implementation{Name: "agentic-uber-playwright-client", Version: "1.0.0"},
			nil,
		),
	}, nil
}

func (c *playwrightMCPClient) ensureSession(ctx context.Context) (*mcp.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		return c.session, nil
	}
	cmd := exec.Command(c.command, c.args...)
	cmd.Env = os.Environ()
	for key, value := range c.env {
		if strings.TrimSpace(value) == "" {
			continue
		}
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	session, err := c.client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		return nil, fmt.Errorf("uber-browser: connect playwright mcp: %w", err)
	}
	c.session = session
	return c.session, nil
}

func (c *playwrightMCPClient) callToolMap(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	return c.callToolMapWithTimeout(ctx, name, args, c.timeout)
}

func (c *playwrightMCPClient) callToolMapWithTimeout(ctx context.Context, name string, args map[string]any, timeout time.Duration) (map[string]any, error) {
	session, err := c.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = c.timeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "context canceled") && name == "login" {
			if payload, statusErr := c.callToolMap(ctx, "status", map[string]any{}); statusErr == nil && isAuthenticated(payload) {
				return map[string]any{"authenticated": true}, nil
			}
		}
		return nil, fmt.Errorf("uber-browser: playwright mcp tool %q failed: %w", name, err)
	}
	if res.IsError {
		msg := strings.TrimSpace(mcpTextContent(res))
		if msg == "" {
			msg = fmt.Sprintf("tool %s returned error", name)
		}
		return nil, errors.New(msg)
	}
	return decodeToolResultMap(res)
}
