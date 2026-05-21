package adapters

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aryaniyaps/agentic-uber/internal/auth"
)

var ErrManualTakeoverRequired = errors.New("uber-browser: manual takeover required")

type browserRuntimeOption struct {
	ID            string  `json:"id"`
	ProductName   string  `json:"product_name"`
	Currency      string  `json:"currency"`
	EstimateCents int     `json:"estimate_cents"`
	FareText      string  `json:"fare_text,omitempty"`
	ETASeconds    int     `json:"eta_seconds"`
	Surge         float64 `json:"surge_multiplier"`
}

type browserRuntimeBooking struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	OptionID     string `json:"option_id"`
	Currency     string `json:"currency,omitempty"`
	PriceCents   int    `json:"price_cents,omitempty"`
	CancelReason string `json:"cancel_reason,omitempty"`
}

type browserRuntimeResult struct {
	RequiresManual bool                          `json:"requires_manual"`
	ManualMessage  string                        `json:"manual_message,omitempty"`
	Options        []browserRuntimeOption        `json:"options,omitempty"`
	Booking        *browserRuntimeBooking        `json:"booking,omitempty"`
	Artifacts      *auth.BrowserSessionArtifacts `json:"artifacts,omitempty"`
	ExpiresAt      time.Time                     `json:"expires_at,omitempty"`
}

type uberBrowserRuntimeConfig struct {
	Provider        string
	LoginURL        string
	Timeout         time.Duration
	BookingTimeout  time.Duration
	LoginTimeout    time.Duration
	MaxRetries      int
	Endpoint    string
	APIKey      string
	Model       string
	Command     string
	CommandArgs []string
	Executable  string
}

type uberBrowserRuntime struct {
	loginURL   string
	maxRetries int
	model      string
	client     *browserUseMCPClient
}

func newUberBrowserRuntime(cfg uberBrowserRuntimeConfig) (browserRuntimeClient, error) {
	provider := strings.TrimSpace(strings.ToLower(cfg.Provider))
	if provider == "" {
		provider = "playwright-mcp"
	}
	if provider == "playwright-mcp" || provider == "playwright" {
		return newUberPlaywrightRuntime(cfg)
	}
	if provider != "browser-use-cloud" && provider != "browser-use" {
		return nil, fmt.Errorf("uber-browser: unsupported runtime %q (want playwright-mcp or browser-use-cloud)", provider)
	}
	if strings.TrimSpace(os.Getenv("AGENTIC_UBER_ALLOW_BROWSER_USE")) != "true" {
		return nil, errors.New("uber-browser: browser-use-cloud is disabled for real fare/booking flows; set UBER_BROWSER_RUNTIME=playwright-mcp (or AGENTIC_UBER_ALLOW_BROWSER_USE=true to override)")
	}
	loginURL := strings.TrimSpace(cfg.LoginURL)
	if loginURL == "" {
		loginURL = "https://m.uber.com/go/home"
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	maxRetries := cfg.MaxRetries
	if maxRetries <= 0 {
		maxRetries = 2
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = "https://api.browser-use.com/v3/mcp"
	}
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		return nil, errors.New("uber-browser: BROWSER_USE_API_KEY is required for browser-use-cloud runtime")
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = "gpt-5.4-mini"
	}

	client, err := newBrowserUseMCPClient(browserUseMCPConfig{
		Endpoint: endpoint,
		APIKey:   apiKey,
		Timeout:  timeout,
	})
	if err != nil {
		return nil, err
	}

	return &uberBrowserRuntime{
		loginURL:   loginURL,
		maxRetries: maxRetries,
		model:      model,
		client:     client,
	}, nil
}

