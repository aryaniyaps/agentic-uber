package agent

import (
	"context"
	"fmt"

	adktool "google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/location"
)

type resolveLocationArgs struct {
	Query string `json:"query" jsonschema:"Address or lat,lng pair."`
}

type resolveLocationResult struct {
	Address   string  `json:"address"`
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
}

type discoverRideOptionsArgs struct {
	PickupQuery  string `json:"pickup_query" jsonschema:"Pickup address or lat,lng."`
	DropoffQuery string `json:"dropoff_query" jsonschema:"Dropoff address or lat,lng."`
}

type rideOptionDTO struct {
	OptionID         string  `json:"option_id"`
	Product          string  `json:"product"`
	Currency         string  `json:"currency"`
	EstimateCents    int     `json:"estimate_cents"`
	SurgeMultiplier  float64 `json:"surge_multiplier,omitempty"`
	EstimatedSeconds int     `json:"eta_seconds,omitempty"`
}

type discoverRideOptionsResult struct {
	Options []rideOptionDTO `json:"options"`
	Summary map[string]any  `json:"summary,omitempty"`
}

type comparePricesArgs struct {
	OptionIDs []string `json:"option_ids,omitempty" jsonschema:"Optional option ids from discover_ride_options."`
}

type comparePricesResult struct {
	Options []rideOptionDTO `json:"options"`
	Summary map[string]any  `json:"summary,omitempty"`
}

type bookRideArgs struct {
	OptionID string `json:"option_id" jsonschema:"Ride option id from discover_ride_options."`
}

type bookRideResult struct {
	Status     string            `json:"status"`
	RequestID  string            `json:"request_id,omitempty"`
	Provider   string            `json:"provider,omitempty"`
	DeepLink   string            `json:"deep_link_url,omitempty"`
	ActionLog  string            `json:"action_log_path,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	BookingETA int               `json:"booking_eta_seconds,omitempty"`
}

type cancelRideArgs struct {
	RequestID string `json:"request_id" jsonschema:"Ride request id."`
	Reason    string `json:"reason,omitempty" jsonschema:"Optional cancel reason."`
}

type cancelRideResult struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id,omitempty"`
}

type getTripStatusArgs struct {
	RequestID string `json:"request_id" jsonschema:"Ride request id."`
}

type getTripStatusResult struct {
	RequestID   string `json:"request_id"`
	Status      string `json:"status"`
	Provider    string `json:"provider,omitempty"`
	UpdatedUnix int64  `json:"updated_unix,omitempty"`
}

type getActionLogArgs struct{}

type getActionLogResult struct {
	Entries []domain.ActionEntry `json:"entries"`
}

func resolveAndRequireCoordinates(ctx context.Context, svc *booking.Service, query string) (domain.Location, error) {
	loc, err := svc.ResolveLocation(ctx, query)
	if err != nil {
		return domain.Location{}, err
	}
	if !location.HasCoordinates(loc) {
		return domain.Location{}, fmt.Errorf("location %q could not be resolved to coordinates", query)
	}
	return loc, nil
}

