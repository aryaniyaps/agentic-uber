package booking

import (
	"context"
	"testing"
	"time"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

type fakeAdapter struct {
	options []domain.RideOption
}

func (f fakeAdapter) PlatformID() string { return "fake" }

func (f fakeAdapter) ResolveLocation(_ context.Context, query string) (domain.Location, error) {
	return domain.Location{Address: query}, nil
}

func (f fakeAdapter) ListOptions(_ context.Context, _, _ domain.Location, _ *time.Time) ([]domain.RideOption, error) {
	return f.options, nil
}

func (f fakeAdapter) CreateBooking(_ context.Context, opt domain.RideOption, _ string, _ bool) (domain.Booking, error) {
	return domain.Booking{ID: "req-1", OptionID: opt.ID, Status: "processing"}, nil
}

func (f fakeAdapter) GetBooking(_ context.Context, id string) (domain.Booking, error) {
	return domain.Booking{ID: id, Status: "processing"}, nil
}

func (f fakeAdapter) CancelBooking(_ context.Context, id, reason string) (domain.Booking, error) {
	return domain.Booking{ID: id, Status: "cancelled", CancelReason: reason}, nil
}

type fakeLogStore struct {
	entries []domain.ActionEntry
}

func (f *fakeLogStore) Append(_ context.Context, e domain.ActionEntry) error {
	f.entries = append(f.entries, e)
	return nil
}

func (f *fakeLogStore) ReadAll(_ context.Context) ([]domain.ActionEntry, error) {
	return append([]domain.ActionEntry(nil), f.entries...), nil
}

func (f *fakeLogStore) Path() string { return "logs/test.jsonl" }

func TestDiscoverOptionsCachesAndVerifies(t *testing.T) {
	svc, err := NewService(fakeAdapter{options: []domain.RideOption{
		{ID: "opt-cheap", EstimateCents: 1000},
		{ID: "opt-expensive", EstimateCents: 2000},
	}}, &fakeLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	_, err = svc.DiscoverOptions(context.Background(), domain.Location{Address: "a"}, domain.Location{Address: "b"}, nil)
	if err != nil {
		t.Fatalf("DiscoverOptions() error = %v", err)
	}

	got, err := svc.VerifyOption("opt-cheap")
	if err != nil {
		t.Fatalf("VerifyOption(opt-cheap) error = %v", err)
	}
	if got.ID != "opt-cheap" {
		t.Fatalf("VerifyOption(opt-cheap) id = %q, want %q", got.ID, "opt-cheap")
	}
}

func TestVerifyOptionUnknown(t *testing.T) {
	svc, err := NewService(fakeAdapter{}, &fakeLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if _, err := svc.VerifyOption("missing"); err == nil {
		t.Fatalf("VerifyOption(missing) error = nil, want non-nil")
	}
}

func TestRouteQueriesState(t *testing.T) {
	svc, err := NewService(fakeAdapter{}, &fakeLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc.SetRoutePickup("Times Square")
	svc.SetRouteDropoff("JFK Airport")
	pickup, destination := svc.RouteQueries()
	if pickup != "Times Square" {
		t.Fatalf("pickup = %q, want %q", pickup, "Times Square")
	}
	if destination != "JFK Airport" {
		t.Fatalf("destination = %q, want %q", destination, "JFK Airport")
	}
}

func TestGetTripStatusFallsBackToLatestBooking(t *testing.T) {
	svc, err := NewService(fakeAdapter{options: []domain.RideOption{
		{ID: "opt-1", ProductName: "UberX", Currency: "USD", EstimateCents: 1200},
	}}, &fakeLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if _, err := svc.DiscoverOptions(context.Background(), domain.Location{Address: "a"}, domain.Location{Address: "b"}, nil); err != nil {
		t.Fatalf("DiscoverOptions() error = %v", err)
	}
	if _, err := svc.ExecuteBooking(context.Background(), "opt-1"); err != nil {
		t.Fatalf("ExecuteBooking() error = %v", err)
	}
	got, err := svc.GetTripStatus(context.Background(), "")
	if err != nil {
		t.Fatalf("GetTripStatus() error = %v", err)
	}
	if got.ID != "req-1" {
		t.Fatalf("GetTripStatus() id = %q, want %q", got.ID, "req-1")
	}
}