func OpenBrowserUseCloudLoginURL(ctx context.Context, endpoint, apiKey, loginURL string) (string, auth.BrowserSessionArtifacts, error) {
	client, err := newBrowserUseMCPClient(browserUseMCPConfig{
		Endpoint: endpoint,
		APIKey:   apiKey,
		Timeout:  45 * time.Second,
	})
	if err != nil {
		return "", auth.BrowserSessionArtifacts{}, err
	}
	payload, err := client.callToolMap(ctx, "run_session", map[string]any{
		"task":       fmt.Sprintf("Open %s and remain on that page for manual sign-in.", loginURL),
		"keep_alive": true,
	})
	if err != nil {
		return "", auth.BrowserSessionArtifacts{}, err
	}
	metadata := map[string]any{
		"auth_stage": "pending_manual_login",
	}
	for _, key := range []string{"session_id", "profile_id", "live_url"} {
		if v, ok := nestedString(payload, key); ok {
			metadata["browser_use_"+key] = v
		}
	}
	artifacts := auth.BrowserSessionArtifacts{
		LocalStorage: map[string]string{},
		SessionStore: map[string]string{},
		Metadata:     metadata,
	}
	return stringFromMeta(metadata, "browser_use_live_url"), artifacts, nil
}

func (r *uberBrowserRuntime) Bootstrap(ctx context.Context, existing *auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(existing)
	stage := stringFromMeta(metadata, "auth_stage")

	if stage != "pending_manual_login" {
		bootstrap, err := r.client.callToolMap(ctx, "run_session", map[string]any{
			"task": fmt.Sprintf(
				"Open %s. Keep the browser alive for user sign-in. Do not submit any bookings.",
				r.loginURL,
			),
			"keep_alive": true,
			"model":      r.model,
		})
		if err != nil {
			return browserRuntimeResult{}, err
		}
		mergeRuntimeMetadata(metadata, bootstrap)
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

	sessionID := stringFromMeta(metadata, "browser_use_session_id")
	if strings.TrimSpace(sessionID) == "" {
		return browserRuntimeResult{}, fmt.Errorf("%w: missing browser_use_session_id; rerun browser-auth", ErrManualTakeoverRequired)
	}

	verifySchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"authenticated": map[string]any{"type": "boolean"},
			"note":          map[string]any{"type": "string"},
		},
		"required": []string{"authenticated"},
	}
	taskPrompt := "Verify whether Uber is signed in for booking use. Return authenticated=true only when the account session is usable."
	if _, err := r.client.callToolMap(ctx, "send_task", map[string]any{
		"session_id":    sessionID,
		"task":          taskPrompt,
		"output_schema": verifySchema,
	}); err != nil {
		return browserRuntimeResult{}, fmt.Errorf("%w: session unavailable; rerun browser-auth", ErrManualTakeoverRequired)
	}
	final, err := r.client.awaitTaskCompletion(ctx, sessionID)
	if err != nil {
		return browserRuntimeResult{}, err
	}
	mergeRuntimeMetadata(metadata, final)
	out := extractOutputMap(final)
	if ok, _ := extractBool(out, "authenticated"); !ok {
		return browserRuntimeResult{}, fmt.Errorf("%w: complete sign-in via browser-auth live URL and retry", ErrManualTakeoverRequired)
	}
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

func (r *uberBrowserRuntime) ValidatePickup(context.Context, string) error {
	return fmt.Errorf("uber-browser: pickup validation on m.uber.com requires UBER_BROWSER_RUNTIME=playwright-mcp")
}

func (r *uberBrowserRuntime) ValidateDestination(context.Context, string) error {
	return fmt.Errorf("uber-browser: destination validation on m.uber.com requires UBER_BROWSER_RUNTIME=playwright-mcp")
}

