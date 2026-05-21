package platform

import (
	"fmt"
	"strings"
)

// ErrRequiresUberBrowser is returned when ride tools need real m.uber.com scraping.
var ErrRequiresUberBrowser = fmt.Errorf("MARKETPLACE must be uber-browser with UBER_BROWSER_RUNTIME=playwright-mcp for real get_ride_options and request_ride (not deeplink, uber REST, or browser-use-cloud)")

// AssertRealUberWebMarketplace validates env for authenticated web scraping.
func AssertRealUberWebMarketplace() error {
	mp := strings.ToLower(strings.TrimSpace(envOr("MARKETPLACE", "uber-browser")))
	if mp != "uber-browser" {
		return fmt.Errorf("%w: got MARKETPLACE=%q", ErrRequiresUberBrowser, mp)
	}
	rt := strings.ToLower(strings.TrimSpace(envOr("UBER_BROWSER_RUNTIME", "playwright-mcp")))
	if rt != "playwright-mcp" && rt != "playwright" {
		return fmt.Errorf("%w: got UBER_BROWSER_RUNTIME=%q", ErrRequiresUberBrowser, rt)
	}
	return nil
}
