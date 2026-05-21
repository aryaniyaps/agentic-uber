package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/auth"
	"github.com/aryaniyaps/agentic-uber/internal/debuglog"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/location"
)

// UberBrowserAdapter automates Uber web flows through an external browser runtime.
type UberBrowserAdapter struct {
	runtime      browserRuntimeClient
	sessionStore *auth.BrowserSessionStore
	resolver     location.Resolver
}

type browserRuntimeClient interface {
	Bootstrap(context.Context, *auth.BrowserSessionArtifacts) (browserRuntimeResult, error)
	ValidatePickup(context.Context, string) error
	ValidateDestination(context.Context, string) error
	ListOptions(context.Context, string, string, auth.BrowserSessionArtifacts) (browserRuntimeResult, error)
	CreateBooking(context.Context, string, auth.BrowserSessionArtifacts, bool) (browserRuntimeResult, error)
	GetBooking(context.Context, string, auth.BrowserSessionArtifacts) (browserRuntimeResult, error)
	CancelBooking(context.Context, string, string, auth.BrowserSessionArtifacts) (browserRuntimeResult, error)
}

// ValidatePickup checks the address on m.uber.com (Playwright MCP).
func (a *UberBrowserAdapter) ValidatePickup(ctx context.Context, address string) error {
	return a.runtime.ValidatePickup(ctx, strings.TrimSpace(address))
}

// ValidateDestination checks the address on m.uber.com (Playwright MCP).
func (a *UberBrowserAdapter) ValidateDestination(ctx context.Context, address string) error {
	return a.runtime.ValidateDestination(ctx, strings.TrimSpace(address))
}

// NewUberBrowserAdapter builds the browser-backed Uber adapter.
func NewUberBrowserAdapter(runtime browserRuntimeClient, sessionStore *auth.BrowserSessionStore, resolver location.Resolver) (*UberBrowserAdapter, error) {
	if runtime == nil {
		return nil, errors.New("uber-browser: runtime is required")
	}
	if sessionStore == nil {
		return nil, errors.New("uber-browser: browser session store is required")
	}
	return &UberBrowserAdapter{
		runtime:      runtime,
		sessionStore: sessionStore,
		resolver:     resolver,
	}, nil
}

// NewUberBrowserAdapterFromEnv creates a browser adapter from environment variables.
func NewUberBrowserAdapterFromEnv(resolver location.Resolver) (*UberBrowserAdapter, error) {
	store, err := auth.NewBrowserSessionStore(
		envOr("UBER_BROWSER_SESSION_FILE", "data/uber_browser_session.json.enc"),
		strings.TrimSpace(os.Getenv("UBER_BROWSER_SESSION_KEY")),
	)
	if err != nil {
		return nil, err
	}
	timeoutMS := envInt("UBER_BROWSER_TIMEOUT_MS", 90000)
	if timeoutMS <= 0 {
		timeoutMS = 90000
	}
	bookingTimeoutMS := envInt("UBER_BROWSER_BOOKING_TIMEOUT_MS", 300000)
	if bookingTimeoutMS <= 0 {
		bookingTimeoutMS = 300000
	}
	if bookingTimeoutMS > 300000 {
		bookingTimeoutMS = 300000
	}
	loginTimeoutMS := envInt("UBER_BROWSER_LOGIN_TIMEOUT_MS", 240000)
	if loginTimeoutMS <= 0 {
		loginTimeoutMS = 240000
	}
	runtime, err := newUberBrowserRuntime(uberBrowserRuntimeConfig{
		Provider:     envOr("UBER_BROWSER_RUNTIME", "playwright-mcp"),
		LoginURL:     envOr("UBER_BROWSER_LOGIN_URL", "https://m.uber.com/go/home"),
		Timeout:         time.Duration(timeoutMS) * time.Millisecond,
		BookingTimeout:  time.Duration(bookingTimeoutMS) * time.Millisecond,
		LoginTimeout:    time.Duration(loginTimeoutMS) * time.Millisecond,
		MaxRetries:  envInt("UBER_BROWSER_MAX_RETRIES", 2),
		Endpoint:    envOr("BROWSER_USE_MCP_ENDPOINT", "https://api.browser-use.com/v3/mcp"),
		APIKey:      envOr("BROWSER_USE_API_KEY", ""),
		Model:       envOr("BROWSER_USE_MODEL", "gpt-5.4-mini"),
		Command:     envOr("PLAYWRIGHT_MCP_COMMAND", "node"),
		CommandArgs: strings.Fields(envOr("PLAYWRIGHT_MCP_ARGS", "./mcp/uber-server/dist/index.js")),
		Executable:  envOr("PLAYWRIGHT_MCP_EXECUTABLE_PATH", ""),
	})
	if err != nil {
		return nil, err
	}
	return NewUberBrowserAdapter(runtime, store, resolver)
}