func (r *uberBrowserRuntime) ListOptions(ctx context.Context, pickupQuery, dropoffQuery string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	if stringFromMeta(metadata, "auth_stage") != "ready" {
		return browserRuntimeResult{}, fmt.Errorf("%w: run browser-auth and finish sign-in first", ErrManualTakeoverRequired)
	}
	outputSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"options": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"option_id":        map[string]any{"type": "string"},
						"product_name":     map[string]any{"type": "string"},
						"currency":         map[string]any{"type": "string"},
						"estimate_cents":   map[string]any{"type": "integer"},
						"fare_text":        map[string]any{"type": "string"},
						"eta_seconds":      map[string]any{"type": "integer"},
						"surge_multiplier": map[string]any{"type": "number"},
					},
					"required": []string{"product_name"},
				},
			},
		},
		"required": []string{"options"},
	}
	prompt := fmt.Sprintf(
		"Use authenticated Uber web flow to fetch ride options from pickup %q to dropoff %q. Return only JSON matching schema.",
		pickupQuery,
		dropoffQuery,
	)

	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		sessionPayload, err := r.client.executeTask(ctx, metadata, prompt, outputSchema, r.model, true)
		if err == nil {
			mergeRuntimeMetadata(metadata, sessionPayload)
			out := extractOutputMap(sessionPayload)
			runtimeOptions, err := normalizeRuntimeOptions(out)
			if err != nil {
				lastErr = err
				continue
			}
			return browserRuntimeResult{
				Options: runtimeOptions,
				Artifacts: &auth.BrowserSessionArtifacts{
					LocalStorage: map[string]string{},
					SessionStore: map[string]string{},
					Metadata:     metadata,
				},
				ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
			}, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("uber-browser: unknown runtime failure")
	}
	return browserRuntimeResult{}, lastErr
}

func (r *uberBrowserRuntime) CreateBooking(ctx context.Context, optionID string, session auth.BrowserSessionArtifacts, _ bool) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	if stringFromMeta(metadata, "auth_stage") != "ready" {
		return browserRuntimeResult{}, fmt.Errorf("%w: run browser-auth and finish sign-in first", ErrManualTakeoverRequired)
	}
	prompt := fmt.Sprintf(
		"Book the Uber ride option with option_id %q. Return JSON with booking_id, status, option_id, currency, price_cents, deeplink_url.",
		optionID,
	)
	outputSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"booking_id":   map[string]any{"type": "string"},
			"status":       map[string]any{"type": "string"},
			"option_id":    map[string]any{"type": "string"},
			"currency":     map[string]any{"type": "string"},
			"price_cents":  map[string]any{"type": "integer"},
			"deeplink_url": map[string]any{"type": "string"},
		},
	}
	resultPayload, err := r.client.executeTask(ctx, metadata, prompt, outputSchema, r.model, true)
	if err != nil {
		return browserRuntimeResult{}, err
	}
	mergeRuntimeMetadata(metadata, resultPayload)
	out := extractOutputMap(resultPayload)
	providerBookingID := stringCoalesce(
		stringFromAny(out["booking_id"]),
		stringFromAny(out["request_id"]),
		stringFromAny(out["trip_id"]),
		uuid.NewString(),
	)
	bookingID := buildBrowserUseBookingID(browserUseBookingRef{
		ProviderBookingID: providerBookingID,
		SessionID:         stringFromMeta(metadata, "browser_use_session_id"),
		OptionID:          optionID,
		DeepLink:          stringCoalesce(stringFromAny(out["deeplink_url"]), stringFromMeta(metadata, "browser_use_live_url")),
	})
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:         bookingID,
			Status:     defaultIfEmpty(stringFromAny(out["status"]), "booked"),
			OptionID:   defaultIfEmpty(stringFromAny(out["option_id"]), optionID),
			Currency:   defaultIfEmpty(stringFromAny(out["currency"]), "INR"),
			PriceCents: intFromAny(out["price_cents"]),
		},
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}, nil
}

func (r *uberBrowserRuntime) GetBooking(ctx context.Context, bookingID string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	ref := decodeBrowserUseBookingID(bookingID)
	prompt := fmt.Sprintf(
		"Get ride status for booking_id %q. Return JSON with status, currency, price_cents.",
		ref.ProviderBookingID,
	)
	outputSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"status":      map[string]any{"type": "string"},
			"currency":    map[string]any{"type": "string"},
			"price_cents": map[string]any{"type": "integer"},
			"option_id":   map[string]any{"type": "string"},
		},
	}
	resultPayload, err := r.client.executeTask(ctx, metadata, prompt, outputSchema, r.model, true)
	if err != nil {
		return browserRuntimeResult{}, err
	}
	mergeRuntimeMetadata(metadata, resultPayload)
	out := extractOutputMap(resultPayload)
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:         strings.TrimSpace(bookingID),
			Status:     defaultIfEmpty(stringFromAny(out["status"]), "unknown"),
			OptionID:   defaultIfEmpty(stringFromAny(out["option_id"]), ref.OptionID),
			Currency:   defaultIfEmpty(stringFromAny(out["currency"]), "INR"),
			PriceCents: intFromAny(out["price_cents"]),
		},
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}, nil
}

