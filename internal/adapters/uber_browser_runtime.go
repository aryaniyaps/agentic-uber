package adapters

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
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
	Provider   string
	LoginURL   string
	Headless   bool
	Timeout    time.Duration
	MaxRetries int
	Browser    string
	Executable string
}

type uberBrowserRuntime struct {
	loginURL   string
	maxRetries int
	client     *playwrightMCPClient
}

func newUberBrowserRuntime(cfg uberBrowserRuntimeConfig) (*uberBrowserRuntime, error) {
	provider := strings.TrimSpace(strings.ToLower(cfg.Provider))
	if provider == "" {
		provider = "playwright-mcp"
	}
	if provider != "playwright-mcp" {
		return nil, fmt.Errorf("uber-browser: unsupported runtime %q (only playwright-mcp)", provider)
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
	return &uberBrowserRuntime{
		loginURL:   loginURL,
		maxRetries: maxRetries,
		client:     newPlaywrightMCPClient(timeout, cfg.Headless, cfg.Browser, cfg.Executable),
	}, nil
}

func OpenPlaywrightMCPLogin(ctx context.Context, loginURL string, headless bool) error {
	client := newPlaywrightMCPClient(
		45*time.Second,
		headless,
		strings.TrimSpace(os.Getenv("UBER_BROWSER_MCP_BROWSER")),
		strings.TrimSpace(os.Getenv("UBER_BROWSER_MCP_EXECUTABLE_PATH")),
	)
	return client.openLoginPage(ctx, loginURL)
}

func (r *uberBrowserRuntime) Bootstrap(ctx context.Context) (browserRuntimeResult, error) {
	if err := r.client.openLoginPage(ctx, r.loginURL); err != nil {
		return browserRuntimeResult{}, err
	}
	artifacts, err := r.client.captureArtifacts(ctx)
	if err != nil {
		return browserRuntimeResult{}, err
	}
	return browserRuntimeResult{Artifacts: artifacts}, nil
}

func (r *uberBrowserRuntime) ListOptions(ctx context.Context, pickupQuery, dropoffQuery string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	var lastErr error
	for attempt := 0; attempt <= r.maxRetries; attempt++ {
		res, err := r.client.discoverOptions(ctx, r.loginURL, pickupQuery, dropoffQuery, session)
		if err == nil {
			return res, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("uber-browser: unknown runtime failure")
	}
	return browserRuntimeResult{}, lastErr
}

func (r *uberBrowserRuntime) CreateBooking(ctx context.Context, optionID string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	pickupQuery, dropoffQuery := decodePlaywrightOption(optionID)
	link := "https://m.uber.com/ul/?action=setPickup&pickup=my_location"
	if strings.TrimSpace(dropoffQuery) != "" {
		link += "&dropoff[formatted_address]=" + url.QueryEscape(dropoffQuery)
	}
	if strings.TrimSpace(pickupQuery) != "" {
		link += "&pickup[formatted_address]=" + url.QueryEscape(pickupQuery)
	}
	if err := r.client.openDelegatedBookingPage(ctx, link, session); err != nil {
		return browserRuntimeResult{}, err
	}
	bookingID := buildPlaywrightBookingID(optionID, link)
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:         bookingID,
			Status:     "delegated",
			OptionID:   optionID,
			Currency:   "INR",
			PriceCents: 0,
		},
		ManualMessage: fmt.Sprintf("Booking delegated to Uber web tab for dropoff %q", dropoffQuery),
	}, nil
}

func (r *uberBrowserRuntime) GetBooking(ctx context.Context, bookingID string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	bookingURL := decodePlaywrightBookingURL(bookingID)
	if strings.TrimSpace(bookingURL) != "" {
		_ = r.client.openDelegatedBookingPage(ctx, bookingURL, session)
	}
	scraped, err := r.client.readBookingStatus(ctx, bookingID, session)
	if err == nil && scraped.Booking != nil {
		return scraped, nil
	}
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:       strings.TrimSpace(bookingID),
			Status:   "delegated",
			OptionID: "",
		},
	}, nil
}