// PlatformID implements MarketplaceAdapter.
func (a *UberBrowserAdapter) PlatformID() string { return "uber-browser" }

// BootstrapAuth runs initial login bootstrap and stores encrypted browser session artifacts.
func (a *UberBrowserAdapter) BootstrapAuth(ctx context.Context) error {
	var existing *auth.BrowserSessionArtifacts
	if session, err := a.sessionStore.Load(); err == nil {
		existing = &session.Artifacts
	}
	res, err := a.runtime.Bootstrap(ctx, existing)
	if err != nil {
		return err
	}
	if res.Artifacts == nil {
		return errors.New("uber-browser: bootstrap returned empty browser session artifacts")
	}
	if err := a.sessionStore.Save(auth.BrowserSession{
		SchemaVersion: auth.BrowserSessionSchemaVersion,
		SavedAt:       time.Now().UTC(),
		ExpiresAt:     res.ExpiresAt,
		Artifacts:     *res.Artifacts,
	}); err != nil {
		return err
	}
	if strings.EqualFold(stringFromAny(res.Artifacts.Metadata["auth_stage"]), "ready") {
		a.syncPlaywrightSessionRecord()
	}
	return nil
}

// ResolveLocation parses coordinates or resolves address text.
func (a *UberBrowserAdapter) ResolveLocation(ctx context.Context, query string) (domain.Location, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return domain.Location{}, fmt.Errorf("uber-browser: empty location query")
	}
	// #region agent log
	debuglog.Emit("pre-fix-1", "H2", "internal/adapters/uber_browser.go:ResolveLocation", "resolve location input", map[string]any{
		"query":        q,
		"resolver_nil": a.resolver == nil,
	})
	// #endregion
	if a.resolver == nil {
		loc, ok, err := location.ParseLatLng(q)
		if err != nil {
			// #region agent log
			debuglog.Emit("pre-fix-1", "H2", "internal/adapters/uber_browser.go:ResolveLocation", "parse latlng error", map[string]any{
				"query": q,
				"error": err.Error(),
			})
			// #endregion
			return domain.Location{}, err
		}
		if ok {
			// #region agent log
			debuglog.Emit("pre-fix-1", "H2", "internal/adapters/uber_browser.go:ResolveLocation", "parsed latlng", map[string]any{
				"query":     q,
				"latitude":  loc.Latitude,
				"longitude": loc.Longitude,
			})
			// #endregion
			return loc, nil
		}
		// #region agent log
		debuglog.Emit("pre-fix-1", "H2", "internal/adapters/uber_browser.go:ResolveLocation", "using freeform address", map[string]any{
			"query": q,
		})
		// #endregion
		return domain.Location{Address: q}, nil
	}
	loc, err := a.resolver.Resolve(ctx, q)
	if err != nil {
		// #region agent log
		debuglog.Emit("pre-fix-1", "H2", "internal/adapters/uber_browser.go:ResolveLocation", "resolver error", map[string]any{
			"query": q,
			"error": err.Error(),
		})
		// #endregion
		return domain.Location{}, err
	}
	// #region agent log
	debuglog.Emit("pre-fix-1", "H2", "internal/adapters/uber_browser.go:ResolveLocation", "resolver success", map[string]any{
		"query":     q,
		"address":   loc.Address,
		"latitude":  loc.Latitude,
		"longitude": loc.Longitude,
	})
	// #endregion
	return loc, nil
}

