package booking

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/aryaniyaps/agentic-uber/internal/actionlog"
	"github.com/aryaniyaps/agentic-uber/internal/adapters"
	"github.com/aryaniyaps/agentic-uber/internal/debuglog"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

// Service orchestrates booking operations over a marketplace adapter.
type Service struct {
	runID   string
	adapter adapters.MarketplaceAdapter
	logs    actionlog.Store

	mu sync.RWMutex

	routePickupQuery      string
	routeDropoffQuery     string
	routePickupValidated  bool
	routeDropoffValidated bool
	lastOptions       []domain.RideOption
	lastByID          map[string]domain.RideOption
	bookingBy         map[string]domain.Booking
	lastBookingID     string
	surgePending      map[string]SurgeFareUpdate
}

// NewService creates a booking service.
func NewService(adapter adapters.MarketplaceAdapter, logs actionlog.Store) (*Service, error) {
	if adapter == nil {
		return nil, fmt.Errorf("booking: adapter is required")
	}
	if logs == nil {
		return nil, fmt.Errorf("booking: action log store is required")
	}
	return &Service{
		runID:       time.Now().UTC().Format("20060102T150405Z") + "-" + uuid.NewString(),
		adapter:     adapter,
		logs:        logs,
		lastOptions: make([]domain.RideOption, 0),
		lastByID:    make(map[string]domain.RideOption),
		bookingBy:    make(map[string]domain.Booking),
		surgePending: make(map[string]SurgeFareUpdate),
	}, nil
}

// RunID returns this run's action log id.
func (s *Service) RunID() string { return s.runID }

// ActionLogPath returns current run JSONL path.
func (s *Service) ActionLogPath() string { return s.logs.Path() }

// PlatformID returns the active marketplace adapter id.
func (s *Service) PlatformID() string { return s.adapter.PlatformID() }

// ResolveLocation maps free-form input to a location.
func (s *Service) ResolveLocation(ctx context.Context, query string) (domain.Location, error) {
	return s.adapter.ResolveLocation(ctx, query)
}

// ValidatePickup checks that a pickup address exists for the active marketplace.
func (s *Service) ValidatePickup(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("booking: pickup address is required")
	}
	if v, ok := s.adapter.(adapters.RouteLocationCapable); ok {
		return v.ValidatePickup(ctx, address)
	}
	_, err := s.ResolveLocation(ctx, address)
	return err
}

// ValidateDestination checks that a destination address exists for the active marketplace.
func (s *Service) ValidateDestination(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if address == "" {
		return fmt.Errorf("booking: destination address is required")
	}
	if v, ok := s.adapter.(adapters.RouteLocationCapable); ok {
		return v.ValidateDestination(ctx, address)
	}
	_, err := s.ResolveLocation(ctx, address)
	return err
}

// DiscoverOptions fetches ride options and caches them by id.
func (s *Service) DiscoverOptions(ctx context.Context, pickup, dropoff domain.Location, when *time.Time) ([]domain.RideOption, error) {
	// #region agent log
	debuglog.Emit("pre-fix-2", "H6", "internal/booking/service.go:DiscoverOptions", "service discover start", map[string]any{
		"platform_id":      s.adapter.PlatformID(),
		"pickup_address":   pickup.Address,
		"dropoff_address":  dropoff.Address,
		"pickup_latitude":  pickup.Latitude,
		"dropoff_latitude": dropoff.Latitude,
	})
	// #endregion
	_ = s.LogPhase(ctx, "requested", "discover_options", map[string]any{
		"pickup":      pickup.Address,
		"destination": dropoff.Address,
	})
	opts, err := s.adapter.ListOptions(ctx, pickup, dropoff, when)
	if err != nil {
		// #region agent log
		debuglog.Emit("pre-fix-2", "H6", "internal/booking/service.go:DiscoverOptions", "service discover failed", map[string]any{
			"error": err.Error(),
		})
		// #endregion
		_ = s.LogPhase(ctx, "failed", "discover_options", map[string]any{"error": err.Error()})
		return nil, err
	}
	// #region agent log
	debuglog.Emit("pre-fix-2", "H6", "internal/booking/service.go:DiscoverOptions", "service discover adapter options returned", map[string]any{
		"options_count": len(opts),
	})
	// #endregion
	sort.Slice(opts, func(i, j int) bool {
		return opts[i].EstimateCents < opts[j].EstimateCents
	})

	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastOptions = append([]domain.RideOption(nil), opts...)
	for _, opt := range opts {
		s.lastByID[opt.ID] = opt
	}
	_ = s.LogPhase(ctx, "executed", "discover_options", map[string]any{
		"options_count": len(opts),
	})
	return opts, nil
}

// VerifyOption validates and returns an option from recent discoveries.
func (s *Service) VerifyOption(optionID string) (domain.RideOption, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	opt, ok := s.lastByID[optionID]
	if !ok {
		return domain.RideOption{}, fmt.Errorf("booking: unknown option_id %q; call discover_ride_options first", optionID)
	}
	return opt, nil
}

