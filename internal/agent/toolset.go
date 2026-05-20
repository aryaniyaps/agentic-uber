package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	adktool "google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/debuglog"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/location"
)

type statusArgs struct{}
type statusResult struct {
	Authenticated bool   `json:"authenticated"`
	Marketplace   string `json:"marketplace"`
	Pickup        string `json:"pickup,omitempty"`
	Destination   string `json:"destination,omitempty"`
	Message       string `json:"message,omitempty"`
	LoginCommand  string `json:"login_command,omitempty"`
	LiveURL       string `json:"live_url,omitempty"`
}

type loginArgs struct{}
type loginResult struct {
	Status      string `json:"status"`
	Message     string `json:"message"`
	Command     string `json:"command,omitempty"`
	LiveURL     string `json:"live_url,omitempty"`
	Marketplace string `json:"marketplace,omitempty"`
}

type importCookiesArgs struct {
	Cookies string `json:"cookies,omitempty" jsonschema:"Optional JSON array of Playwright-format Uber cookies. If empty, reads ~/.striderlabs/uber/cookies.import.json."`
}
type importCookiesResult struct {
	Status      string `json:"status"`
	Message     string `json:"message"`
	Marketplace string `json:"marketplace,omitempty"`
}

type logoutArgs struct{}
type logoutResult struct {
	Status      string `json:"status"`
	Message     string `json:"message,omitempty"`
	Marketplace string `json:"marketplace,omitempty"`
}

type setRouteArgs struct {
	Address string `json:"address" jsonschema:"Address for pickup or destination."`
}

type setRouteResult struct {
	Status      string `json:"status"`
	Pickup      string `json:"pickup,omitempty"`
	Destination string `json:"destination,omitempty"`
}

type routeOptionsArgs struct {
	Pickup      string `json:"pickup,omitempty" jsonschema:"Optional pickup override address."`
	Destination string `json:"destination,omitempty" jsonschema:"Optional destination override address."`
	Headless    *bool  `json:"headless,omitempty" jsonschema:"Ignored by ADK tools, kept for MCP parity."`
}

type rideOptionDTO struct {
	OptionID         string  `json:"option_id"`
	Product          string  `json:"product"`
	Currency         string  `json:"currency"`
	EstimateCents    int     `json:"estimate_cents"`
	SurgeMultiplier  float64 `json:"surge_multiplier,omitempty"`
	EstimatedSeconds int     `json:"eta_seconds,omitempty"`
}

type rideOptionsResult struct {
	Options []rideOptionDTO `json:"options"`
	Summary map[string]any  `json:"summary,omitempty"`
}

type requestRideArgs struct {
	RideType    string `json:"ride_type,omitempty" jsonschema:"Ride type like UberX, Comfort, XL."`
	Confirm     bool   `json:"confirm,omitempty" jsonschema:"Set true to place the ride request."`
	AcceptSurge bool   `json:"accept_surge,omitempty" jsonschema:"Set true after the user re-confirms an updated surge fare."`
	Headless    *bool  `json:"headless,omitempty" jsonschema:"Ignored by ADK tools, kept for MCP parity."`
}

type requestRideResult struct {
	Status                string        `json:"status"`
	RequestID             string        `json:"request_id,omitempty"`
	Provider              string        `json:"provider,omitempty"`
	DeepLink              string        `json:"deep_link_url,omitempty"`
	ActionLog             string        `json:"action_log_path,omitempty"`
	SelectedRide          rideOptionDTO `json:"selected_ride,omitempty"`
	OriginalEstimateCents int           `json:"original_estimate_cents,omitempty"`
	UpdatedEstimateCents  int           `json:"updated_estimate_cents,omitempty"`
	UpdatedFareText       string        `json:"updated_fare_text,omitempty"`
	SurgeMultiplier       float64       `json:"surge_multiplier,omitempty"`
	Preview               bool          `json:"preview"`
	NextStep              string        `json:"next_step,omitempty"`
	Authentication        string        `json:"authentication,omitempty"`
}

type getRideStatusArgs struct {
	Headless *bool `json:"headless,omitempty" jsonschema:"Ignored by ADK tools, kept for MCP parity."`
}

type getRideStatusResult struct {
	RequestID   string `json:"request_id"`
	Status      string `json:"status"`
	Provider    string `json:"provider,omitempty"`
	UpdatedUnix int64  `json:"updated_unix,omitempty"`
}