func (r *uberBrowserRuntime) CancelBooking(ctx context.Context, bookingID, reason string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	bookingURL := decodePlaywrightBookingURL(bookingID)
	if strings.TrimSpace(bookingURL) != "" {
		_ = r.client.openDelegatedBookingPage(ctx, bookingURL, session)
	}
	cancelRes, err := r.client.cancelBooking(ctx, bookingID, reason, session)
	if err == nil && cancelRes.Booking != nil {
		return cancelRes, nil
	}
	return browserRuntimeResult{
		Booking: &browserRuntimeBooking{
			ID:           strings.TrimSpace(bookingID),
			Status:       "delegated",
			CancelReason: reason,
		},
		ManualMessage: "Cancel delegated: manually cancel in Uber web if needed",
	}, nil
}

type playwrightMCPClient struct {
	timeout  time.Duration
	headless bool
	browser  string
	binary   string

	mu      sync.Mutex
	client  *mcp.Client
	session *mcp.ClientSession
}

func newPlaywrightMCPClient(timeout time.Duration, headless bool, browser, binary string) *playwrightMCPClient {
	return &playwrightMCPClient{
		timeout:  timeout,
		headless: headless,
		browser:  strings.TrimSpace(browser),
		binary:   strings.TrimSpace(binary),
		client: mcp.NewClient(
			&mcp.Implementation{Name: "agentic-uber-playwright-client", Version: "1.0.0"},
			nil,
		),
	}
}

func (c *playwrightMCPClient) ensureSession(ctx context.Context) (*mcp.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		return c.session, nil
	}
	args := []string{"@playwright/mcp@latest", "--isolated"}
	if c.headless {
		args = append(args, "--headless")
	}
	if c.browser != "" {
		args = append(args, "--browser", c.browser)
	}
	if c.binary != "" {
		args = append(args, "--executable-path", c.binary)
	}
	if c.binary == "" && c.browser == "" {
		if fallback, err := exec.LookPath("chromium"); err == nil {
			args = append(args, "--executable-path", fallback)
		}
	}
	session, err := c.client.Connect(ctx, &mcp.CommandTransport{
		Command: exec.Command("npx", args...),
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("uber-browser: connect playwright mcp: %w", err)
	}
	c.session = session
	return c.session, nil
}

func (c *playwrightMCPClient) callTool(ctx context.Context, name string, args map[string]any) (*mcp.CallToolResult, error) {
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
	return res, nil
}

func (c *playwrightMCPClient) openLoginPage(ctx context.Context, loginURL string) error {
	if strings.TrimSpace(loginURL) == "" {
		loginURL = "https://m.uber.com/go/home"
	}
	if _, err := c.callTool(ctx, "browser_tabs", map[string]any{"action": "new", "url": loginURL}); err == nil {
		return nil
	}
	_, err := c.callTool(ctx, "browser_navigate", map[string]any{"url": loginURL})
	return err
}

func (c *playwrightMCPClient) captureArtifacts(ctx context.Context) (*auth.BrowserSessionArtifacts, error) {
	code := `async (page) => {
  const cookies = await page.context().cookies();
  const local = await page.evaluate(() => {
    const out = {};
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i);
      out[k] = localStorage.getItem(k);
    }
    return out;
  });
  const session = await page.evaluate(() => {
    const out = {};
    for (let i = 0; i < sessionStorage.length; i++) {
      const k = sessionStorage.key(i);
      out[k] = sessionStorage.getItem(k);
    }
    return out;
  });
  return { artifacts: { cookies, local_storage: local || {}, session_storage: session || {} } };
}`
	res, err := c.callTool(ctx, "browser_run_code_unsafe", map[string]any{"code": code})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Artifacts auth.BrowserSessionArtifacts `json:"artifacts"`
	}
	if err := decodeToolResultJSON(res, &payload); err != nil {
		// Some Playwright MCP builds may emit non-JSON prose while still executing the code.
		// Fall back to an empty artifact set so browser-auth can still proceed.
		return &auth.BrowserSessionArtifacts{
			Cookies:      []map[string]any{},
			LocalStorage: map[string]string{},
			SessionStore: map[string]string{},
		}, nil
	}
	return &payload.Artifacts, nil
}

