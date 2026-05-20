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
	loginURL   string
	maxRetries int
	client     *playwrightMCPClient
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
	client, err := newPlaywrightMCPClient(playwrightMCPConfig{
		Command: command,
		Args:    args,
		Timeout: cfg.Timeout,
		Env: map[string]string{
			"PLAYWRIGHT_MCP_EXECUTABLE_PATH": strings.TrimSpace(cfg.Executable),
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
	return &uberPlaywrightRuntime{
		loginURL:   loginURL,
		maxRetries: maxRetries,
		client:     client,
	}, nil
}

func (r *uberPlaywrightRuntime) Bootstrap(ctx context.Context, existing *auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(existing)
	statusPayload, err := r.client.callToolMap(ctx, "status", map[string]any{})
	if err == nil && isAuthenticated(statusPayload) {
		metadata["auth_stage"] = "ready"
		return browserRuntimeResult{
			Artifacts: &auth.BrowserSessionArtifacts{
				LocalStorage: map[string]string{},
				SessionStore: map[string]string{},
				Metadata:     metadata,
			},
			ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		}, nil
	}
	loginPayload, loginErr := r.client.callToolMap(ctx, "login", map[string]any{})
	if loginErr != nil {
		return browserRuntimeResult{}, fmt.Errorf("uber-browser: playwright login bootstrap failed: %w", loginErr)
	}
	if liveURL := strings.TrimSpace(stringFromAny(loginPayload["live_url"])); liveURL != "" {
		metadata["playwright_live_url"] = liveURL
	}
	metadata["playwright_login_url"] = r.loginURL
	metadata["auth_stage"] = "pending_manual_login"
	return browserRuntimeResult{
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}, nil
}

func (r *uberPlaywrightRuntime) ListOptions(ctx context.Context, pickupQuery, dropoffQuery string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	if _, err := r.client.callToolMap(ctx, "set_pickup", map[string]any{"address": pickupQuery}); err != nil {
		return browserRuntimeResult{}, err
	}
	if _, err := r.client.callToolMap(ctx, "set_destination", map[string]any{"address": dropoffQuery}); err != nil {
		return browserRuntimeResult{}, err
	}
	var out map[string]any
	var err error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		out, err = r.client.callToolMap(ctx, "get_ride_options", map[string]any{
			"pickup":      pickupQuery,
			"destination": dropoffQuery,
		})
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
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}, nil
}

func (r *uberPlaywrightRuntime) CreateBooking(ctx context.Context, optionID string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	out, err := r.client.callToolMap(ctx, "request_ride", map[string]any{
		"ride_type": optionID,
		"confirm":   true,
	})
	if err != nil {
		return browserRuntimeResult{}, err
	}
	result := extractOutputMap(out)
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
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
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
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}, nil
}

func (r *uberPlaywrightRuntime) CancelBooking(ctx context.Context, bookingID string, reason string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	out, err := r.client.callToolMap(ctx, "cancel_ride", map[string]any{
		"confirm": true,
		"reason":  reason,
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
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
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
	Command string
	Args    []string
	Timeout time.Duration
	Env     map[string]string
}

type playwrightMCPClient struct {
	command string
	args    []string
	timeout time.Duration
	env     map[string]string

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
		timeout = 45 * time.Second
	}
	return &playwrightMCPClient{
		command: command,
		args:    cfg.Args,
		timeout: timeout,
		env:     cfg.Env,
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
	session, err := c.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	res, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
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
