package platform

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/adapters"
	"github.com/aryaniyaps/agentic-uber/internal/auth"
	"github.com/aryaniyaps/agentic-uber/internal/location"
)

// NewMarketplaceAdapterFromEnv builds the configured marketplace adapter.
func NewMarketplaceAdapterFromEnv() (adapters.MarketplaceAdapter, error) {
	switch strings.ToLower(strings.TrimSpace(envOr("MARKETPLACE", "uber-browser"))) {
	case "uber", "":
		resolver, err := newResolverFromEnv()
		if err != nil {
			return nil, err
		}
		tokenFile := envOr("UBER_TOKEN_FILE", "data/uber_tokens.json")
		return adapters.NewUberRidersAdapter(auth.FileTokenProvider{Path: tokenFile}, resolver), nil
	case "uber-browser":
		adapter, err := adapters.NewUberBrowserAdapterFromEnv(nil)
		if err != nil {
			return nil, err
		}
		return adapter, nil
	case "deeplink":
		resolver, err := newResolverFromEnv()
		if err != nil {
			return nil, err
		}
		return adapters.NewUberDeeplinkAdapter(resolver), nil
	default:
		return nil, fmt.Errorf("platform: unsupported MARKETPLACE %q (want uber, uber-browser, or deeplink)", os.Getenv("MARKETPLACE"))
	}
}

func newResolverFromEnv() (location.Resolver, error) {
	apiKey := strings.TrimSpace(envOr("GOOGLE_MAPS_API_KEY", ""))
	if apiKey == "" {
		apiKey = strings.TrimSpace(envOr("GOOGLE_API_KEY", ""))
	}
	if apiKey == "" {
		apiKey = strings.TrimSpace(envOr("GEMINI_API_KEY", ""))
	}
	if apiKey == "" {
		return nil, fmt.Errorf("platform: GOOGLE_MAPS_API_KEY (or GOOGLE_API_KEY/GEMINI_API_KEY) is required")
	}
	timeoutMS := envInt("GOOGLE_GEOCODING_TIMEOUT_MS", 5000)
	if timeoutMS <= 0 {
		timeoutMS = 5000
	}
	return location.NewGoogleGeocodingResolver(
		envOr("GOOGLE_GEOCODING_BASE_URL", ""),
		apiKey,
		time.Duration(timeoutMS)*time.Millisecond,
	)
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