type cancelRideArgs struct {
	Confirm  bool   `json:"confirm,omitempty" jsonschema:"Set true to confirm cancellation."`
	Reason   string `json:"reason,omitempty" jsonschema:"Optional cancellation reason."`
	Headless *bool  `json:"headless,omitempty" jsonschema:"Ignored by ADK tools, kept for MCP parity."`
}

type cancelRideResult struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id,omitempty"`
	Preview   bool   `json:"preview"`
	NextStep  string `json:"next_step,omitempty"`
}

type getRideHistoryArgs struct {
	Limit    int   `json:"limit,omitempty" jsonschema:"Maximum number of history entries to return."`
	Headless *bool `json:"headless,omitempty" jsonschema:"Ignored by ADK tools, kept for MCP parity."`
}

type getRideHistoryResult struct {
	Status  string                    `json:"status"`
	Entries []domain.RideHistoryEntry `json:"entries,omitempty"`
	Message string                    `json:"message,omitempty"`
}

func resolveAndRequireCoordinates(ctx context.Context, svc *booking.Service, query string) (domain.Location, error) {
	debuglog.Emit("tool-model", "R1", "internal/agent/toolset.go:resolveAndRequireCoordinates", "resolve start", map[string]any{
		"platform_id": svc.PlatformID(),
		"query":       query,
	})
	loc, err := svc.ResolveLocation(ctx, query)
	if err != nil {
		return domain.Location{}, err
	}
	if strings.EqualFold(svc.PlatformID(), "uber-browser") {
		if strings.TrimSpace(loc.Address) == "" {
			loc.Address = strings.TrimSpace(query)
		}
		return loc, nil
	}
	if !location.HasCoordinates(loc) {
		return domain.Location{}, fmt.Errorf("location %q could not be resolved to coordinates", query)
	}
	return loc, nil
}

