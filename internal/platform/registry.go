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
	resolver, err := newResolverFromEnv()
	if err != nil {
		return nil, err
	}

	switch strings.ToLower(strings.TrimSpace(envOr("MARKETPLACE", "uber"))) {
	case "uber", "":
		tokenFile := envOr("UBER_TOKEN_FILE", "data/uber_tokens.json")
		return adapters.NewUberRidersAdapter(auth.FileTokenProvider{Path: tokenFile}, resolver), nil
	case "deeplink":
		return adapters.NewUberDeeplinkAdapter(resolver), nil
	default:
		return nil, fmt.Errorf("platform: unsupported MARKETPLACE %q (want uber or deeplink)", os.Getenv("MARKETPLACE"))
	}
}

func newResolverFromEnv() (location.Resolver, error) {
	baseURL := envOr("PELIAS_BASE_URL", "")
	if strings.TrimSpace(baseURL) == "" {
		return nil, fmt.Errorf("platform: PELIAS_BASE_URL is required")
	}
	timeoutMS := envInt("PELIAS_TIMEOUT_MS", 5000)
	if timeoutMS <= 0 {
		timeoutMS = 5000
	}
	return location.NewPeliasResolver(baseURL, envOr("PELIAS_API_KEY", ""), time.Duration(timeoutMS)*time.Millisecond)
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
