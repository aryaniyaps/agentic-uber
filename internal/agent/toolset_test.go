package agent

import (
	"context"
	"testing"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

type toolsetTestAdapter struct {
	resolve func(context.Context, string) (domain.Location, error)
}

func (a toolsetTestAdapter) PlatformID() string { return "test" }

func (a toolsetTestAdapter) ResolveLocation(ctx context.Context, query string) (domain.Location, error) {
	return a.resolve(ctx, query)
}

func (a toolsetTestAdapter) ListOptions(_ context.Context, _, _ domain.Location, _ *time.Time) ([]domain.RideOption, error) {
	return nil, nil
}

func (a toolsetTestAdapter) CreateBooking(_ context.Context, _ domain.RideOption, _ string, _ bool) (domain.Booking, error) {
	return domain.Booking{}, nil
}

func (a toolsetTestAdapter) GetBooking(_ context.Context, _ string) (domain.Booking, error) {
	return domain.Booking{}, nil
}

func (a toolsetTestAdapter) CancelBooking(_ context.Context, _ string, _ string) (domain.Booking, error) {
	return domain.Booking{}, nil
}

type toolsetTestLogStore struct{}

func (toolsetTestLogStore) Append(context.Context, domain.ActionEntry) error { return nil }
func (toolsetTestLogStore) ReadAll(context.Context) ([]domain.ActionEntry, error) {
	return nil, nil
}
func (toolsetTestLogStore) Path() string { return "test.jsonl" }

func TestResolveAndRequireCoordinatesSuccess(t *testing.T) {
	svc, err := booking.NewService(toolsetTestAdapter{
		resolve: func(_ context.Context, _ string) (domain.Location, error) {
			return domain.Location{
				Address:   "Market St, SF",
				Latitude:  37.7936,
				Longitude: -122.3965,
			}, nil
		},
	}, toolsetTestLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	_, err = resolveAndRequireCoordinates(context.Background(), svc, "market st")
	if err != nil {
		t.Fatalf("resolveAndRequireCoordinates() error = %v", err)
	}
}

func TestResolveAndRequireCoordinatesHardFailsWhenMissingCoords(t *testing.T) {
	svc, err := booking.NewService(toolsetTestAdapter{
		resolve: func(_ context.Context, _ string) (domain.Location, error) {
			return domain.Location{Address: "Unknown"}, nil
		},
	}, toolsetTestLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	_, err = resolveAndRequireCoordinates(context.Background(), svc, "unknown place")
	if err == nil {
		t.Fatalf("resolveAndRequireCoordinates() error = nil, want non-nil")
	}
}
