package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aryaniyaps/agentic-uber/internal/auth"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/location"
)

const (
	uberSandboxBaseURL    = "https://sandbox-api.uber.com"
	uberProductionBaseURL = "https://api.uber.com"
)

// UberRidersAdapter calls Uber Riders REST APIs with a user token.
type UberRidersAdapter struct {
	baseURL   string
	client    *http.Client
	tokenSrc  auth.AccessTokenProvider
	userAgent string
	resolver  location.Resolver
}

// NewUberRidersAdapter creates a real Uber Riders adapter.
func NewUberRidersAdapter(tokenSrc auth.AccessTokenProvider, resolver location.Resolver) *UberRidersAdapter {
	baseURL := uberSandboxBaseURL
	if strings.EqualFold(os.Getenv("UBER_ENVIRONMENT"), "production") {
		baseURL = uberProductionBaseURL
	}
	return &UberRidersAdapter{
		baseURL:   baseURL,
		client:    &http.Client{Timeout: 15 * time.Second},
		tokenSrc:  tokenSrc,
		userAgent: "agentic-uber/0.1",
		resolver:  resolver,
	}
}

// PlatformID implements MarketplaceAdapter.
func (a *UberRidersAdapter) PlatformID() string {
	return "uber"
}

// ResolveLocation parses "lat,lng" or resolves a place name through Pelias.
func (a *UberRidersAdapter) ResolveLocation(ctx context.Context, query string) (domain.Location, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return domain.Location{}, fmt.Errorf("uber: empty location query")
	}
	if a.resolver == nil {
		loc, ok, err := location.ParseLatLng(q)
		if err != nil {
			return domain.Location{}, err
		}
		if ok {
			return loc, nil
		}
		return domain.Location{}, fmt.Errorf("uber: location resolver is not configured")
	}
	loc, err := a.resolver.Resolve(ctx, q)
	if err != nil {
		return domain.Location{}, err
	}
	return loc, nil
}

// ListOptions fetches Uber price estimates.
func (a *UberRidersAdapter) ListOptions(ctx context.Context, pickup, dropoff domain.Location, _ *time.Time) ([]domain.RideOption, error) {
	if !location.HasCoordinates(pickup) || !location.HasCoordinates(dropoff) {
		return nil, fmt.Errorf("uber: pickup and dropoff must include coordinates")
	}

	u, err := url.Parse(a.baseURL + "/v1.2/estimates/price")
	if err != nil {
		return nil, fmt.Errorf("uber: parse estimate URL: %w", err)
	}
	q := u.Query()
	q.Set("start_latitude", formatFloat(pickup.Latitude))
	q.Set("start_longitude", formatFloat(pickup.Longitude))
	q.Set("end_latitude", formatFloat(dropoff.Latitude))
	q.Set("end_longitude", formatFloat(dropoff.Longitude))
	u.RawQuery = q.Encode()

	var resp struct {
		Prices []struct {
			ProductID           string  `json:"product_id"`
			DisplayName         string  `json:"localized_display_name"`
			Estimate            string  `json:"estimate"`
			CurrencyCode        string  `json:"currency_code"`
			LowEstimate         int     `json:"low_estimate"`
			HighEstimate        int     `json:"high_estimate"`
			Duration            int     `json:"duration"`
			SurgeMultiplier     float64 `json:"surge_multiplier"`
			Minimum             int     `json:"minimum"`
			Distance            float64 `json:"distance"`
			LocalizedDistance   string  `json:"localized_distance"`
			DisplayNameFallback string  `json:"display_name"`
		} `json:"prices"`
	}

	if err := a.doJSON(ctx, http.MethodGet, u.String(), nil, &resp); err != nil {
		return nil, err
	}

	opts := make([]domain.RideOption, 0, len(resp.Prices))
	for _, p := range resp.Prices {
		id := p.ProductID
		if id == "" {
			id = uuid.NewString()
		}
		name := p.DisplayName
		if name == "" {
			name = p.DisplayNameFallback
		}
		priceCents := estimateCents(p.LowEstimate, p.HighEstimate, p.Minimum)
		opts = append(opts, domain.RideOption{
			ID:              id,
			ProductName:     name,
			Currency:        p.CurrencyCode,
			EstimateCents:   priceCents,
			SurgeMultiplier: p.SurgeMultiplier,
			ETASeconds:      p.Duration,
			Pickup:          pickup,
			Dropoff:         dropoff,
			RequestedAt:     time.Now().UTC(),
		})
	}
	if len(opts) == 0 {
		return nil, fmt.Errorf("uber: no ride options returned")
	}
	return opts, nil
}