// ListOptions fetches ride options from browser automation.
func (a *UberBrowserAdapter) ListOptions(ctx context.Context, pickup, dropoff domain.Location, _ *time.Time) ([]domain.RideOption, error) {
	session, err := a.sessionStore.Load()
	if err != nil {
		return nil, fmt.Errorf("uber-browser: unable to load session (run `go run ./cmd/agentic-uber browser-auth`): %w", err)
	}

	pickupQuery := locationQuery(pickup)
	dropoffQuery := locationQuery(dropoff)
	res, err := a.runtime.ListOptions(ctx, pickupQuery, dropoffQuery, session.Artifacts)
	if err != nil {
		if isUberAuthError(err) {
			a.invalidateAuth(ctx)
		}
		return nil, a.wrapManualError(err)
	}

	if res.Artifacts != nil {
		_ = a.sessionStore.Save(auth.BrowserSession{
			SchemaVersion: auth.BrowserSessionSchemaVersion,
			SavedAt:       time.Now().UTC(),
			ExpiresAt:     playwrightSessionExpiresAt(),
			Artifacts:     *res.Artifacts,
		})
	}

	options := make([]domain.RideOption, 0, len(res.Options))
	for _, opt := range res.Options {
		id := strings.TrimSpace(opt.ID)
		if IsMockOptionID(id) || isPreviewRideOption(id, opt.ProductName) || isDelegatedProduct(opt.ProductName) {
			continue
		}
		if id == "" {
			continue
		}
		estimateCents := opt.EstimateCents
		if estimateCents <= 0 && strings.TrimSpace(opt.FareText) != "" {
			if parsed, ok := parseFareCents(opt.FareText); ok {
				estimateCents = parsed
			}
		}
		if estimateCents <= 0 && strings.TrimSpace(opt.FareText) == "" {
			continue
		}
		options = append(options, domain.RideOption{
			ID:              id,
			ProductName:     opt.ProductName,
			Currency:        defaultIfEmpty(opt.Currency, "INR"),
			EstimateCents:   estimateCents,
			SurgeMultiplier: opt.Surge,
			ETASeconds:      opt.ETASeconds,
			Pickup:          pickup,
			Dropoff:         dropoff,
			RequestedAt:     time.Now().UTC(),
		})
	}
	if err := ValidateRealRideOptions(options); err != nil {
		return nil, err
	}
	return options, nil
}

// CreateBooking creates a booking by selecting an option in browser automation.
func (a *UberBrowserAdapter) CreateBooking(ctx context.Context, opt domain.RideOption, _ string, acceptSurge bool) (domain.Booking, error) {
	session, err := a.sessionStore.Load()
	if err != nil {
		return domain.Booking{}, fmt.Errorf("uber-browser: unable to load session (run `go run ./cmd/agentic-uber browser-auth`): %w", err)
	}
	res, err := a.runtime.CreateBooking(ctx, opt.ID, session.Artifacts, acceptSurge)
	if err != nil {
		if isUberAuthError(err) {
			a.invalidateAuth(ctx)
		}
		return domain.Booking{}, a.wrapManualError(err)
	}
	if res.Booking == nil {
		return domain.Booking{}, errors.New("uber-browser: booking result missing payload")
	}
	if err := ValidateRealBookingResult(res.Booking.Status, ""); err != nil {
		return domain.Booking{}, err
	}
	if res.Artifacts != nil {
		_ = a.sessionStore.Save(auth.BrowserSession{
			SchemaVersion: auth.BrowserSessionSchemaVersion,
			SavedAt:       time.Now().UTC(),
			ExpiresAt:     res.ExpiresAt,
			Artifacts:     *res.Artifacts,
		})
	}
	return domain.Booking{
		ID:          res.Booking.ID,
		Status:      defaultIfEmpty(res.Booking.Status, "processing"),
		Provider:    a.PlatformID(),
		OptionID:    defaultIfEmpty(res.Booking.OptionID, opt.ID),
		Currency:    defaultIfEmpty(res.Booking.Currency, opt.Currency),
		PriceCents:  fallbackInt(res.Booking.PriceCents, opt.EstimateCents),
		DeepLinkURL: deepLinkFromBookingID(res.Booking.ID),
		LastUpdated: time.Now().UTC(),
	}, nil
}

