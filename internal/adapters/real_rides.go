package adapters

import (
	"fmt"
	"strings"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

// ErrMockRideData indicates placeholder or non-scraped ride data was rejected.
var ErrMockRideData = fmt.Errorf("mock or placeholder ride data is not allowed")

// IsMockOptionID reports placeholder or non-scraped option identifiers.
func IsMockOptionID(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return true
	}
	if strings.HasPrefix(id, "uber-deeplink") {
		return true
	}
	if strings.HasPrefix(id, "bu_opt_") {
		return true
	}
	return strings.Contains(id, "preview")
}

func isDelegatedProduct(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(n, "delegated") || strings.Contains(n, "uber app (delegated)")
}

// ValidateRealRideOptions rejects placeholder/deeplink/browser-use stub options.
func ValidateRealRideOptions(options []domain.RideOption) error {
	if len(options) == 0 {
		return fmt.Errorf("%w: no options returned", ErrMockRideData)
	}
	real := 0
	for _, opt := range options {
		if IsMockOptionID(opt.ID) || isPreviewRideOption(opt.ID, opt.ProductName) || isDelegatedProduct(opt.ProductName) {
			continue
		}
		if opt.EstimateCents <= 0 && strings.TrimSpace(opt.ProductName) == "" {
			continue
		}
		real++
	}
	if real == 0 {
		return fmt.Errorf("%w: no priced ride options from authenticated Uber web (only placeholders or zero fares)", ErrMockRideData)
	}
	return nil
}

// ValidateRealBookingResult rejects dry-run or delegated booking statuses from MCP.
func ValidateRealBookingResult(status, message string) error {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "preview_only", "manual_action_required", "delegated", "cancelled_by_user":
		return fmt.Errorf("%w: booking status %q (%s)", ErrMockRideData, status, strings.TrimSpace(message))
	case "fare_updated":
		return nil
	case "requested", "booked", "processing", "active", "cancelled":
		return nil
	}
	if s == "" {
		return fmt.Errorf("%w: empty booking status from browser", ErrMockRideData)
	}
	return nil
}
