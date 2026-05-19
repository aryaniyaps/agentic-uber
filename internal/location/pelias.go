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

const defaultPeliasTimeout = 5 * time.Second

// PeliasResolver resolves named places using a Pelias-compatible API.
type PeliasResolver struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewPeliasResolver creates a Pelias resolver.
func NewPeliasResolver(baseURL, apiKey string, timeout time.Duration) (*PeliasResolver, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return nil, fmt.Errorf("location: pelias base URL is required")
	}
	_, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("location: invalid pelias base URL: %w", err)
	}
	if timeout <= 0 {
		timeout = defaultPeliasTimeout
	}
	return &PeliasResolver{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  strings.TrimSpace(apiKey),
		client:  &http.Client{Timeout: timeout},
	}, nil
}

// Resolve maps a free-form place name to one best-effort coordinate pair.
func (r *PeliasResolver) Resolve(ctx context.Context, query string) (domain.Location, error) {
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

	searchURL, err := url.Parse(r.baseURL + "/v1/search")
	if err != nil {
		return domain.Location{}, fmt.Errorf("location: build pelias URL: %w", err)
	}
	params := searchURL.Query()
	params.Set("text", q)
	params.Set("size", "1")
	if r.apiKey != "" {
		params.Set("api_key", r.apiKey)
	}
	searchURL.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL.String(), nil)
	if err != nil {
		return domain.Location{}, fmt.Errorf("location: create pelias request: %w", err)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return domain.Location{}, fmt.Errorf("location: pelias request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return domain.Location{}, fmt.Errorf("location: pelias search failed with status %d", resp.StatusCode)
	}

	var payload struct {
		Features []struct {
			Geometry struct {
				Type        string    `json:"type"`
				Coordinates []float64 `json:"coordinates"`
			} `json:"geometry"`
			Properties struct {
				Label string `json:"label"`
				Name  string `json:"name"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return domain.Location{}, fmt.Errorf("location: decode pelias response: %w", err)
	}
	if len(payload.Features) == 0 {
		return domain.Location{}, fmt.Errorf("location: unable to resolve %q", q)
	}

	f := payload.Features[0]
	if len(f.Geometry.Coordinates) < 2 {
		return domain.Location{}, fmt.Errorf("location: pelias returned invalid coordinates for %q", q)
	}
	lng := f.Geometry.Coordinates[0]
	lat := f.Geometry.Coordinates[1]
	if lat == 0 && lng == 0 {
		return domain.Location{}, fmt.Errorf("location: pelias returned empty coordinates for %q", q)
	}

	address := strings.TrimSpace(f.Properties.Label)
	if address == "" {
		address = strings.TrimSpace(f.Properties.Name)
	}
	if address == "" {
		address = q
	}

	return domain.Location{
		Address:   address,
		Latitude:  lat,
		Longitude: lng,
	}, nil
}