// GetBooking reads booking status from browser automation.
func (a *UberBrowserAdapter) GetBooking(ctx context.Context, id string) (domain.Booking, error) {
	session, err := a.sessionStore.Load()
	if err != nil {
		return domain.Booking{}, fmt.Errorf("uber-browser: unable to load session (run `go run ./cmd/agentic-uber browser-auth`): %w", err)
	}
	res, err := a.runtime.GetBooking(ctx, id, session.Artifacts)
	if err != nil {
		return domain.Booking{}, a.wrapManualError(err)
	}
	if res.Booking == nil {
		return domain.Booking{}, errors.New("uber-browser: booking status result missing payload")
	}
	if res.Artifacts != nil {
		_ = a.sessionStore.Save(auth.BrowserSession{
			SchemaVersion: auth.BrowserSessionSchemaVersion,
			SavedAt:       time.Now().UTC(),
			ExpiresAt:     res.ExpiresAt,
			Artifacts:     *res.Artifacts,
		})
	}
	return domain.Booking{
		ID:          defaultIfEmpty(res.Booking.ID, id),
		Status:      defaultIfEmpty(res.Booking.Status, "unknown"),
		Provider:    a.PlatformID(),
		OptionID:    res.Booking.OptionID,
		Currency:    res.Booking.Currency,
		PriceCents:  res.Booking.PriceCents,
		DeepLinkURL: deepLinkFromBookingID(defaultIfEmpty(res.Booking.ID, id)),
		LastUpdated: time.Now().UTC(),
	}, nil
}

// CancelBooking cancels a booking from browser automation.
func (a *UberBrowserAdapter) CancelBooking(ctx context.Context, id string, reason string) (domain.Booking, error) {
	session, err := a.sessionStore.Load()
	if err != nil {
		return domain.Booking{}, fmt.Errorf("uber-browser: unable to load session (run `go run ./cmd/agentic-uber browser-auth`): %w", err)
	}
	res, err := a.runtime.CancelBooking(ctx, id, reason, session.Artifacts)
	if err != nil {
		return domain.Booking{}, a.wrapManualError(err)
	}
	if res.Booking == nil {
		return domain.Booking{}, errors.New("uber-browser: cancel result missing payload")
	}
	if res.Artifacts != nil {
		_ = a.sessionStore.Save(auth.BrowserSession{
			SchemaVersion: auth.BrowserSessionSchemaVersion,
			SavedAt:       time.Now().UTC(),
			ExpiresAt:     res.ExpiresAt,
			Artifacts:     *res.Artifacts,
		})
	}
	return domain.Booking{
		ID:           defaultIfEmpty(res.Booking.ID, id),
		Status:       defaultIfEmpty(res.Booking.Status, "cancelled"),
		Provider:     a.PlatformID(),
		OptionID:     res.Booking.OptionID,
		Currency:     res.Booking.Currency,
		PriceCents:   res.Booking.PriceCents,
		DeepLinkURL:  deepLinkFromBookingID(defaultIfEmpty(res.Booking.ID, id)),
		CancelReason: defaultIfEmpty(res.Booking.CancelReason, reason),
		LastUpdated:  time.Now().UTC(),
	}, nil
}

const playwrightReadyMessage = "Browser session is ready. Playwright reuses saved cookies across runs until sign-in expires."

// AuthStatus reports whether browser-auth completed successfully.
// Uses the same sources as Login: Playwright cookie files, MCP status, then encrypted session metadata.
func (a *UberBrowserAdapter) AuthStatus(ctx context.Context) (AuthStatus, error) {
	status := AuthStatus{
		Authenticated: false,
		Marketplace:   a.PlatformID(),
		LoginCommand:  "go run ./cmd/agentic-uber browser-auth",
		Message:       "Run the login tool to sign in with the native Playwright browser (session is saved automatically).",
	}

	if rt, ok := a.runtime.(*uberPlaywrightRuntime); ok {
		if payload, pollErr := rt.client.callToolMap(ctx, "status", map[string]any{}); pollErr == nil {
			if isAuthenticated(payload) {
				a.syncPlaywrightSessionRecord()
				return a.authenticatedStatus(), nil
			}
			if playwrightSessionLoggedIn() {
				invalidatePlaywrightSession()
				_ = a.clearEncryptedSession()
			}
		}
	} else if playwrightSessionLoggedIn() {
		return a.authenticatedStatus(), nil
	}

	session, err := a.sessionStore.Load()
	if err != nil {
		if os.IsNotExist(err) {
			return status, nil
		}
		return status, err
	}

	stage := strings.TrimSpace(stringFromAny(session.Artifacts.Metadata["auth_stage"]))
	liveURL := strings.TrimSpace(stringCoalesce(
		stringFromAny(session.Artifacts.Metadata["browser_use_live_url"]),
		stringFromAny(session.Artifacts.Metadata["playwright_live_url"]),
	))
	status.LiveURL = liveURL

	if strings.EqualFold(stage, "ready") && !session.ExpiresAt.Before(time.Now().UTC()) {
		return a.authenticatedStatus(), nil
	}

	if liveURL != "" {
		status.Message = "Browser sign-in is pending. Complete sign-in in the live browser URL, then call status again."
	}
	return status, nil
}

