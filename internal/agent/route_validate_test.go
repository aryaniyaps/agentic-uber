package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

type routeLocTestAdapter struct {
	toolsetTestAdapter
}

func (routeLocTestAdapter) ValidatePickup(_ context.Context, address string) error {
	if address == "nowhere" {
		return errors.New("Address not recognized (pickup): nowhere")
	}
	return nil
}

func (routeLocTestAdapter) ValidateDestination(_ context.Context, address string) error {
	if address == "nowhere" {
		return errors.New("Address not recognized (destination): nowhere")
	}
	return nil
}

func TestRequireValidatedRouteRejectsOverrides(t *testing.T) {
	svc, err := booking.NewService(routeLocTestAdapter{
		toolsetTestAdapter: toolsetTestAdapter{
			resolve: func(_ context.Context, _ string) (domain.Location, error) {
				return domain.Location{Address: "A", Latitude: 1, Longitude: 2}, nil
			},
		},
	}, toolsetTestLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc.SetValidatedRoutePickup("pickup")
	svc.SetValidatedRouteDropoff("dropoff")

	if err := requireValidatedRoute(svc, "override", ""); err == nil {
		t.Fatal("requireValidatedRoute() with pickup override error = nil, want non-nil")
	}
}

func TestRequireValidatedRouteRequiresBothValidated(t *testing.T) {
	svc, err := booking.NewService(routeLocTestAdapter{
		toolsetTestAdapter: toolsetTestAdapter{
			resolve: func(_ context.Context, _ string) (domain.Location, error) {
				return domain.Location{Address: "A", Latitude: 1, Longitude: 2}, nil
			},
		},
	}, toolsetTestLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc.SetValidatedRoutePickup("pickup only")

	if err := requireValidatedRoute(svc, "", ""); err == nil {
		t.Fatal("requireValidatedRoute() with only pickup validated error = nil, want non-nil")
	}
}

func TestValidateAndSetPickupUsesUberBrowserValidation(t *testing.T) {
	svc, err := booking.NewService(routeLocTestAdapter{
		toolsetTestAdapter: toolsetTestAdapter{
			resolve: func(_ context.Context, q string) (domain.Location, error) {
				return domain.Location{Address: q, Latitude: 13.0, Longitude: 80.0}, nil
			},
		},
	}, toolsetTestLogStore{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	if err := validateAndSetPickup(context.Background(), svc, "Kotturpuram"); err != nil {
		t.Fatalf("validateAndSetPickup() error = %v", err)
	}
	pickupOK, dropoffOK := svc.RouteValidated()
	if !pickupOK || dropoffOK {
		t.Fatalf("RouteValidated() = (%v, %v), want (true, false)", pickupOK, dropoffOK)
	}
	pickup, _ := svc.RouteQueries()
	if pickup != "Kotturpuram" {
		t.Fatalf("RouteQueries pickup = %q, want Kotturpuram", pickup)
	}

	if err := validateAndSetPickup(context.Background(), svc, "nowhere"); err == nil {
		t.Fatal("validateAndSetPickup(nowhere) error = nil, want non-nil")
	}
}
