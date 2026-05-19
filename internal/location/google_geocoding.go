package location

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

const (
	defaultGoogleGeocodingTimeout = 5 * time.Second
	defaultGoogleGeocodingBaseURL = "https://maps.googleapis.com/maps/api/geocode/json"
)

// GoogleGeocodingResolver resolves named places using Google Geocoding API.
type GoogleGeocodingResolver struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewGoogleGeocodingResolver creates a Google Geocoding resolver.
func NewGoogleGeocodingResolver(baseURL, apiKey string, timeout time.Duration) (*GoogleGeocodingResolver, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultGoogleGeocodingBaseURL
	}
	if _, err := url.Parse(baseURL); err != nil {
		return nil, fmt.Errorf("location: invalid google geocoding base URL: %w", err)
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("location: google geocoding api key is required")
	}
	if timeout <= 0 {
		timeout = defaultGoogleGeocodingTimeout
	}
	return &GoogleGeocodingResolver{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		client:  &http.Client{Timeout: timeout},
	}, nil
}

// Resolve maps a free-form place name to one best-effort coordinate pair.
func (r *GoogleGeocodingResolver) Resolve(ctx context.Context, query string) (domain.Location, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return domain.Location{}, fmt.Errorf("location: empty query")
	}

	parsed, ok, err := ParseLatLng(q)
	if err != nil {
		return domain.Location{}, err
	}
	if ok {
		return parsed, nil
	}

	searchURL, err := url.Parse(r.baseURL)
	if err != nil {
		return domain.Location{}, fmt.Errorf("location: build google geocoding URL: %w", err)
	}
	params := searchURL.Query()
	params.Set("address", q)
	params.Set("key", r.apiKey)
	searchURL.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL.String(), nil)
	if err != nil {
		return domain.Location{}, fmt.Errorf("location: create google geocoding request: %w", err)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return domain.Location{}, fmt.Errorf("location: google geocoding request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return domain.Location{}, fmt.Errorf("location: google geocoding request failed with status %d", resp.StatusCode)
	}

	var payload struct {
		Status       string `json:"status"`
		ErrorMessage string `json:"error_message"`
		Results      []struct {
			FormattedAddress string `json:"formatted_address"`
			Geometry         struct {
				Location struct {
					Lat float64 `json:"lat"`
					Lng float64 `json:"lng"`
				} `json:"location"`
			} `json:"geometry"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return domain.Location{}, fmt.Errorf("location: decode google geocoding response: %w", err)
	}
	if payload.Status != "OK" {
		if payload.Status == "ZERO_RESULTS" {
			return domain.Location{}, fmt.Errorf("location: unable to resolve %q", q)
		}
		if payload.ErrorMessage != "" {
			return domain.Location{}, fmt.Errorf("location: google geocoding status %s: %s", payload.Status, payload.ErrorMessage)
		}
		return domain.Location{}, fmt.Errorf("location: google geocoding status %s", payload.Status)
	}
	if len(payload.Results) == 0 {
		return domain.Location{}, fmt.Errorf("location: unable to resolve %q", q)
	}

	first := payload.Results[0]
	lat := first.Geometry.Location.Lat
	lng := first.Geometry.Location.Lng
	if lat == 0 && lng == 0 {
		return domain.Location{}, fmt.Errorf("location: google geocoding returned empty coordinates for %q", q)
	}
	address := strings.TrimSpace(first.FormattedAddress)
	if address == "" {
		address = q
	}

	return domain.Location{
		Address:   address,
		Latitude:  lat,
		Longitude: lng,
	}, nil
}
