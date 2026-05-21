package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	adktool "google.golang.org/adk/tool"
	"google.golang.org/adk/tool/functiontool"

	"github.com/aryaniyaps/agentic-uber/internal/adapters"
	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/debuglog"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/location"
	"github.com/aryaniyaps/agentic-uber/internal/platform"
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
	ActionLogPath string `json:"action_log_path,omitempty"`
	RunID         string `json:"run_id,omitempty"`
}

type getActionLogArgs struct {
	Limit int `json:"limit,omitempty" jsonschema:"Maximum entries to return (default 50)."`
}
type getActionLogResult struct {
	Status        string               `json:"status"`
	ActionLogPath string               `json:"action_log_path"`
	RunID         string               `json:"run_id"`
	Count         int                  `json:"count"`
	Entries       []domain.ActionEntry `json:"entries"`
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

type setPickupArgs struct {
	Pickup   string `json:"pickup" jsonschema:"Pickup address from the user (required). Example: Kotturpuram, Chennai, Tamil Nadu, India."`
	Address  string `json:"address,omitempty" jsonschema:"Alias for pickup."`
	Location string `json:"location,omitempty" jsonschema:"Alias for pickup."`
}

type setDestinationArgs struct {
	Destination string `json:"destination" jsonschema:"Destination address from the user (required). Example: Phoenix Marketcity, Velachery, Chennai, India."`
	Address     string `json:"address,omitempty" jsonschema:"Alias for destination."`
	Location    string `json:"location,omitempty" jsonschema:"Alias for destination."`
}

type setRouteBothArgs struct {
	Pickup      string `json:"pickup" jsonschema:"Pickup address from the user (required)."`
	Destination string `json:"destination" jsonschema:"Destination address from the user (required)."`
}

func pickupFromArgs(args setPickupArgs) string {
	if s := strings.TrimSpace(args.Pickup); s != "" {
		return s
	}
	if s := strings.TrimSpace(args.Address); s != "" {
		return s
	}
	return strings.TrimSpace(args.Location)
}

func destinationFromArgs(args setDestinationArgs) string {
	if s := strings.TrimSpace(args.Destination); s != "" {
		return s
	}
	if s := strings.TrimSpace(args.Address); s != "" {
		return s
	}
	return strings.TrimSpace(args.Location)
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
	OptionID    string `json:"option_id,omitempty" jsonschema:"Option id from get_ride_options (e.g. uber-web-4). Use summary.cheapest_option_id when user wants the cheapest ride."`
	RideType    string `json:"ride_type,omitempty" jsonschema:"Ride type like UberX, Comfort, XL. Used when option_id is omitted."`
	AcceptSurge bool   `json:"accept_surge,omitempty" jsonschema:"Set true only after a fare_updated response and the user re-confirms the new price."`
	Headless    *bool  `json:"headless,omitempty" jsonschema:"Ignored by ADK tools, kept for MCP parity."`
}

type requestRideResult struct {
	Status                string        `json:"status"`
	RequestID             string        `json:"request_id,omitempty"`
	Provider              string        `json:"provider,omitempty"`
	DeepLink              string        `json:"deep_link_url,omitempty"`
	ActionLog             string        `json:"action_log_path,omitempty"`
	SelectedRide          rideOptionDTO `json:"selected_ride,omitempty"`
	FinalPriceCents       int           `json:"final_price_cents,omitempty"`
	FinalPriceDisplay     string        `json:"final_price_display,omitempty"`
	Pickup                string        `json:"pickup,omitempty"`
	Destination           string        `json:"destination,omitempty"`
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
		logToolRequested(svc, ctx, "status", nil)
		auth, err := svc.AuthStatus(context.Background())
		if err != nil {
			logToolFailed(svc, ctx, "status", err, nil)
			return statusResult{}, err
		}
		pickup, destination := svc.RouteQueries()
		out := statusResult{
			Authenticated: auth.Authenticated,
			Marketplace:   auth.Marketplace,
			Pickup:        pickup,
			Destination:   destination,
			Message:       auth.Message,
			LoginCommand:  auth.LoginCommand,
			LiveURL:       auth.LiveURL,
			ActionLogPath: svc.ActionLogPath(),
			RunID:         svc.RunID(),
		}
		logToolExecuted(svc, ctx, "status", map[string]any{"authenticated": auth.Authenticated})
		return out, nil
	})
	if err != nil {
		return nil, err
	}

	loginTool, err := functiontool.New(functiontool.Config{
		Name:        "login",
		Description: "Start Uber sign-in only when status reports unauthenticated. Opens the native Playwright browser once; saved cookies are reused on later runs. Never accepts passwords via tool calls.",
	}, func(ctx adktool.Context, _ loginArgs) (loginResult, error) {
		logToolRequested(svc, ctx, "login", nil)
		auth, err := svc.Login(context.Background())
		if err != nil {
			logToolFailed(svc, ctx, "login", err, nil)
			return loginResult{}, err
		}
		if auth.Authenticated {
			logToolExecuted(svc, ctx, "login", map[string]any{"status": "already_authenticated"})
			return loginResult{
				Status:      "already_authenticated",
				Message:     auth.Message,
				Command:     auth.LoginCommand,
				LiveURL:     auth.LiveURL,
				Marketplace: auth.Marketplace,
			}, nil
		}
		logToolExecuted(svc, ctx, "login", map[string]any{"status": "auth_required"})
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
		logToolRequested(svc, ctx, "import_cookies", args)
		auth, err := svc.ImportCookies(context.Background(), strings.TrimSpace(args.Cookies))
		if err != nil {
			logToolFailed(svc, ctx, "import_cookies", err, nil)
			return importCookiesResult{}, err
		}
		logToolExecuted(svc, ctx, "import_cookies", map[string]any{"marketplace": auth.Marketplace})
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
		logToolRequested(svc, ctx, "logout", nil)
		if err := svc.Logout(context.Background()); err != nil {
			logToolFailed(svc, ctx, "logout", err, nil)
			return logoutResult{}, err
		}
		svc.SetRoutePickup("")
		svc.SetRouteDropoff("")
		svc.ClearRouteValidation()
		logToolExecuted(svc, ctx, "logout", nil)
		return logoutResult{
			Status:      "logged_out",
			Message:     "Cleared local auth/session state.",
			Marketplace: svc.PlatformID(),
		}, nil
	})
	if err != nil {
		return nil, err
	}

	setRouteTool, err := functiontool.New(functiontool.Config{
		Name:        "set_route",
		Description: "Validate pickup and destination on m.uber.com (or geocode for other marketplaces). Use when the user gave both places. REQUIRED: pickup and destination strings. On failure, tell the user which place was not found.",
	}, func(ctx adktool.Context, args setRouteBothArgs) (setRouteResult, error) {
		logToolRequested(svc, ctx, "set_route", args)
		pickup := strings.TrimSpace(args.Pickup)
		destination := strings.TrimSpace(args.Destination)
		if pickup == "" || destination == "" {
			err := fmt.Errorf("set_route requires pickup and destination (example: {\"pickup\":\"Kotturpuram, Chennai\",\"destination\":\"Phoenix Marketcity, Velachery\"})")
			logToolFailed(svc, ctx, "set_route", err, nil)
			return setRouteResult{}, err
		}
		if err := validateAndSetPickup(context.Background(), svc, pickup); err != nil {
			logToolFailed(svc, ctx, "set_route", err, nil)
			return setRouteResult{}, err
		}
		if err := validateAndSetDestination(context.Background(), svc, destination); err != nil {
			svc.SetRoutePickup("")
			svc.ClearRouteValidation()
			logToolFailed(svc, ctx, "set_route", err, nil)
			return setRouteResult{}, err
		}
		pickup, destination = svc.RouteQueries()
		logToolExecuted(svc, ctx, "set_route", map[string]any{"pickup": pickup, "destination": destination})
		return setRouteResult{Status: "ok", Pickup: pickup, Destination: destination}, nil
	})
	if err != nil {
		return nil, err
	}

	setPickupTool, err := functiontool.New(functiontool.Config{
		Name:        "set_pickup",
		Description: "Validate pickup on m.uber.com autocomplete (requires login). REQUIRED: pickup (full address). Call before get_ride_options. If the place does not exist, returns an error — tell the user and do not call get_ride_options.",
	}, func(ctx adktool.Context, args setPickupArgs) (setRouteResult, error) {
		logToolRequested(svc, ctx, "set_pickup", args)
		addr := pickupFromArgs(args)
		if addr == "" {
			err := fmt.Errorf("set_pickup requires pickup (example: {\"pickup\":\"Kotturpuram, Chennai, Tamil Nadu, India\"})")
			logToolFailed(svc, ctx, "set_pickup", err, nil)
			return setRouteResult{}, err
		}
		if err := validateAndSetPickup(context.Background(), svc, addr); err != nil {
			logToolFailed(svc, ctx, "set_pickup", err, nil)
			return setRouteResult{}, err
		}
		pickup, destination := svc.RouteQueries()
		logToolExecuted(svc, ctx, "set_pickup", map[string]any{"pickup": pickup, "destination": destination})
		return setRouteResult{Status: "ok", Pickup: pickup, Destination: destination}, nil
	})
	if err != nil {
		return nil, err
	}

	setDestinationTool, err := functiontool.New(functiontool.Config{
		Name:        "set_destination",
		Description: "Validate destination on m.uber.com autocomplete (requires login). REQUIRED: destination (full address). Call after set_pickup and before get_ride_options. On error, tell the user the place was not found.",
	}, func(ctx adktool.Context, args setDestinationArgs) (setRouteResult, error) {
		logToolRequested(svc, ctx, "set_destination", args)
		addr := destinationFromArgs(args)
		if addr == "" {
			err := fmt.Errorf("set_destination requires destination (example: {\"destination\":\"Phoenix Marketcity, Velachery, Chennai\"})")
			logToolFailed(svc, ctx, "set_destination", err, nil)
			return setRouteResult{}, err
		}
		if err := validateAndSetDestination(context.Background(), svc, addr); err != nil {
			logToolFailed(svc, ctx, "set_destination", err, nil)
			return setRouteResult{}, err
		}
		pickup, destination := svc.RouteQueries()
		logToolExecuted(svc, ctx, "set_destination", map[string]any{"pickup": pickup, "destination": destination})
		return setRouteResult{Status: "ok", Pickup: pickup, Destination: destination}, nil
	})
	if err != nil {
		return nil, err
	}

	getFareEstimateTool, err := functiontool.New(functiontool.Config{
		Name:        "get_fare_estimate",
		Description: "Get real fare estimates from m.uber.com (requires login). Same prerequisites as get_ride_options: set_pickup and set_destination first; do not pass addresses here.",
	}, func(ctx adktool.Context, args routeOptionsArgs) (rideOptionsResult, error) {
		logToolRequested(svc, ctx, "get_fare_estimate", args)
		if err := platform.AssertRealUberWebMarketplace(); err != nil {
			logToolFailed(svc, ctx, "get_fare_estimate", err, nil)
			return rideOptionsResult{}, err
		}
		out, err := discoverOptionsWithRoute(ctx, svc, args.Pickup, args.Destination)
		if err != nil {
			logToolFailed(svc, ctx, "get_fare_estimate", err, nil)
			return rideOptionsResult{}, err
		}
		logToolExecuted(svc, ctx, "get_fare_estimate", map[string]any{"options_count": len(out.Options)})
		return out, nil
	})
	if err != nil {
		return nil, err
	}

	getRideOptionsTool, err := functiontool.New(functiontool.Config{
		Name:        "get_ride_options",
		Description: "Get real ride types with pricing and ETAs from m.uber.com. Requires set_pickup and set_destination (or set_route) to succeed first — do not pass pickup/destination here.",
	}, func(ctx adktool.Context, args routeOptionsArgs) (rideOptionsResult, error) {
		logToolRequested(svc, ctx, "get_ride_options", args)
		if err := platform.AssertRealUberWebMarketplace(); err != nil {
			logToolFailed(svc, ctx, "get_ride_options", err, nil)
			return rideOptionsResult{}, err
		}
		out, err := discoverOptionsWithRoute(ctx, svc, args.Pickup, args.Destination)
		if err != nil {
			logToolFailed(svc, ctx, "get_ride_options", err, nil)
			return rideOptionsResult{}, err
		}
		logToolExecuted(svc, ctx, "get_ride_options", map[string]any{"options_count": len(out.Options)})
		return out, nil
	})
	if err != nil {
		return nil, err
	}

	requestRideTool, err := functiontool.New(functiontool.Config{
		Name:                "request_ride",
		Description:         "Book a ride for option_id on m.uber.com. In chat first, tell the user the ride type/product name and formatted price from get_ride_options, then call this tool; ADK then shows Confirm/Reject buttons.",
		RequireConfirmation: true,
	}, func(ctx adktool.Context, args requestRideArgs) (requestRideResult, error) {
		logToolRequested(svc, ctx, "request_ride", args)
		if err := platform.AssertRealUberWebMarketplace(); err != nil {
			logToolFailed(svc, ctx, "request_ride", err, nil)
			return requestRideResult{}, err
		}
		opt, err := selectOptionForRequest(svc, strings.TrimSpace(args.OptionID), strings.TrimSpace(args.RideType))
		if err != nil {
			logToolFailed(svc, ctx, "request_ride", err, nil)
			return requestRideResult{}, err
		}
		logToolVerified(svc, ctx, "request_ride", map[string]any{
			"option_id": opt.ID,
			"product":   opt.ProductName,
		})
		selected := toOptionDTO(opt)
		pickup, destination := svc.RouteQueries()
		finalPrice := formatMoney(opt.EstimateCents, opt.Currency)

		if conf := ctx.ToolConfirmation(); conf != nil && !conf.Confirmed {
			logToolPhase(svc, ctx, "denied", "request_ride", map[string]any{"option_id": opt.ID})
			return requestRideResult{
				Status:            "cancelled_by_user",
				SelectedRide:      selected,
				FinalPriceDisplay: finalPrice,
				Pickup:            pickup,
				Destination:       destination,
				Preview:           false,
				NextStep:          "Booking was not placed.",
			}, nil
		}

		_, hasSurgePending := svc.SurgePending(opt.ID)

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
				logToolPhase(svc, ctx, "fare_updated", "request_ride", map[string]any{
					"original_estimate_cents": surge.Update.OriginalEstimateCents,
					"updated_price_cents":     surge.Update.UpdatedPriceCents,
					"surge_multiplier":        surge.Update.SurgeMultiplier,
				})
				updatedPrice := formatMoney(surge.Update.UpdatedPriceCents, surge.Update.Currency)
				return requestRideResult{
					Status:                "fare_updated",
					SelectedRide:          updated,
					FinalPriceCents:       surge.Update.UpdatedPriceCents,
					FinalPriceDisplay:     updatedPrice,
					OriginalEstimateCents: surge.Update.OriginalEstimateCents,
					UpdatedEstimateCents:  surge.Update.UpdatedPriceCents,
					UpdatedFareText:       surge.Update.FareText,
					SurgeMultiplier:       surge.Update.SurgeMultiplier,
					Preview:               false,
					NextStep: fmt.Sprintf(
						"Fares increased for %s: now %s (was %s, surge %.2fx). Tell the user the ride type and new price in chat, then call request_ride with accept_surge=true and option_id=%q.",
						opt.ProductName,
						updatedPrice,
						formatMoney(surge.Update.OriginalEstimateCents, surge.Update.Currency),
						surge.Update.SurgeMultiplier,
						opt.ID,
					),
				}, nil
			}
			logToolFailed(svc, ctx, "request_ride", bookErr, map[string]any{"option_id": opt.ID})
			return requestRideResult{}, bookErr
		}
		logToolExecuted(svc, ctx, "request_ride", map[string]any{"request_id": booked.ID, "option_id": opt.ID, "status": booked.Status})
		return requestRideResult{
			Status:            booked.Status,
			RequestID:         booked.ID,
			Provider:          booked.Provider,
			DeepLink:          booked.DeepLinkURL,
			ActionLog:         svc.ActionLogPath(),
			SelectedRide:      selected,
			FinalPriceCents:   opt.EstimateCents,
			FinalPriceDisplay: finalPrice,
			Pickup:            pickup,
			Destination:       destination,
			Preview:           false,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	getRideStatusTool, err := functiontool.New(functiontool.Config{
		Name:        "get_ride_status",
		Description: "Get the status of the current or most recent ride.",
	}, func(ctx adktool.Context, args getRideStatusArgs) (getRideStatusResult, error) {
		logToolRequested(svc, ctx, "get_ride_status", args)
		booking, err := svc.GetTripStatus(context.Background(), "")
		if err != nil {
			logToolFailed(svc, ctx, "get_ride_status", err, nil)
			return getRideStatusResult{}, err
		}
		logToolExecuted(svc, ctx, "get_ride_status", map[string]any{"request_id": booking.ID, "status": booking.Status})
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
		Description: "Preview or cancel a ride. Use confirm=true to cancel after the user agrees in chat.",
	}, func(ctx adktool.Context, args cancelRideArgs) (cancelRideResult, error) {
		logToolRequested(svc, ctx, "cancel_ride", args)
		requestID := svc.LastBookingID()
		if requestID == "" {
			err := fmt.Errorf("no active ride found; request a ride first")
			logToolFailed(svc, ctx, "cancel_ride", err, nil)
			return cancelRideResult{}, err
		}
		if !args.Confirm {
			logToolExecuted(svc, ctx, "cancel_ride", map[string]any{"status": "preview_only", "request_id": requestID})
			return cancelRideResult{
				Status:    "preview_only",
				RequestID: requestID,
				Preview:   true,
				NextStep:  "Call cancel_ride with confirm=true to proceed.",
			}, nil
		}
		cancelled, err := svc.ExecuteCancel(context.Background(), requestID, args.Reason)
		if err != nil {
			logToolFailed(svc, ctx, "cancel_ride", err, map[string]any{"request_id": requestID})
			return cancelRideResult{}, err
		}
		logToolExecuted(svc, ctx, "cancel_ride", map[string]any{"request_id": cancelled.ID, "status": cancelled.Status})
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
		logToolRequested(svc, ctx, "get_ride_history", args)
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
		logToolExecuted(svc, ctx, "get_ride_history", map[string]any{"entries_count": len(entries)})
		return getRideHistoryResult{
			Status:  "ok",
			Entries: entries,
		}, nil
	})
	if err != nil {
		return nil, err
	}

	getActionLogTool, err := functiontool.New(functiontool.Config{
		Name:        "get_action_log",
		Description: "Read the append-only action log for this server run (requested/verified/executed/failed events).",
	}, func(ctx adktool.Context, args getActionLogArgs) (getActionLogResult, error) {
		logToolRequested(svc, ctx, "get_action_log", args)
		entries, err := svc.GetActionLog(context.Background())
		if err != nil {
			logToolFailed(svc, ctx, "get_action_log", err, nil)
			return getActionLogResult{}, err
		}
		sessionID := ctx.SessionID()
		filtered := entries
		if strings.TrimSpace(sessionID) != "" {
			filtered = make([]domain.ActionEntry, 0, len(entries))
			for _, e := range entries {
				if e.SessionID == sessionID || (e.SessionID == "" && matchSessionInDetails(e, sessionID)) {
					filtered = append(filtered, e)
				}
			}
		}
		limit := args.Limit
		if limit <= 0 {
			limit = 50
		}
		if len(filtered) > limit {
			filtered = filtered[len(filtered)-limit:]
		}
		logToolExecuted(svc, ctx, "get_action_log", map[string]any{"count": len(filtered)})
		return getActionLogResult{
			Status:        "ok",
			ActionLogPath: svc.ActionLogPath(),
			RunID:         svc.RunID(),
			Count:         len(filtered),
			Entries:       filtered,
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
		setRouteTool,
		setPickupTool,
		setDestinationTool,
		getFareEstimateTool,
		getRideOptionsTool,
		requestRideTool,
		getRideStatusTool,
		cancelRideTool,
		getRideHistoryTool,
		getActionLogTool,
	}, nil
}

func matchSessionInDetails(e domain.ActionEntry, sessionID string) bool {
	if e.Details == nil {
		return false
	}
	sid, _ := e.Details["session_id"].(string)
	return sid == sessionID
}

func discoverOptionsWithRoute(ctx adktool.Context, svc *booking.Service, pickupOverride, destinationOverride string) (rideOptionsResult, error) {
	if err := requireValidatedRoute(svc, pickupOverride, destinationOverride); err != nil {
		return rideOptionsResult{}, err
	}
	pickupQuery, destinationQuery := svc.RouteQueries()
	if strings.EqualFold(svc.PlatformID(), "uber-browser") {
		auth, err := svc.AuthStatus(context.Background())
		if err != nil {
			return rideOptionsResult{}, err
		}
		if !auth.Authenticated {
			return rideOptionsResult{}, fmt.Errorf("not authenticated: %s — run the login tool first", auth.Message)
		}
		logToolVerified(svc, ctx, "discover_options", map[string]any{"authenticated": true})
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
	if err := adapters.ValidateRealRideOptions(options); err != nil {
		return rideOptionsResult{}, err
	}
	out := make([]rideOptionDTO, 0, len(options))
	for _, opt := range options {
		if adapters.IsMockOptionID(opt.ID) {
			continue
		}
		out = append(out, toOptionDTO(opt))
	}
	if len(out) == 0 {
		return rideOptionsResult{}, adapters.ErrMockRideData
	}
	return rideOptionsResult{
		Options: out,
		Summary: compareSummary(out),
	}, nil
}

func selectOptionForRequest(svc *booking.Service, optionID, rideType string) (domain.RideOption, error) {
	optionID = strings.TrimSpace(optionID)
	if optionID != "" {
		opt, err := svc.VerifyOption(optionID)
		if err == nil {
			return opt, nil
		}
		// Stale cache: refresh once then retry by id.
		if _, derr := discoverOptionsWithRoute(nil, svc, "", ""); derr != nil {
			return domain.RideOption{}, err
		}
		return svc.VerifyOption(optionID)
	}
	options := svc.LastOptions()
	if len(options) == 0 {
		if _, err := discoverOptionsWithRoute(nil, svc, "", ""); err != nil {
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