func (r *uberBrowserRuntime) CancelBooking(ctx context.Context, bookingID, reason string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	metadata := metadataFromArtifacts(&session)
	ref := decodeBrowserUseBookingID(bookingID)
	prompt := fmt.Sprintf(
		"Cancel booking_id %q in Uber with reason %q. Return JSON with status and cancel_reason.",
		ref.ProviderBookingID,
		reason,
	)
	outputSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"status":        map[string]any{"type": "string"},
			"cancel_reason": map[string]any{"type": "string"},
		},
	}
	resultPayload, err := r.client.executeTask(ctx, metadata, prompt, outputSchema, r.model, true)
	if err != nil {
		return browserRuntimeResult{}, err
	}
	mergeRuntimeMetadata(metadata, resultPayload)
	out := extractOutputMap(resultPayload)
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:           strings.TrimSpace(bookingID),
			Status:       defaultIfEmpty(stringFromAny(out["status"]), "cancel_requested"),
			OptionID:     ref.OptionID,
			CancelReason: defaultIfEmpty(stringFromAny(out["cancel_reason"]), reason),
		},
		Artifacts: &auth.BrowserSessionArtifacts{
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
			Metadata:     metadata,
		},
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}, nil
}

type browserUseMCPConfig struct {
	Endpoint string
	APIKey   string
	Timeout  time.Duration
}

type browserUseMCPClient struct {
	timeout  time.Duration
	endpoint string
	apiKey   string

	mu      sync.Mutex
	client  *mcp.Client
	session *mcp.ClientSession
}

func newBrowserUseMCPClient(cfg browserUseMCPConfig) (*browserUseMCPClient, error) {
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = "https://api.browser-use.com/v3/mcp"
	}
	apiKey := strings.TrimSpace(cfg.APIKey)
	if apiKey == "" {
		return nil, errors.New("uber-browser: BROWSER_USE_API_KEY is required")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	return &browserUseMCPClient{
		timeout:  timeout,
		endpoint: endpoint,
		apiKey:   apiKey,
		client: mcp.NewClient(
			&mcp.Implementation{Name: "agentic-uber-browser-use-client", Version: "1.0.0"},
			nil,
		),
	}, nil
}

func (c *browserUseMCPClient) ensureSession(ctx context.Context) (*mcp.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		return c.session, nil
	}

	httpClient := &http.Client{
		Transport: &browserUseAPIKeyRoundTripper{
			apiKey: c.apiKey,
			base:   http.DefaultTransport,
		},
	}
	session, err := c.client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   c.endpoint,
		HTTPClient: httpClient,
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("uber-browser: connect browser-use mcp: %w", err)
	}
	c.session = session
	return c.session, nil
}

func (c *browserUseMCPClient) callTool(ctx context.Context, name string, args map[string]any) (*mcp.CallToolResult, error) {
	session, err := c.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	res, err := session.CallTool(callCtx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, fmt.Errorf("uber-browser: browser-use mcp tool %q failed: %w", name, err)
	}
	if res.IsError {
		msg := strings.TrimSpace(mcpTextContent(res))
		if msg == "" {
			msg = fmt.Sprintf("tool %s returned error", name)
		}
		return nil, errors.New(msg)
	}
	return res, nil
}

func (c *browserUseMCPClient) callToolMap(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	res, err := c.callTool(ctx, name, args)
	if err != nil {
		return nil, err
	}
	decoded, err := decodeToolResultMap(res)
	if err != nil {
		return nil, err
	}
	return decoded, nil
}