// NewTools creates all function tools used by the ride agent.
func NewTools(svc *booking.Service) ([]adktool.Tool, error) {
	resolvePickup, err := functiontool.New(functiontool.Config{
		Name:        "resolve_pickup",
		Description: "Resolve pickup location name or coordinates into precise coordinates.",
	}, func(ctx adktool.Context, args resolveLocationArgs) (resolveLocationResult, error) {
		loc, err := resolveAndRequireCoordinates(context.Background(), svc, args.Query)
		if err != nil {
			return resolveLocationResult{}, err
		}
		return resolveLocationResult{
			Address:   loc.Address,
			Latitude:  loc.Latitude,
			Longitude: loc.Longitude,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	resolveDropoff, err := functiontool.New(functiontool.Config{
		Name:        "resolve_dropoff",
		Description: "Resolve dropoff location name or coordinates into precise coordinates.",
	}, func(ctx adktool.Context, args resolveLocationArgs) (resolveLocationResult, error) {
		loc, err := resolveAndRequireCoordinates(context.Background(), svc, args.Query)
		if err != nil {
			return resolveLocationResult{}, err
		}
		return resolveLocationResult{
			Address:   loc.Address,
			Latitude:  loc.Latitude,
			Longitude: loc.Longitude,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	discover, err := functiontool.New(functiontool.Config{
		Name:        "discover_ride_options",
		Description: "Discover available ride options for pickup and dropoff.",
	}, func(ctx adktool.Context, args discoverRideOptionsArgs) (discoverRideOptionsResult, error) {
		pickup, err := resolveAndRequireCoordinates(context.Background(), svc, args.PickupQuery)
		if err != nil {
			return discoverRideOptionsResult{}, err
		}
		dropoff, err := resolveAndRequireCoordinates(context.Background(), svc, args.DropoffQuery)
		if err != nil {
			return discoverRideOptionsResult{}, err
		}
		options, err := svc.DiscoverOptions(context.Background(), pickup, dropoff, nil)
		if err != nil {
			return discoverRideOptionsResult{}, err
		}
		out := make([]rideOptionDTO, 0, len(options))
		for _, o := range options {
			out = append(out, toOptionDTO(o))
		}
		return discoverRideOptionsResult{
			Options: out,
			Summary: compareSummary(out),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	compare, err := functiontool.New(functiontool.Config{
		Name:        "compare_prices",
		Description: "Compare prices for discovered ride options.",
	}, func(ctx adktool.Context, args comparePricesArgs) (comparePricesResult, error) {
		// We intentionally ask users to call discover first. This keeps adapters stateless.
		if len(args.OptionIDs) == 0 {
			return comparePricesResult{}, fmt.Errorf("compare_prices requires option_ids from discover_ride_options")
		}
		out := make([]rideOptionDTO, 0, len(args.OptionIDs))
		for _, id := range args.OptionIDs {
			opt, err := svc.VerifyOption(id)
			if err != nil {
				return comparePricesResult{}, err
			}
			out = append(out, toOptionDTO(opt))
		}
		return comparePricesResult{
			Options: out,
			Summary: compareSummary(out),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	bookRide, err := functiontool.New(functiontool.Config{
		Name:        "book_ride",
		Description: "Book a selected ride option with explicit user confirmation.",
	}, func(ctx adktool.Context, args bookRideArgs) (bookRideResult, error) {
		opt, err := svc.VerifyOption(args.OptionID)
		if err != nil {
			return bookRideResult{}, err
		}
		if conf := ctx.ToolConfirmation(); conf == nil {
			_ = svc.LogPhase(context.Background(), "requested", "book_ride", map[string]any{"option_id": args.OptionID})
			_ = svc.LogPhase(context.Background(), "verified", "book_ride", map[string]any{
				"option_id":        opt.ID,
				"estimate_cents":   opt.EstimateCents,
				"surge_multiplier": opt.SurgeMultiplier,
				"currency":         opt.Currency,
				"product":          opt.ProductName,
			})
			if err := ctx.RequestConfirmation(confirmationHint(
				fmt.Sprintf("Book %s for %s %d cents (surge %.2fx)", opt.ProductName, opt.Currency, opt.EstimateCents, opt.SurgeMultiplier),
				nil,
			), map[string]any{
				"option_id":        opt.ID,
				"estimate_cents":   opt.EstimateCents,
				"surge_multiplier": opt.SurgeMultiplier,
				"currency":         opt.Currency,
			}); err != nil {
				return bookRideResult{}, err
			}
			ctx.Actions().SkipSummarization = true
			return bookRideResult{Status: "awaiting_confirmation"}, fmt.Errorf("book_ride: %w", adktool.ErrConfirmationRequired)
		} else if !conf.Confirmed {
			_ = svc.LogPhase(context.Background(), "denied", "book_ride", map[string]any{"option_id": args.OptionID})
			return bookRideResult{Status: "cancelled_by_user"}, nil
		}

		booking, err := svc.ExecuteBooking(context.Background(), args.OptionID)
		if err != nil {
			return bookRideResult{}, err
		}
		_ = svc.LogPhase(context.Background(), "executed", "book_ride", map[string]any{"request_id": booking.ID, "option_id": args.OptionID})
		_ = svc.LogPhase(context.Background(), "outcome", "book_ride", map[string]any{
			"request_id":    booking.ID,
			"status":        booking.Status,
			"provider":      booking.Provider,
			"deep_link_url": booking.DeepLinkURL,
		})
		return bookRideResult{
			Status:    booking.Status,
			RequestID: booking.ID,
			Provider:  booking.Provider,
			DeepLink:  booking.DeepLinkURL,
			ActionLog: svc.ActionLogPath(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	cancelRide, err := functiontool.New(functiontool.Config{
		Name:        "cancel_ride",
		Description: "Cancel an active ride request with explicit user confirmation.",
	}, func(ctx adktool.Context, args cancelRideArgs) (cancelRideResult, error) {
		if conf := ctx.ToolConfirmation(); conf == nil {
			_ = svc.LogPhase(context.Background(), "requested", "cancel_ride", map[string]any{"request_id": args.RequestID, "reason": args.Reason})
			if err := ctx.RequestConfirmation(
				confirmationHint(fmt.Sprintf("Cancel ride %s", args.RequestID), nil),
				map[string]any{"request_id": args.RequestID, "reason": args.Reason},
			); err != nil {
				return cancelRideResult{}, err
			}
			ctx.Actions().SkipSummarization = true
			return cancelRideResult{Status: "awaiting_confirmation", RequestID: args.RequestID}, fmt.Errorf("cancel_ride: %w", adktool.ErrConfirmationRequired)
		} else if !conf.Confirmed {
			_ = svc.LogPhase(context.Background(), "denied", "cancel_ride", map[string]any{"request_id": args.RequestID})
			return cancelRideResult{Status: "cancelled_by_user", RequestID: args.RequestID}, nil
		}

		booking, err := svc.ExecuteCancel(context.Background(), args.RequestID, args.Reason)
		if err != nil {
			return cancelRideResult{}, err
		}
		_ = svc.LogPhase(context.Background(), "executed", "cancel_ride", map[string]any{"request_id": args.RequestID})
		_ = svc.LogPhase(context.Background(), "outcome", "cancel_ride", map[string]any{"request_id": args.RequestID, "status": booking.Status})
		return cancelRideResult{
			Status:    booking.Status,
			RequestID: booking.ID,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	getTripStatus, err := functiontool.New(functiontool.Config{
		Name:        "get_trip_status",
		Description: "Get status for a ride request.",
	}, func(ctx adktool.Context, args getTripStatusArgs) (getTripStatusResult, error) {
		booking, err := svc.GetTripStatus(context.Background(), args.RequestID)
		if err != nil {
			return getTripStatusResult{}, err
		}
		return getTripStatusResult{
			RequestID:   booking.ID,
			Status:      booking.Status,
			Provider:    booking.Provider,
			UpdatedUnix: booking.LastUpdated.Unix(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	getActionLog, err := functiontool.New(functiontool.Config{
		Name:        "get_action_log",
		Description: "Return action log entries from this run.",
	}, func(ctx adktool.Context, _ getActionLogArgs) (getActionLogResult, error) {
		entries, err := svc.GetActionLog(context.Background())
		if err != nil {
			return getActionLogResult{}, err
		}
		return getActionLogResult{Entries: entries}, nil
	})
	if err != nil {
		return nil, err
	}

	return []adktool.Tool{
		resolvePickup,
		resolveDropoff,
		discover,
		compare,
		bookRide,
		cancelRide,
		getTripStatus,
		getActionLog,
	}, nil
}

func toOptionDTO(in domain.RideOption) rideOptionDTO {
	return rideOptionDTO{
		OptionID:         in.ID,
		Product:          in.ProductName,
		Currency:         in.Currency,
		EstimateCents:    in.EstimateCents,
		SurgeMultiplier:  in.SurgeMultiplier,
		EstimatedSeconds: in.ETASeconds,
	}
}