// SurgePending returns a pending surge re-confirmation for an option, if any.
func (s *Service) SurgePending(optionID string) (SurgeFareUpdate, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.surgePending[optionID]
	return u, ok
}

func (s *Service) setSurgePending(update SurgeFareUpdate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.surgePending[update.OptionID] = update
	if opt, ok := s.lastByID[update.OptionID]; ok {
		opt.EstimateCents = update.UpdatedPriceCents
		opt.SurgeMultiplier = update.SurgeMultiplier
		s.lastByID[update.OptionID] = opt
		for i := range s.lastOptions {
			if s.lastOptions[i].ID == update.OptionID {
				s.lastOptions[i] = opt
				break
			}
		}
	}
}

func (s *Service) clearSurgePending(optionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.surgePending, optionID)
}

// ExecuteBooking executes a booking with the adapter.
func (s *Service) ExecuteBooking(ctx context.Context, optionID string) (domain.Booking, error) {
	return s.executeBooking(ctx, optionID, false)
}

// ExecuteBookingAfterSurgeConfirm completes a booking after the user approved an updated surge fare.
func (s *Service) ExecuteBookingAfterSurgeConfirm(ctx context.Context, optionID string) (domain.Booking, error) {
	if _, ok := s.SurgePending(optionID); !ok {
		return domain.Booking{}, fmt.Errorf("booking: no pending surge fare update for option %q", optionID)
	}
	booking, err := s.executeBooking(ctx, optionID, true)
	if err != nil {
		return domain.Booking{}, err
	}
	s.clearSurgePending(optionID)
	return booking, nil
}

func (s *Service) executeBooking(ctx context.Context, optionID string, acceptSurge bool) (domain.Booking, error) {
	opt, err := s.VerifyOption(optionID)
	if err != nil {
		return domain.Booking{}, err
	}
	_ = s.LogPhase(ctx, "requested", "create_booking", map[string]any{
		"option_id":    opt.ID,
		"product":      opt.ProductName,
		"accept_surge": acceptSurge,
	})
	booking, err := s.adapter.CreateBooking(ctx, opt, uuid.NewString(), acceptSurge)
	if err != nil {
		var surge *domain.SurgeReconfirmationRequired
		if errors.As(err, &surge) {
			s.setSurgePending(surge.Update)
			_ = s.LogPhase(ctx, "fare_updated", "create_booking", map[string]any{
				"option_id":               surge.Update.OptionID,
				"original_estimate_cents": surge.Update.OriginalEstimateCents,
				"updated_price_cents":     surge.Update.UpdatedPriceCents,
				"surge_multiplier":        surge.Update.SurgeMultiplier,
			})
			return domain.Booking{}, surge
		}
		_ = s.LogPhase(ctx, "failed", "create_booking", map[string]any{"error": err.Error()})
		return domain.Booking{}, err
	}

	s.mu.Lock()
	s.bookingBy[booking.ID] = booking
	s.lastBookingID = booking.ID
	s.mu.Unlock()
	_ = s.LogPhase(ctx, "executed", "create_booking", map[string]any{
		"booking_id": booking.ID,
		"status":     booking.Status,
		"option_id":  booking.OptionID,
	})
	return booking, nil
}

// ExecuteCancel cancels a ride.
func (s *Service) ExecuteCancel(ctx context.Context, bookingID, reason string) (domain.Booking, error) {
	if bookingID == "" {
		s.mu.RLock()
		bookingID = s.lastBookingID
		s.mu.RUnlock()
		if bookingID == "" {
			return domain.Booking{}, fmt.Errorf("booking: no active booking found; request a ride first")
		}
	}
	_ = s.LogPhase(ctx, "requested", "cancel_booking", map[string]any{
		"booking_id": bookingID,
		"reason":     reason,
	})
	booking, err := s.adapter.CancelBooking(ctx, bookingID, reason)
	if err != nil {
		_ = s.LogPhase(ctx, "failed", "cancel_booking", map[string]any{"error": err.Error()})
		return domain.Booking{}, err
	}
	s.mu.Lock()
	s.bookingBy[bookingID] = booking
	s.lastBookingID = bookingID
	s.mu.Unlock()
	_ = s.LogPhase(ctx, "executed", "cancel_booking", map[string]any{
		"booking_id": booking.ID,
		"status":     booking.Status,
	})
	return booking, nil
}

// GetTripStatus fetches current booking status.
func (s *Service) GetTripStatus(ctx context.Context, bookingID string) (domain.Booking, error) {
	if bookingID == "" {
		s.mu.RLock()
		bookingID = s.lastBookingID
		s.mu.RUnlock()
		if bookingID == "" {
			return domain.Booking{}, fmt.Errorf("booking: no active booking found; request a ride first")
		}
	}
	return s.adapter.GetBooking(ctx, bookingID)
}