func (c *browserUseMCPClient) executeTask(ctx context.Context, metadata map[string]any, prompt string, outputSchema map[string]any, model string, keepAlive bool) (map[string]any, error) {
	sessionID := stringFromMeta(metadata, "browser_use_session_id")
	profileID := stringFromMeta(metadata, "browser_use_profile_id")
	if strings.TrimSpace(sessionID) != "" {
		if _, err := c.callToolMap(ctx, "send_task", map[string]any{
			"session_id":    sessionID,
			"task":          prompt,
			"output_schema": outputSchema,
		}); err == nil {
			return c.awaitTaskCompletion(ctx, sessionID)
		}
	}

	runArgs := map[string]any{
		"task":          prompt,
		"keep_alive":    keepAlive,
		"output_schema": outputSchema,
	}
	if strings.TrimSpace(profileID) != "" {
		runArgs["profile_id"] = profileID
	}
	if strings.TrimSpace(model) != "" {
		runArgs["model"] = model
	}
	runRes, err := c.callToolMap(ctx, "run_session", runArgs)
	if err != nil {
		return nil, err
	}
	mergeRuntimeMetadata(metadata, runRes)
	newSessionID := stringFromMeta(metadata, "browser_use_session_id")
	if strings.TrimSpace(newSessionID) == "" {
		return runRes, nil
	}
	return c.awaitTaskCompletion(ctx, newSessionID)
}

func (c *browserUseMCPClient) awaitTaskCompletion(ctx context.Context, sessionID string) (map[string]any, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, errors.New("uber-browser: browser-use session id is missing")
	}
	deadline := time.Now().Add(c.timeout)
	var last map[string]any
	for {
		if time.Now().After(deadline) {
			if last != nil {
				return last, fmt.Errorf("uber-browser: browser-use session %s did not complete before timeout", sessionID)
			}
			return nil, fmt.Errorf("uber-browser: browser-use session %s did not complete before timeout", sessionID)
		}
		payload, err := c.callToolMap(ctx, "get_session", map[string]any{"session_id": sessionID})
		if err != nil {
			return nil, err
		}
		last = payload
		status := strings.ToLower(strings.TrimSpace(stringCoalesce(
			stringFromAny(payload["status"]),
			stringFromAny(extractOutputMap(payload)["status"]),
		)))
		if status == "" || status == "running" || status == "processing" || status == "in_progress" {
			time.Sleep(1200 * time.Millisecond)
			continue
		}
		if status == "failed" || status == "error" || status == "cancelled" {
			return payload, fmt.Errorf("uber-browser: browser-use session %s finished with status %s", sessionID, status)
		}
		return payload, nil
	}
}

func decodeToolResultJSON(res *mcp.CallToolResult, out any) error {
	if res.StructuredContent != nil {
		raw, err := json.Marshal(res.StructuredContent)
		if err == nil && json.Unmarshal(raw, out) == nil {
			return nil
		}
	}
	text := strings.TrimSpace(mcpTextContent(res))
	if text == "" {
		return errors.New("uber-browser: empty tool response")
	}
	if err := json.Unmarshal([]byte(text), out); err != nil {
		candidates := extractJSONCandidates(text)
		for _, candidate := range candidates {
			if err2 := json.Unmarshal([]byte(candidate), out); err2 == nil {
				return nil
			}
		}
		return fmt.Errorf("uber-browser: decode tool response json: %w", err)
	}
	return nil
}