// CreateBooking creates a ride request.
func (a *UberRidersAdapter) CreateBooking(ctx context.Context, opt domain.RideOption, _ string, _ bool) (domain.Booking, error) {
	body := map[string]any{
		"product_id":      opt.ID,
		"start_latitude":  opt.Pickup.Latitude,
		"start_longitude": opt.Pickup.Longitude,
		"end_latitude":    opt.Dropoff.Latitude,
		"end_longitude":   opt.Dropoff.Longitude,
	}
	var resp struct {
		RequestID string `json:"request_id"`
		Status    string `json:"status"`
	}
	if err := a.doJSON(ctx, http.MethodPost, a.baseURL+"/v1.2/requests", body, &resp); err != nil {
		return domain.Booking{}, err
	}
	if resp.RequestID == "" {
		return domain.Booking{}, fmt.Errorf("uber: booking response missing request_id")
	}
	return domain.Booking{
		ID:          resp.RequestID,
		Status:      defaultIfEmpty(resp.Status, "processing"),
		Provider:    a.PlatformID(),
		OptionID:    opt.ID,
		Currency:    opt.Currency,
		PriceCents:  opt.EstimateCents,
		LastUpdated: time.Now().UTC(),
	}, nil
}

// GetBooking gets latest ride request status.
func (a *UberRidersAdapter) GetBooking(ctx context.Context, id string) (domain.Booking, error) {
	if strings.TrimSpace(id) == "" {
		return domain.Booking{}, fmt.Errorf("uber: booking id is required")
	}
	var resp struct {
		RequestID string `json:"request_id"`
		Status    string `json:"status"`
	}
	if err := a.doJSON(ctx, http.MethodGet, a.baseURL+"/v1.2/requests/"+url.PathEscape(id), nil, &resp); err != nil {
		return domain.Booking{}, err
	}
	return domain.Booking{
		ID:          defaultIfEmpty(resp.RequestID, id),
		Status:      defaultIfEmpty(resp.Status, "unknown"),
		Provider:    a.PlatformID(),
		LastUpdated: time.Now().UTC(),
	}, nil
}

// CancelBooking cancels a ride request.
func (a *UberRidersAdapter) CancelBooking(ctx context.Context, id string, reason string) (domain.Booking, error) {
	if strings.TrimSpace(id) == "" {
		return domain.Booking{}, fmt.Errorf("uber: booking id is required")
	}
	body := map[string]any{}
	if strings.TrimSpace(reason) != "" {
		body["cancel_reason"] = reason
	}
	var resp struct {
		Status string `json:"status"`
	}
	if err := a.doJSON(ctx, http.MethodDelete, a.baseURL+"/v1.2/requests/"+url.PathEscape(id), body, &resp); err != nil {
		return domain.Booking{}, err
	}
	return domain.Booking{
		ID:           id,
		Status:       defaultIfEmpty(resp.Status, "cancelled"),
		Provider:     a.PlatformID(),
		CancelReason: reason,
		LastUpdated:  time.Now().UTC(),
	}, nil
}

// AuthStatus reports OAuth token readiness for Uber API calls.
func (a *UberRidersAdapter) AuthStatus(ctx context.Context) (AuthStatus, error) {
	status := AuthStatus{
		Authenticated: false,
		Marketplace:   a.PlatformID(),
		LoginCommand:  "go run ./cmd/agentic-uber auth",
		Message:       "Run OAuth auth to obtain Uber API tokens.",
	}
	if a.tokenSrc == nil {
		return status, nil
	}
	if _, err := a.tokenSrc.Token(ctx); err != nil {
		return status, nil
	}
	status.Authenticated = true
	status.Message = "OAuth token is available for Uber API actions."
	return status, nil
}

// Logout removes persisted OAuth token file.
func (a *UberRidersAdapter) Logout(_ context.Context) error {
	path := strings.TrimSpace(os.Getenv("UBER_TOKEN_FILE"))
	if path == "" {
		path = "data/uber_tokens.json"
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("uber: clear token file: %w", err)
	}
	return nil
}

// GetRideHistory is not implemented for API adapter in this version.
func (a *UberRidersAdapter) GetRideHistory(_ context.Context, _ int) ([]domain.RideHistoryEntry, error) {
	return nil, fmt.Errorf("uber: ride history is not supported yet")
}

func (a *UberRidersAdapter) doJSON(ctx context.Context, method, rawURL string, requestBody any, out any) error {
	var bodyReader *strings.Reader
	if requestBody == nil {
		bodyReader = strings.NewReader("")
	} else {
		b, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("uber: marshal request body: %w", err)
		}
		bodyReader = strings.NewReader(string(b))
	}

	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return fmt.Errorf("uber: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", a.userAgent)

	if a.tokenSrc == nil {
		return fmt.Errorf("uber: no token source configured")
	}
	token, err := a.tokenSrc.Token(ctx)
	if err != nil {
		return fmt.Errorf("uber: load oauth token: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("uber: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		var payload map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&payload)
		return fmt.Errorf("uber: API %s %s failed: status=%d payload=%v", method, rawURL, resp.StatusCode, payload)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("uber: decode response: %w", err)
	}
	return nil
}

func estimateCents(low, high, min int) int {
	estimate := low
	if estimate == 0 {
		estimate = high
	}
	if estimate == 0 {
		estimate = min
	}
	return estimate * 100
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 6, 64)
}

func defaultIfEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}