// LogPhase appends one action log phase event.
func (s *Service) LogPhase(ctx context.Context, phase, action string, details map[string]any) error {
	entry := domain.ActionEntry{
		RunID:   s.runID,
		Phase:   phase,
		Action:  action,
		Details: details,
	}
	if details != nil {
		if sid, ok := details["session_id"].(string); ok && strings.TrimSpace(sid) != "" {
			entry.SessionID = sid
		}
		if iid, ok := details["invocation_id"].(string); ok && strings.TrimSpace(iid) != "" {
			entry.InvocationID = iid
		}
	}
	return s.logs.Append(ctx, entry)
}

// GetActionLog returns all recorded action entries.
func (s *Service) GetActionLog(ctx context.Context) ([]domain.ActionEntry, error) {
	return s.logs.ReadAll(ctx)
}

// SetRoutePickup stores default pickup query used by route-based tools.
func (s *Service) SetRoutePickup(query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routePickupQuery = strings.TrimSpace(query)
	if s.routePickupQuery == "" {
		s.routePickupValidated = false
	}
}

// SetRouteDropoff stores default destination query used by route-based tools.
func (s *Service) SetRouteDropoff(query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routeDropoffQuery = strings.TrimSpace(query)
	if s.routeDropoffQuery == "" {
		s.routeDropoffValidated = false
	}
}

// SetValidatedRoutePickup stores a geocoded pickup and marks it validated.
func (s *Service) SetValidatedRoutePickup(query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routePickupQuery = strings.TrimSpace(query)
	s.routePickupValidated = s.routePickupQuery != ""
}

// SetValidatedRouteDropoff stores a geocoded destination and marks it validated.
func (s *Service) SetValidatedRouteDropoff(query string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routeDropoffQuery = strings.TrimSpace(query)
	s.routeDropoffValidated = s.routeDropoffQuery != ""
}

// ClearRouteValidation clears validated flags (queries may remain).
func (s *Service) ClearRouteValidation() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routePickupValidated = false
	s.routeDropoffValidated = false
}

// RouteValidated reports whether pickup and destination were validated via set_pickup / set_destination (or set_route).
func (s *Service) RouteValidated() (pickupOK, dropoffOK bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.routePickupValidated, s.routeDropoffValidated
}

// RouteQueries returns current pickup and destination defaults.
func (s *Service) RouteQueries() (pickup string, dropoff string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.routePickupQuery, s.routeDropoffQuery
}

// LastOptions returns the latest discovered options snapshot.
func (s *Service) LastOptions() []domain.RideOption {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.RideOption(nil), s.lastOptions...)
}

// LastBookingID returns most recent booking id.
func (s *Service) LastBookingID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastBookingID
}

// AuthStatus reports adapter auth readiness when supported.
func (s *Service) AuthStatus(ctx context.Context) (adapters.AuthStatus, error) {
	if capable, ok := s.adapter.(adapters.AuthCapable); ok {
		return capable.AuthStatus(ctx)
	}
	return adapters.AuthStatus{
		Authenticated: true,
		Marketplace:   s.adapter.PlatformID(),
		Message:       "Authentication status is not exposed by this adapter.",
	}, nil
}

// Logout clears adapter auth state when supported.
func (s *Service) Logout(ctx context.Context) error {
	if capable, ok := s.adapter.(adapters.AuthCapable); ok {
		return capable.Logout(ctx)
	}
	return fmt.Errorf("booking: logout is not supported for marketplace %q", s.adapter.PlatformID())
}

// Login starts browser auth flow when supported and returns latest auth status.
func (s *Service) Login(ctx context.Context) (adapters.AuthStatus, error) {
	status, err := s.AuthStatus(ctx)
	if err != nil {
		return adapters.AuthStatus{}, err
	}
	if status.Authenticated {
		return status, nil
	}
	if boot, ok := s.adapter.(adapters.AuthBootstrapCapable); ok {
		if err := boot.BootstrapAuth(ctx); err != nil {
			return adapters.AuthStatus{}, err
		}
	}
	return s.AuthStatus(ctx)
}

// ImportCookies completes Windows browser handoff auth when supported.
func (s *Service) ImportCookies(ctx context.Context, cookiesJSON string) (adapters.AuthStatus, error) {
	if capable, ok := s.adapter.(adapters.AuthImportCookiesCapable); ok {
		if err := capable.ImportCookies(ctx, cookiesJSON); err != nil {
			return adapters.AuthStatus{}, err
		}
		return s.AuthStatus(ctx)
	}
	return adapters.AuthStatus{}, fmt.Errorf("booking: import_cookies is not supported for marketplace %q", s.adapter.PlatformID())
}

// GetRideHistory returns historical rides when supported.
func (s *Service) GetRideHistory(ctx context.Context, limit int) ([]domain.RideHistoryEntry, error) {
	if capable, ok := s.adapter.(adapters.RideHistoryCapable); ok {
		return capable.GetRideHistory(ctx, limit)
	}
	return nil, fmt.Errorf("booking: ride history is not supported for marketplace %q", s.adapter.PlatformID())
}