func (a *UberBrowserAdapter) authenticatedStatus() AuthStatus {
	a.syncPlaywrightSessionRecord()
	return AuthStatus{
		Authenticated: true,
		Marketplace:   a.PlatformID(),
		LoginCommand:  "go run ./cmd/agentic-uber browser-auth",
		Message:       playwrightReadyMessage,
	}
}

func (a *UberBrowserAdapter) syncPlaywrightSessionRecord() {
	metadata := map[string]any{
		"auth_stage":    "ready",
		"auth_provider": "playwright-mcp",
	}
	_ = a.sessionStore.Save(auth.BrowserSession{
		SchemaVersion: auth.BrowserSessionSchemaVersion,
		SavedAt:       time.Now().UTC(),
		ExpiresAt:     playwrightSessionExpiresAt(),
		Artifacts:     *readyPlaywrightArtifacts(metadata),
	})
}

func (a *UberBrowserAdapter) clearEncryptedSession() error {
	path := a.sessionStore.Path()
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("uber-browser: clear browser session: %w", err)
	}
	return nil
}

func (a *UberBrowserAdapter) invalidateAuth(ctx context.Context) {
	invalidatePlaywrightSession()
	_ = a.clearEncryptedSession()
	if rt, ok := a.runtime.(*uberPlaywrightRuntime); ok {
		_, _ = rt.client.callToolMap(ctx, "logout", map[string]any{})
	}
}

// Logout clears persisted browser session artifacts.
func (a *UberBrowserAdapter) Logout(ctx context.Context) error {
	a.invalidateAuth(ctx)
	return nil
}

// GetRideHistory is not supported by the browser adapter yet.
func (a *UberBrowserAdapter) GetRideHistory(_ context.Context, _ int) ([]domain.RideHistoryEntry, error) {
	return nil, fmt.Errorf("uber-browser: ride history is not supported yet")
}

func deepLinkFromBookingID(bookingID string) string {
	ref := decodeBrowserUseBookingID(bookingID)
	return strings.TrimSpace(ref.DeepLink)
}

func (a *UberBrowserAdapter) wrapManualError(err error) error {
	if errors.Is(err, ErrManualTakeoverRequired) {
		return fmt.Errorf("uber-browser: manual step required; run the login tool or `go run ./cmd/agentic-uber browser-auth` then retry: %w", err)
	}
	if isUberAuthError(err) {
		return fmt.Errorf("uber-browser: session expired or invalid; run the login tool to sign in again: %w", err)
	}
	return err
}

func locationQuery(loc domain.Location) string {
	if strings.TrimSpace(loc.Address) != "" {
		return strings.TrimSpace(loc.Address)
	}
	if location.HasCoordinates(loc) {
		return fmt.Sprintf("%.6f,%.6f", loc.Latitude, loc.Longitude)
	}
	return ""
}

func fallbackInt(v, fallback int) int {
	if v != 0 {
		return v
	}
	return fallback
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

var fareNumberRe = regexp.MustCompile(`\d+(?:\.\d{1,2})?`)

func parseFareCents(raw string) (int, bool) {
	clean := strings.ReplaceAll(raw, ",", "")
	match := fareNumberRe.FindString(clean)
	if match == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(match, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return int(value * 100), true
}
