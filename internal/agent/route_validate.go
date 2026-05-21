package agent

import (
	"context"
	"fmt"
	"strings"

	adktool "google.golang.org/adk/tool"
	"google.golang.org/adk/agent/llmagent"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

func userFacingLocationError(query string, err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "address not recognized") ||
		strings.Contains(msg, "unable to resolve") ||
		strings.Contains(msg, "could not be resolved") ||
		strings.Contains(msg, "no matching suggestions") ||
		strings.Contains(msg, "zero_results") {
		return fmt.Errorf("location %q was not found — ask the user to check spelling or provide a more specific address", query)
	}
	return fmt.Errorf("could not validate location %q: %w", query, err)
}

func canonicalAddress(loc domain.Location, fallback string) string {
	if addr := strings.TrimSpace(loc.Address); addr != "" {
		return addr
	}
	return strings.TrimSpace(fallback)
}

func validateAndSetPickup(ctx context.Context, svc *booking.Service, query string) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return fmt.Errorf("pickup address is required")
	}
	if err := svc.ValidatePickup(ctx, query); err != nil {
		return userFacingLocationError(query, err)
	}
	svc.SetValidatedRoutePickup(query)
	return nil
}

func validateAndSetDestination(ctx context.Context, svc *booking.Service, query string) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return fmt.Errorf("destination address is required")
	}
	if err := svc.ValidateDestination(ctx, query); err != nil {
		return userFacingLocationError(query, err)
	}
	svc.SetValidatedRouteDropoff(query)
	return nil
}

func requireValidatedRoute(svc *booking.Service, pickupOverride, destinationOverride string) error {
	if strings.TrimSpace(pickupOverride) != "" || strings.TrimSpace(destinationOverride) != "" {
		return fmt.Errorf("do not pass pickup or destination to get_ride_options; call set_pickup and set_destination first (or set_route for both)")
	}
	pickupOK, dropoffOK := svc.RouteValidated()
	if !pickupOK {
		return fmt.Errorf("pickup is not validated; call set_pickup with the user's pickup address before get_ride_options")
	}
	if !dropoffOK {
		return fmt.Errorf("destination is not validated; call set_destination with the user's destination before get_ride_options")
	}
	pickup, dropoff := svc.RouteQueries()
	if strings.TrimSpace(pickup) == "" {
		return fmt.Errorf("pickup is not set; call set_pickup before get_ride_options")
	}
	if strings.TrimSpace(dropoff) == "" {
		return fmt.Errorf("destination is not set; call set_destination before get_ride_options")
	}
	return nil
}

func beforeToolRequireValidatedRoute(svc *booking.Service) llmagent.BeforeToolCallback {
	return func(ctx adktool.Context, t adktool.Tool, args map[string]any) (map[string]any, error) {
		if t == nil || svc == nil {
			return nil, nil
		}
		switch t.Name() {
		case "get_ride_options", "get_fare_estimate":
			if err := requireValidatedRoute(svc,
				mapStringArg(args, "pickup", "address", "location"),
				mapStringArg(args, "destination")); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
}
