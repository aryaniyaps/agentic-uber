package adapters

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/location"
)

// UberDeeplinkAdapter is a fallback that delegates booking into the Uber app.
type UberDeeplinkAdapter struct {
	resolver location.Resolver
}

// NewUberDeeplinkAdapter creates the deeplink adapter.
func NewUberDeeplinkAdapter(resolver location.Resolver) *UberDeeplinkAdapter {
	return &UberDeeplinkAdapter{resolver: resolver}
}

// PlatformID implements MarketplaceAdapter.
func (a *UberDeeplinkAdapter) PlatformID() string { return "uber-deeplink" }

// ResolveLocation returns parsed coordinates or Pelias-resolved coordinates.
func (a *UberDeeplinkAdapter) ResolveLocation(ctx context.Context, query string) (domain.Location, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return domain.Location{}, fmt.Errorf("deeplink: empty location query")
	}
	if a.resolver == nil {
		loc, ok, err := location.ParseLatLng(q)
		if err != nil {
			return domain.Location{}, err
		}
		if ok {
			return loc, nil
		}
		return domain.Location{}, fmt.Errorf("deeplink: location resolver is not configured")
	}
	return a.resolver.Resolve(ctx, q)
}

// ListOptions returns a delegated option placeholder (no fake REST pricing).
func (a *UberDeeplinkAdapter) ListOptions(_ context.Context, pickup, dropoff domain.Location, _ *time.Time) ([]domain.RideOption, error) {
	return []domain.RideOption{
		{
			ID:              "uber-deeplink-default",
			ProductName:     "Uber App (delegated)",
			Currency:        "USD",
			EstimateCents:   0,
			SurgeMultiplier: 0,
			Pickup:          pickup,
			Dropoff:         dropoff,
			RequestedAt:     time.Now().UTC(),
		},
	}, nil
}

// CreateBooking returns a delegated booking with a deep link URL.
func (a *UberDeeplinkAdapter) CreateBooking(_ context.Context, opt domain.RideOption, _ string, _ bool) (domain.Booking, error) {
	link := "https://m.uber.com/ul/?action=setPickup&pickup=my_location"
	if strings.TrimSpace(opt.Dropoff.Address) != "" {
		link += "&dropoff[formatted_address]=" + url.QueryEscape(opt.Dropoff.Address)
	}
	return domain.Booking{
		ID:          uuid.NewString(),
		Status:      "delegated",
		Provider:    a.PlatformID(),
		OptionID:    opt.ID,
		DeepLinkURL: link,
		LastUpdated: time.Now().UTC(),
	}, nil
}

// GetBooking reports delegated status only.
func (a *UberDeeplinkAdapter) GetBooking(_ context.Context, id string) (domain.Booking, error) {
	return domain.Booking{
		ID:          id,
		Status:      "delegated",
		Provider:    a.PlatformID(),
		LastUpdated: time.Now().UTC(),
	}, nil
}

// CancelBooking reports delegated status only.
func (a *UberDeeplinkAdapter) CancelBooking(_ context.Context, id string, reason string) (domain.Booking, error) {
	return domain.Booking{
		ID:           id,
		Status:       "delegated",
		Provider:     a.PlatformID(),
		CancelReason: reason,
		LastUpdated:  time.Now().UTC(),
	}, nil
}
