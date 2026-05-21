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
	CreateBooking(ctx context.Context, opt domain.RideOption, idempotencyKey string, acceptSurge bool) (domain.Booking, error)
	GetBooking(ctx context.Context, id string) (domain.Booking, error)
	CancelBooking(ctx context.Context, id string, reason string) (domain.Booking, error)
}

// AuthStatus summarizes adapter authentication readiness.
type AuthStatus struct {
	Authenticated bool   `json:"authenticated"`
	Marketplace   string `json:"marketplace"`
	Message       string `json:"message,omitempty"`
	LoginCommand  string `json:"login_command,omitempty"`
	LiveURL       string `json:"live_url,omitempty"`
}

// AuthCapable is an optional adapter capability for auth inspection/logout.
type AuthCapable interface {
	AuthStatus(context.Context) (AuthStatus, error)
	Logout(context.Context) error
}

// AuthBootstrapCapable is an optional adapter capability to start browser-based auth.
type AuthBootstrapCapable interface {
	BootstrapAuth(context.Context) error
}

// AuthImportCookiesCapable imports browser cookies after Windows handoff login (WSL).
type AuthImportCookiesCapable interface {
	ImportCookies(context.Context, string) error
}

// RideHistoryCapable is an optional adapter capability for trip history.
type RideHistoryCapable interface {
	GetRideHistory(context.Context, int) ([]domain.RideHistoryEntry, error)
}

// RouteLocationCapable validates pickup/destination on the marketplace (e.g. m.uber.com autocomplete).
type RouteLocationCapable interface {
	ValidatePickup(context.Context, string) error
	ValidateDestination(context.Context, string) error
}