func NewTools(svc *booking.Service) ([]adktool.Tool, error) {
	statusTool, err := functiontool.New(functiontool.Config{
		Name:        "status",
		Description: "Check Uber authentication and session status, including current pickup and destination if set.",
	}, func(ctx adktool.Context, _ statusArgs) (statusResult, error) {
		auth, err := svc.AuthStatus(context.Background())
		if err != nil {
			return statusResult{}, err
		}
		pickup, destination := svc.RouteQueries()
		return statusResult{
			Authenticated: auth.Authenticated,
			Marketplace:   auth.Marketplace,
			Pickup:        pickup,
			Destination:   destination,
			Message:       auth.Message,
			LoginCommand:  auth.LoginCommand,
			LiveURL:       auth.LiveURL,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	loginTool, err := functiontool.New(functiontool.Config{
		Name:        "login",
		Description: "Start Uber sign-in only when status reports unauthenticated. Opens the native Playwright browser once; saved cookies are reused on later runs. Never accepts passwords via tool calls.",
	}, func(ctx adktool.Context, _ loginArgs) (loginResult, error) {
		auth, err := svc.Login(context.Background())
		if err != nil {
			return loginResult{}, err
		}
		if auth.Authenticated {
			return loginResult{
				Status:      "already_authenticated",
				Message:     auth.Message,
				Command:     auth.LoginCommand,
				LiveURL:     auth.LiveURL,
				Marketplace: auth.Marketplace,
			}, nil
		}
		return loginResult{
			Status:      "auth_required",
			Message:     auth.Message,
			Command:     auth.LoginCommand,
			LiveURL:     auth.LiveURL,
			Marketplace: auth.Marketplace,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	importCookiesTool, err := functiontool.New(functiontool.Config{
		Name:        "import_cookies",
		Description: "Legacy WSL cookie handoff only. On native Windows use login instead; Playwright persists cookies automatically.",
	}, func(ctx adktool.Context, args importCookiesArgs) (importCookiesResult, error) {
		auth, err := svc.ImportCookies(context.Background(), strings.TrimSpace(args.Cookies))
		if err != nil {
			return importCookiesResult{}, err
		}
		return importCookiesResult{
			Status:      "ok",
			Message:     auth.Message,
			Marketplace: auth.Marketplace,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	logoutTool, err := functiontool.New(functiontool.Config{
		Name:        "logout",
		Description: "Clear local authentication session artifacts.",
	}, func(ctx adktool.Context, _ logoutArgs) (logoutResult, error) {
		if err := svc.Logout(context.Background()); err != nil {
			return logoutResult{}, err
		}
		svc.SetRoutePickup("")
		svc.SetRouteDropoff("")
		return logoutResult{
			Status:      "logged_out",
			Message:     "Cleared local auth/session state.",
			Marketplace: svc.PlatformID(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	setPickupTool, err := functiontool.New(functiontool.Config{
		Name:        "set_pickup",
		Description: "Set the pickup location for the current route.",
	}, func(ctx adktool.Context, args setRouteArgs) (setRouteResult, error) {
		if strings.TrimSpace(args.Address) == "" {
			return setRouteResult{}, fmt.Errorf("set_pickup requires address")
		}
		svc.SetRoutePickup(strings.TrimSpace(args.Address))
		pickup, destination := svc.RouteQueries()
		return setRouteResult{Status: "ok", Pickup: pickup, Destination: destination}, nil
	})
	if err != nil {
		return nil, err
	}

	setDestinationTool, err := functiontool.New(functiontool.Config{
		Name:        "set_destination",
		Description: "Set the destination location for the current route.",
	}, func(ctx adktool.Context, args setRouteArgs) (setRouteResult, error) {
		if strings.TrimSpace(args.Address) == "" {
			return setRouteResult{}, fmt.Errorf("set_destination requires address")
		}
		svc.SetRouteDropoff(strings.TrimSpace(args.Address))
		pickup, destination := svc.RouteQueries()
		return setRouteResult{Status: "ok", Pickup: pickup, Destination: destination}, nil
	})
	if err != nil {
		return nil, err
	}

	getFareEstimateTool, err := functiontool.New(functiontool.Config{
		Name:        "get_fare_estimate",
		Description: "Get real fare estimates from authenticated Uber web (requires login). No placeholder preview pricing.",
	}, func(ctx adktool.Context, args routeOptionsArgs) (rideOptionsResult, error) {
		return discoverOptionsWithRoute(svc, args.Pickup, args.Destination)
	})
	if err != nil {
		return nil, err
	}

	getRideOptionsTool, err := functiontool.New(functiontool.Config{
		Name:        "get_ride_options",
		Description: "Get real ride types with pricing and ETAs from authenticated Uber web (requires login).",
	}, func(ctx adktool.Context, args routeOptionsArgs) (rideOptionsResult, error) {
		return discoverOptionsWithRoute(svc, args.Pickup, args.Destination)
	})
	if err != nil {
		return nil, err
	}

	requestRideTool, err := functiontool.New(functiontool.Config{
		Name:        "request_ride",
		Description: "Preview or request a ride. When confirm=true, a confirmation step is required before booking.",
	}, func(ctx adktool.Context, args requestRideArgs) (requestRideResult, error) {
		opt, err := selectOptionForRequest(svc, strings.TrimSpace(args.RideType))
		if err != nil {
			return requestRideResult{}, err
		}
		if !args.Confirm {
			return requestRideResult{
				Status:       "preview_only",
				SelectedRide: toOptionDTO(opt),
				Preview:      true,
				NextStep:     "Call request_ride with confirm=true to place this request.",
			}, nil
		}
		pending, hasSurgePending := svc.SurgePending(opt.ID)

		if conf := ctx.ToolConfirmation(); conf == nil {
			_ = svc.LogPhase(context.Background(), "requested", "request_ride", map[string]any{"option_id": opt.ID})
			var hint string
			var payload map[string]any
			if hasSurgePending || args.AcceptSurge {
				hint = confirmationHint(fmt.Sprintf(
					"Surge updated fare: request %s for %s %d cents (was %d cents, surge %.2fx)",
					opt.ProductName,
					pending.Currency,
					pending.UpdatedPriceCents,
					pending.OriginalEstimateCents,
					pending.SurgeMultiplier,
				), nil)
				payload = map[string]any{
					"option_id":               opt.ID,
					"product":                 opt.ProductName,
					"currency":                pending.Currency,
					"original_estimate_cents": pending.OriginalEstimateCents,
					"updated_estimate_cents":  pending.UpdatedPriceCents,
					"surge_multiplier":        pending.SurgeMultiplier,
					"surge_reconfirmation":    true,
				}
			} else {
				hint = confirmationHint(fmt.Sprintf(
					"Request %s for %s %d cents (surge %.2fx)",
					opt.ProductName, opt.Currency, opt.EstimateCents, opt.SurgeMultiplier,
				), nil)
				payload = map[string]any{
					"option_id":        opt.ID,
					"product":          opt.ProductName,
					"currency":         opt.Currency,
					"estimate_cents":   opt.EstimateCents,
					"surge_multiplier": opt.SurgeMultiplier,
				}
			}
			if err := ctx.RequestConfirmation(hint, payload); err != nil {
				return requestRideResult{}, err
			}
			ctx.Actions().SkipSummarization = true
			return requestRideResult{
				Status:       "awaiting_confirmation",
				SelectedRide: toOptionDTO(opt),
				Preview:      false,
			}, fmt.Errorf("request_ride: %w", adktool.ErrConfirmationRequired)
		} else if !conf.Confirmed {
			_ = svc.LogPhase(context.Background(), "denied", "request_ride", map[string]any{"option_id": opt.ID})
			return requestRideResult{
				Status:       "cancelled_by_user",
				SelectedRide: toOptionDTO(opt),
				Preview:      false,
			}, nil
		}

		var booked domain.Booking
		var bookErr error
		if hasSurgePending || args.AcceptSurge {
			booked, bookErr = svc.ExecuteBookingAfterSurgeConfirm(context.Background(), opt.ID)
		} else {
			booked, bookErr = svc.ExecuteBooking(context.Background(), opt.ID)
		}
		if bookErr != nil {
			var surge *domain.SurgeReconfirmationRequired
			if errors.As(bookErr, &surge) {
				updated := toOptionDTO(opt)
				updated.EstimateCents = surge.Update.UpdatedPriceCents
				updated.SurgeMultiplier = surge.Update.SurgeMultiplier
				return requestRideResult{
					Status:                "fare_updated",
					SelectedRide:          updated,
					OriginalEstimateCents: surge.Update.OriginalEstimateCents,
					UpdatedEstimateCents:  surge.Update.UpdatedPriceCents,
					UpdatedFareText:       surge.Update.FareText,
					SurgeMultiplier:       surge.Update.SurgeMultiplier,
					Preview:               false,
					NextStep: "Tell the user the fare increased, show the new price, and after they agree call request_ride with confirm=true and accept_surge=true.",
				}, nil
			}
			return requestRideResult{}, bookErr
		}
		_ = svc.LogPhase(context.Background(), "executed", "request_ride", map[string]any{"request_id": booked.ID, "option_id": opt.ID})
		return requestRideResult{
			Status:       booked.Status,
			RequestID:    booked.ID,
			Provider:     booked.Provider,
			DeepLink:     booked.DeepLinkURL,
			ActionLog:    svc.ActionLogPath(),
			SelectedRide: toOptionDTO(opt),
			Preview:      false,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	getRideStatusTool, err := functiontool.New(functiontool.Config{
		Name:        "get_ride_status",
		Description: "Get the status of the current or most recent ride.",
	}, func(ctx adktool.Context, args getRideStatusArgs) (getRideStatusResult, error) {
		booking, err := svc.GetTripStatus(context.Background(), "")
		if err != nil {
			return getRideStatusResult{}, err
		}
		return getRideStatusResult{
			RequestID:   booking.ID,
			Status:      booking.Status,
			Provider:    booking.Provider,
			UpdatedUnix: booking.LastUpdated.Unix(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	cancelRideTool, err := functiontool.New(functiontool.Config{
		Name:        "cancel_ride",
		Description: "Preview or cancel a pending/active ride. When confirm=true, a confirmation step is required.",
	}, func(ctx adktool.Context, args cancelRideArgs) (cancelRideResult, error) {
		requestID := svc.LastBookingID()
		if requestID == "" {
			return cancelRideResult{}, fmt.Errorf("no active ride found; request a ride first")
		}
		if !args.Confirm {
			return cancelRideResult{
				Status:    "preview_only",
				RequestID: requestID,
				Preview:   true,
				NextStep:  "Call cancel_ride with confirm=true to proceed.",
			}, nil
		}
		if conf := ctx.ToolConfirmation(); conf == nil {
			if err := ctx.RequestConfirmation(
				confirmationHint(fmt.Sprintf("Cancel ride %s", requestID), nil),
				map[string]any{"request_id": requestID, "reason": args.Reason},
			); err != nil {
				return cancelRideResult{}, err
			}
			ctx.Actions().SkipSummarization = true
			return cancelRideResult{
				Status:    "awaiting_confirmation",
				RequestID: requestID,
				Preview:   false,
			}, fmt.Errorf("cancel_ride: %w", adktool.ErrConfirmationRequired)
		} else if !conf.Confirmed {
			return cancelRideResult{
				Status:    "cancelled_by_user",
				RequestID: requestID,
				Preview:   false,
			}, nil
		}
		cancelled, err := svc.ExecuteCancel(context.Background(), requestID, args.Reason)
		if err != nil {
			return cancelRideResult{}, err
		}
		return cancelRideResult{
			Status:    cancelled.Status,
			RequestID: cancelled.ID,
			Preview:   false,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	getRideHistoryTool, err := functiontool.New(functiontool.Config{
		Name:        "get_ride_history",
		Description: "Get recent Uber ride history.",
	}, func(ctx adktool.Context, args getRideHistoryArgs) (getRideHistoryResult, error) {
		limit := args.Limit
		if limit <= 0 {
			limit = 10
		}
		entries, err := svc.GetRideHistory(context.Background(), limit)
		if err != nil {
			return getRideHistoryResult{
				Status:  "not_supported_for_marketplace",
				Message: err.Error(),
			}, nil
		}
		return getRideHistoryResult{
			Status:  "ok",
			Entries: entries,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	return []adktool.Tool{
		statusTool,
		loginTool,
		importCookiesTool,
		logoutTool,
		setPickupTool,
		setDestinationTool,
		getFareEstimateTool,
		getRideOptionsTool,
		requestRideTool,
		getRideStatusTool,
		cancelRideTool,
		getRideHistoryTool,
	}, nil
}

func discoverOptionsWithRoute(svc *booking.Service, pickupOverride, destinationOverride string) (rideOptionsResult, error) {
	pickupQuery, destinationQuery := svc.RouteQueries()
	if strings.TrimSpace(pickupOverride) != "" {
		pickupQuery = strings.TrimSpace(pickupOverride)
		svc.SetRoutePickup(pickupQuery)
	}
	if strings.TrimSpace(destinationOverride) != "" {
		destinationQuery = strings.TrimSpace(destinationOverride)
		svc.SetRouteDropoff(destinationQuery)
	}
	if strings.TrimSpace(pickupQuery) == "" {
		return rideOptionsResult{}, fmt.Errorf("no pickup location set; call set_pickup first or provide pickup")
	}
	if strings.TrimSpace(destinationQuery) == "" {
		return rideOptionsResult{}, fmt.Errorf("no destination set; call set_destination first or provide destination")
	}
	if strings.EqualFold(svc.PlatformID(), "uber-browser") {
		auth, err := svc.AuthStatus(context.Background())
		if err != nil {
			return rideOptionsResult{}, err
		}
		if !auth.Authenticated {
			return rideOptionsResult{}, fmt.Errorf("not authenticated: %s — run the login tool first", auth.Message)
		}
	}
	pickup, err := resolveAndRequireCoordinates(context.Background(), svc, pickupQuery)
	if err != nil {
		return rideOptionsResult{}, err
	}
	destination, err := resolveAndRequireCoordinates(context.Background(), svc, destinationQuery)
	if err != nil {
		return rideOptionsResult{}, err
	}
	options, err := svc.DiscoverOptions(context.Background(), pickup, destination, nil)
	if err != nil {
		return rideOptionsResult{}, err
	}
	out := make([]rideOptionDTO, 0, len(options))
	for _, opt := range options {
		out = append(out, toOptionDTO(opt))
	}
	return rideOptionsResult{
		Options: out,
		Summary: compareSummary(out),
	}, nil
}

func selectOptionForRequest(svc *booking.Service, rideType string) (domain.RideOption, error) {
	options := svc.LastOptions()
	if len(options) == 0 {
		pickup, destination := svc.RouteQueries()
		if _, err := discoverOptionsWithRoute(svc, pickup, destination); err != nil {
			return domain.RideOption{}, err
		}
		options = svc.LastOptions()
	}
	if len(options) == 0 {
		return domain.RideOption{}, fmt.Errorf("no ride options available; call get_ride_options first")
	}
	if strings.TrimSpace(rideType) == "" {
		return options[0], nil
	}
	want := strings.ToLower(strings.TrimSpace(rideType))
	for _, opt := range options {
		if strings.EqualFold(opt.ProductName, rideType) {
			return opt, nil
		}
	}
	for _, opt := range options {
		if strings.Contains(strings.ToLower(opt.ProductName), want) {
			return opt, nil
		}
	}
	return domain.RideOption{}, fmt.Errorf("ride type %q was not found in current options; call get_ride_options to inspect choices", rideType)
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