func (c *playwrightMCPClient) discoverOptions(ctx context.Context, loginURL, pickupQuery, dropoffQuery string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	sessionJSON, _ := json.Marshal(session)
	productURLJSON, _ := json.Marshal(buildProductSelectionURL(pickupQuery, dropoffQuery))
	code := fmt.Sprintf(`async (page) => {
  const productURL = %s;
  const state = %s || {};
  const context = page.context();
  if (Array.isArray(state.cookies) && state.cookies.length > 0) {
    await context.clearCookies();
    const cookies = state.cookies.filter(c => c && c.name && c.value);
    if (cookies.length) await context.addCookies(cookies);
  }
  await page.goto(productURL, { waitUntil: 'domcontentloaded' });
  await page.evaluate((storageState) => {
    const local = storageState.local_storage || {};
    const sess = storageState.session_storage || {};
    for (const [k, v] of Object.entries(local)) localStorage.setItem(k, String(v));
    for (const [k, v] of Object.entries(sess)) sessionStorage.setItem(k, String(v));
  }, state);
  await page.reload({ waitUntil: 'domcontentloaded' });
  await page.waitForTimeout(2400);
  const options = await page.evaluate(() => {
    const currencyRe = /₹\s*[\d,]+(?:\.\d+)?|Rs\.?\s*[\d,]+(?:\.\d+)?|INR\s*[\d,]+(?:\.\d+)?/i;
    const nodes = Array.from(document.querySelectorAll("li,article,button,div"));
    const out = [];
    const seen = new Set();
    for (const node of nodes) {
      const text = (node.innerText || "").trim();
      if (!text || text.length < 3 || text.length > 240) continue;
      const m = text.match(currencyRe);
      if (!m) continue;
      const fareText = m[0];
      const num = fareText.replace(/,/g, "").match(/(\d+(?:\.\d+)?)/);
      if (!num) continue;
      const cents = Math.round(parseFloat(num[1]) * 100);
      if (!Number.isFinite(cents) || cents <= 0) continue;
      const lines = text.split("\n").map(s => s.trim()).filter(Boolean);
      let product = "";
      for (const line of lines) {
        if (!currencyRe.test(line) && /[A-Za-z]/.test(line) && line.length <= 40) {
          product = line;
          break;
        }
      }
      if (!product) product = "Uber Option";
      const key = product + "|" + cents;
      if (seen.has(key)) continue;
      seen.add(key);
      const etaMatch = text.match(/(\d+)\s*(?:min|mins|minutes)\b/i);
      const etaSeconds = etaMatch ? parseInt(etaMatch[1], 10) * 60 : 0;
      out.push({ id: "", product_name: product, currency: "INR", estimate_cents: cents, fare_text: fareText, eta_seconds: etaSeconds, surge_multiplier: 0 });
      if (out.length >= 8) break;
    }
    return out;
  });
  const onFarePage = /\/go\/product-selection/i.test(window.location.pathname);
  return {
    on_fare_page: onFarePage,
    manual_message: !onFarePage ? "Did not land on Uber product-selection fare page" : "",
    options: options || []
  };
}`, string(productURLJSON), string(sessionJSON))
	res, err := c.callTool(ctx, "browser_run_code_unsafe", map[string]any{"code": code})
	if err != nil {
		return browserRuntimeResult{}, err
	}
	var payload struct {
		Options       []browserRuntimeOption `json:"options"`
		ManualMessage string                 `json:"manual_message"`
		OnFarePage    bool                   `json:"on_fare_page"`
	}
	if err := decodeToolResultJSON(res, &payload); err != nil {
		return browserRuntimeResult{}, err
	}
	if !payload.OnFarePage {
		msg := strings.TrimSpace(payload.ManualMessage)
		if msg == "" {
			msg = "Did not land on Uber fare page"
		}
		return browserRuntimeResult{}, errors.New(msg)
	}
	if len(payload.Options) == 0 {
		return browserRuntimeResult{}, errors.New("uber-browser: no fare options found after filling pickup/dropoff")
	}
	meta := map[string]string{"pickup_query": strings.TrimSpace(pickupQuery), "dropoff_query": strings.TrimSpace(dropoffQuery)}
	usedIDs := make(map[string]struct{}, len(payload.Options))
	for i := range payload.Options {
		candidate := strings.TrimSpace(payload.Options[i].ID)
		if candidate == "" {
			candidate = buildPlaywrightOptionID(meta, payload.Options[i], i)
		}
		if _, exists := usedIDs[candidate]; exists {
			candidate = buildPlaywrightOptionID(meta, payload.Options[i], i+100)
		}
		payload.Options[i].ID = candidate
		usedIDs[candidate] = struct{}{}
	}
	return browserRuntimeResult{Options: payload.Options, ManualMessage: strings.TrimSpace(payload.ManualMessage)}, nil
}

