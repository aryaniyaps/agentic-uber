package adapters

import (
	"context"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

// MarketplaceAdapter is the pluggable backend boundary (Uber, Lyft, etc).
type MarketplaceAdapter interface {
	PlatformID() string
	ResolveLocation(ctx context.Context, query string) (domain.Location, error)
	ListOptions(ctx context.Context, pickup, dropoff domain.Location, when *time.Time) ([]domain.RideOption, error)
	CreateBooking(ctx context.Context, opt domain.RideOption, idempotencyKey string) (domain.Booking, error)
	GetBooking(ctx context.Context, id string) (domain.Booking, error)
	CancelBooking(ctx context.Context, id string, reason string) (domain.Booking, error)
}