func decodeToolResultMap(res *mcp.CallToolResult) (map[string]any, error) {
	if res.StructuredContent != nil {
		switch typed := res.StructuredContent.(type) {
		case map[string]any:
			return typed, nil
		default:
			raw, err := json.Marshal(typed)
			if err == nil {
				var out map[string]any
				if err := json.Unmarshal(raw, &out); err == nil {
					return out, nil
				}
			}
		}
	}
	text := strings.TrimSpace(mcpTextContent(res))
	if text == "" {
		return map[string]any{}, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err == nil {
		return out, nil
	}
	for _, candidate := range extractJSONCandidates(text) {
		if err := json.Unmarshal([]byte(candidate), &out); err == nil {
			return out, nil
		}
	}
	return map[string]any{"text": text}, nil
}

func mcpTextContent(res *mcp.CallToolResult) string {
	var lines []string
	for _, content := range res.Content {
		switch typed := content.(type) {
		case *mcp.TextContent:
			if strings.TrimSpace(typed.Text) != "" {
				lines = append(lines, typed.Text)
			}
		default:
			raw, err := json.Marshal(typed)
			if err != nil {
				continue
			}
			var wire struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(raw, &wire) == nil && strings.TrimSpace(wire.Text) != "" {
				lines = append(lines, wire.Text)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func extractJSONCandidates(text string) []string {
	candidates := make([]string, 0, 4)
	trimmed := strings.TrimSpace(text)
	if trimmed != "" {
		candidates = append(candidates, trimmed)
	}
	fenced := jsonFenceRe.FindAllStringSubmatch(text, -1)
	for _, match := range fenced {
		if len(match) < 2 {
			continue
		}
		block := strings.TrimSpace(match[1])
		if block == "" {
			continue
		}
		candidates = append(candidates, block)
	}
	for _, object := range extractJSONObjectSpans(text) {
		candidates = append(candidates, object)
	}
	return dedupeStrings(candidates)
}

var jsonFenceRe = regexp.MustCompile("(?s)```(?:json)?\\s*(\\{.*?\\}|\\[.*?\\])\\s*```")

func extractJSONObjectSpans(text string) []string {
	type frame struct {
		start int
		depth int
	}
	var out []string
	var stack []frame
	for i, ch := range text {
		switch ch {
		case '{':
			if len(stack) == 0 {
				stack = append(stack, frame{start: i, depth: 1})
				continue
			}
			top := &stack[len(stack)-1]
			top.depth++
		case '}':
			if len(stack) == 0 {
				continue
			}
			top := &stack[len(stack)-1]
			top.depth--
			if top.depth == 0 {
				out = append(out, text[top.start:i+1])
				stack = stack[:len(stack)-1]
			}
		}
	}
	return out
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func metadataFromArtifacts(artifacts *auth.BrowserSessionArtifacts) map[string]any {
	if artifacts == nil || artifacts.Metadata == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(artifacts.Metadata))
	for k, v := range artifacts.Metadata {
		out[k] = v
	}
	return out
}

func mergeRuntimeMetadata(meta map[string]any, payload map[string]any) {
	if meta == nil || payload == nil {
		return
	}
	if sid, ok := nestedString(payload, "session_id"); ok {
		meta["browser_use_session_id"] = sid
	}
	if pid, ok := nestedString(payload, "profile_id"); ok {
		meta["browser_use_profile_id"] = pid
	}
	if liveURL, ok := nestedString(payload, "live_url"); ok {
		meta["browser_use_live_url"] = liveURL
	}
}

func normalizeRuntimeOptions(payload map[string]any) ([]browserRuntimeOption, error) {
	rawOptions, ok := payload["options"]
	if !ok {
		rawOptions = payload["ride_options"]
	}
	list, ok := rawOptions.([]any)
	if !ok || len(list) == 0 {
		return nil, fmt.Errorf("%w: MCP returned no ride options", ErrMockRideData)
	}
	out := make([]browserRuntimeOption, 0, len(list))
	for _, item := range list {
		itemMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		opt := browserRuntimeOption{
			ID:            stringCoalesce(stringFromAny(itemMap["option_id"]), stringFromAny(itemMap["id"])),
			ProductName:   stringCoalesce(stringFromAny(itemMap["product_name"]), stringFromAny(itemMap["product"])),
			Currency:      defaultIfEmpty(stringFromAny(itemMap["currency"]), "INR"),
			EstimateCents: intCoalesce(intFromAny(itemMap["estimate_cents"]), intFromAny(itemMap["price_cents"])),
			FareText:      stringFromAny(itemMap["fare_text"]),
			ETASeconds:    intFromAny(itemMap["eta_seconds"]),
			Surge:         floatFromAny(itemMap["surge_multiplier"]),
		}
		if opt.EstimateCents <= 0 && strings.TrimSpace(opt.FareText) != "" {
			if cents, ok := parseFareCents(opt.FareText); ok {
				opt.EstimateCents = cents
			}
		}
		if strings.TrimSpace(opt.ProductName) == "" {
			continue
		}
		if isPreviewRideOption(opt.ID, opt.ProductName) || IsMockOptionID(opt.ID) || isDelegatedProduct(opt.ProductName) {
			continue
		}
		if strings.TrimSpace(opt.ID) == "" {
			continue
		}
		out = append(out, opt)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no priced options after filtering placeholders", ErrMockRideData)
	}
	return out, nil
}

func nestedString(payload map[string]any, key string) (string, bool) {
	value, ok := nestedValue(payload, key)
	if !ok {
		return "", false
	}
	out := strings.TrimSpace(stringFromAny(value))
	if out == "" {
		return "", false
	}
	return out, true
}

func nestedValue(payload map[string]any, key string) (any, bool) {
	if payload == nil {
		return nil, false
	}
	if v, ok := payload[key]; ok {
		return v, true
	}
	parts := strings.Split(key, ".")
	if len(parts) < 2 {
		return nil, false
	}
	current := any(payload)
	for _, part := range parts {
		asMap, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := asMap[part]
		if !ok {
			return nil, false
		}
		current = next
	}
	return current, true
}

func extractOutputMap(payload map[string]any) map[string]any {
	if payload == nil {
		return map[string]any{}
	}
	for _, key := range []string{"output", "result", "data"} {
		if raw, ok := payload[key]; ok {
			switch typed := raw.(type) {
			case map[string]any:
				return typed
			case string:
				var out map[string]any
				if json.Unmarshal([]byte(typed), &out) == nil {
					return out
				}
			}
		}
	}
	return payload
}

func extractBool(payload map[string]any, key string) (bool, bool) {
	raw, ok := payload[key]
	if !ok {
		return false, false
	}
	switch typed := raw.(type) {
	case bool:
		return typed, true
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "1", "yes":
			return true, true
		case "false", "0", "no":
			return false, true
		}
	}
	return false, false
}

func stringFromAny(v any) string {
	switch typed := v.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return fmt.Sprintf("%.0f", typed)
	case int:
		return fmt.Sprintf("%d", typed)
	default:
		return ""
	}
}

func intFromAny(v any) int {
	switch typed := v.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		i, _ := typed.Int64()
		return int(i)
	case string:
		var num float64
		if err := json.Unmarshal([]byte(typed), &num); err == nil {
			return int(num)
		}
	}
	return 0
}

func floatFromAny(v any) float64 {
	switch typed := v.(type) {
	case float64:
		return typed
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case json.Number:
		f, _ := typed.Float64()
		return f
	case string:
		var f float64
		if err := json.Unmarshal([]byte(typed), &f); err == nil {
			return f
		}
	}
	return 0
}

func stringCoalesce(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func intCoalesce(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func stringFromMeta(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	return strings.TrimSpace(stringFromAny(meta[key]))
}

type browserUseBookingRef struct {
	ProviderBookingID string `json:"provider_booking_id"`
	SessionID         string `json:"session_id,omitempty"`
	OptionID          string `json:"option_id,omitempty"`
	DeepLink          string `json:"deep_link,omitempty"`
}

func buildBrowserUseBookingID(ref browserUseBookingRef) string {
	raw, _ := json.Marshal(ref)
	return "bu_booking:" + base64.RawURLEncoding.EncodeToString(raw)
}

func decodeBrowserUseBookingID(bookingID string) browserUseBookingRef {
	const prefix = "bu_booking:"
	if !strings.HasPrefix(bookingID, prefix) {
		return browserUseBookingRef{ProviderBookingID: strings.TrimSpace(bookingID)}
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(bookingID, prefix))
	if err != nil {
		return browserUseBookingRef{ProviderBookingID: strings.TrimSpace(bookingID)}
	}
	var payload browserUseBookingRef
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return browserUseBookingRef{ProviderBookingID: strings.TrimSpace(bookingID)}
	}
	if strings.TrimSpace(payload.ProviderBookingID) == "" {
		payload.ProviderBookingID = strings.TrimSpace(bookingID)
	}
	return payload
}

type browserUseAPIKeyRoundTripper struct {
	apiKey string
	base   http.RoundTripper
}

func (rt *browserUseAPIKeyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	clone := req.Clone(req.Context())
	clone.Header.Set("x-browser-use-api-key", rt.apiKey)
	return base.RoundTrip(clone)
}