type productSelectionPlace struct {
	AddressLine1 string  `json:"addressLine1"`
	AddressLine2 string  `json:"addressLine2"`
	ID           string  `json:"id"`
	Source       string  `json:"source"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	Provider     string  `json:"provider"`
}

func buildProductSelectionURL(pickupQuery, dropoffQuery string) string {
	base := "https://m.uber.com/go/product-selection"
	pick := buildProductSelectionPlace(strings.TrimSpace(pickupQuery))
	drop := buildProductSelectionPlace(strings.TrimSpace(dropoffQuery))
	q := url.Values{}
	q.Set("pickup", mustJSON(pick))
	q.Set("drop[0]", mustJSON(drop))
	q.Set("marketing_vistor_id", uuid.NewString())
	q.Set("uclick_id", uuid.NewString())
	q.Set("vehicle", envOr("UBER_BROWSER_PRODUCT_VEHICLE", "20013279"))
	return base + "?" + q.Encode()
}

func buildProductSelectionPlace(query string) productSelectionPlace {
	line1, line2 := splitAddress(query)
	return productSelectionPlace{
		AddressLine1: line1,
		AddressLine2: line2,
		ID:           uuid.NewString(),
		Source:       "SEARCH",
		Latitude:     0,
		Longitude:    0,
		Provider:     "uber_places",
	}
}

func splitAddress(query string) (line1, line2 string) {
	if query == "" {
		return "", ""
	}
	parts := strings.Split(query, ",")
	line1 = strings.TrimSpace(parts[0])
	if len(parts) > 1 {
		line2 = strings.TrimSpace(strings.Join(parts[1:], ","))
	}
	if line1 == "" {
		line1 = query
	}
	return line1, line2
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}


func (c *playwrightMCPClient) openDelegatedBookingPage(ctx context.Context, bookingURL string, session auth.BrowserSessionArtifacts) error {
	sessionJSON, _ := json.Marshal(session)
	bookingJSON, _ := json.Marshal(bookingURL)
	code := fmt.Sprintf(`async (page) => {
  const state = %s || {};
  const bookingURL = %s;
  const context = page.context();
  if (Array.isArray(state.cookies) && state.cookies.length > 0) {
    await context.clearCookies();
    const cookies = state.cookies.filter(c => c && c.name && c.value);
    if (cookies.length) await context.addCookies(cookies);
  }
  await page.goto(bookingURL, { waitUntil: 'domcontentloaded' });
  return { ok: true };
}`, string(sessionJSON), string(bookingJSON))
	_, err := c.callTool(ctx, "browser_run_code_unsafe", map[string]any{"code": code})
	return err
}

func (c *playwrightMCPClient) readBookingStatus(ctx context.Context, bookingID string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	code := fmt.Sprintf(`async (page) => {
  const body = ((document.body && document.body.innerText) || "").toLowerCase();
  let status = "delegated";
  if (/driver\\s+arriving|arriving\\s+in/.test(body)) status = "driver_arriving";
  else if (/trip\\s+in\\s+progress|on\\s+trip/.test(body)) status = "in_progress";
  else if (/completed|you\\s+arrived|trip\\s+complete/.test(body)) status = "completed";
  else if (/cancelled|canceled/.test(body)) status = "cancelled";
  const fareMatch = body.match(/(?:₹|rs\\.?|inr)\\s*([\\d,]+(?:\\.\\d+)?)/i);
  const cents = fareMatch ? Math.round(parseFloat(String(fareMatch[1]).replace(/,/g, "")) * 100) : 0;
  return { booking: { id: %q, status, option_id: "", currency: "INR", price_cents: Number.isFinite(cents) ? cents : 0 } };
}`, strings.TrimSpace(bookingID))
	res, err := c.callTool(ctx, "browser_run_code_unsafe", map[string]any{"code": code})
	if err != nil {
		return browserRuntimeResult{}, err
	}
	var payload struct {
		Booking *browserRuntimeBooking `json:"booking"`
	}
	if err := decodeToolResultJSON(res, &payload); err != nil {
		return browserRuntimeResult{}, err
	}
	if payload.Booking == nil {
		return browserRuntimeResult{}, errors.New("uber-browser: empty booking payload from status scrape")
	}
	return browserRuntimeResult{Booking: payload.Booking}, nil
}

func (c *playwrightMCPClient) cancelBooking(ctx context.Context, bookingID, reason string, session auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	code := fmt.Sprintf(`async (page) => {
  const cancelRe = /cancel\\s*(trip|ride|request)?/i;
  let clicked = false;
  const selectors = ["button", "[role='button']", "a"];
  for (const sel of selectors) {
    const nodes = Array.from(document.querySelectorAll(sel));
    for (const node of nodes) {
      const text = (node.innerText || node.textContent || "").trim();
      if (!text || !cancelRe.test(text)) continue;
      node.click();
      clicked = true;
      break;
    }
    if (clicked) break;
  }
  await page.waitForTimeout(800);
  const confirmRe = /(confirm|yes|cancel\\s*trip|cancel\\s*ride)/i;
  const confirmNodes = Array.from(document.querySelectorAll("button,[role='button']"));
  for (const node of confirmNodes) {
    const text = (node.innerText || node.textContent || "").trim();
    if (!text || !confirmRe.test(text)) continue;
    node.click();
    break;
  }
  return {
    booking: {
      id: %q,
      status: clicked ? "cancel_requested" : "delegated",
      option_id: "",
      cancel_reason: %q
    }
  };
}`, strings.TrimSpace(bookingID), strings.TrimSpace(reason))
	res, err := c.callTool(ctx, "browser_run_code_unsafe", map[string]any{"code": code})
	if err != nil {
		return browserRuntimeResult{}, err
	}
	var payload struct {
		Booking *browserRuntimeBooking `json:"booking"`
	}
	if err := decodeToolResultJSON(res, &payload); err != nil {
		return browserRuntimeResult{}, err
	}
	if payload.Booking == nil {
		return browserRuntimeResult{}, errors.New("uber-browser: empty booking payload from cancel action")
	}
	return browserRuntimeResult{Booking: payload.Booking}, nil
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

func mcpTextContent(res *mcp.CallToolResult) string {
	var lines []string
	for _, content := range res.Content {
		text, ok := content.(*mcp.TextContent)
		if ok && strings.TrimSpace(text.Text) != "" {
			lines = append(lines, text.Text)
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

func decodePlaywrightOption(optionID string) (pickupQuery, dropoffQuery string) {
	const prefix = "pw_manual:"
	if !strings.HasPrefix(optionID, prefix) {
		return "", ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(optionID, prefix))
	if err != nil {
		return "", ""
	}
	var payload map[string]string
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return "", ""
	}
	return payload["pickup_query"], payload["dropoff_query"]
}

func buildPlaywrightOptionID(meta map[string]string, opt browserRuntimeOption, ordinal int) string {
	payload := map[string]any{
		"pickup_query":  strings.TrimSpace(meta["pickup_query"]),
		"dropoff_query": strings.TrimSpace(meta["dropoff_query"]),
		"product_name":  strings.TrimSpace(opt.ProductName),
		"estimate_cents": opt.EstimateCents,
		"ordinal":       ordinal,
	}
	raw, _ := json.Marshal(payload)
	return "pw_manual:" + base64.RawURLEncoding.EncodeToString(raw)
}

func buildPlaywrightBookingID(optionID, bookingURL string) string {
	payload := map[string]string{
		"option_id":    strings.TrimSpace(optionID),
		"booking_url":  strings.TrimSpace(bookingURL),
		"requested_at": time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.Marshal(payload)
	return "pw_booking:" + base64.RawURLEncoding.EncodeToString(raw)
}

func decodePlaywrightBookingURL(bookingID string) string {
	const prefix = "pw_booking:"
	if !strings.HasPrefix(bookingID, prefix) {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(bookingID, prefix))
	if err != nil {
		return ""
	}
	var payload map[string]string
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return ""
	}
	return strings.TrimSpace(payload["booking_url"])
}
