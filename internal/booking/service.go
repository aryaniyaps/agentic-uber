package booking

import (
	"context"
	"fmt"
	"sort"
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

	mu        sync.RWMutex
	lastByID  map[string]domain.RideOption
	bookingBy map[string]domain.Booking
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
		runID:     time.Now().UTC().Format("20060102T150405Z") + "-" + uuid.NewString(),
		adapter:   adapter,
		logs:      logs,
		lastByID:  make(map[string]domain.RideOption),
		bookingBy: make(map[string]domain.Booking),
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
	opts, err := s.adapter.ListOptions(ctx, pickup, dropoff, when)
	if err != nil {
		// #region agent log
		debuglog.Emit("pre-fix-2", "H6", "internal/booking/service.go:DiscoverOptions", "service discover failed", map[string]any{
			"error": err.Error(),
		})
		// #endregion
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
	for _, opt := range opts {
		s.lastByID[opt.ID] = opt
	}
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

// ExecuteBooking executes a booking with the adapter.
func (s *Service) ExecuteBooking(ctx context.Context, optionID string) (domain.Booking, error) {
	opt, err := s.VerifyOption(optionID)
	if err != nil {
		return domain.Booking{}, err
	}
	booking, err := s.adapter.CreateBooking(ctx, opt, uuid.NewString())
	if err != nil {
		return domain.Booking{}, err
	}

	s.mu.Lock()
	s.bookingBy[booking.ID] = booking
	s.mu.Unlock()
	return booking, nil
}

// ExecuteCancel cancels a ride.
func (s *Service) ExecuteCancel(ctx context.Context, bookingID, reason string) (domain.Booking, error) {
	booking, err := s.adapter.CancelBooking(ctx, bookingID, reason)
	if err != nil {
		return domain.Booking{}, err
	}
	s.mu.Lock()
	s.bookingBy[bookingID] = booking
	s.mu.Unlock()
	return booking, nil
}

// GetTripStatus fetches current booking status.
func (s *Service) GetTripStatus(ctx context.Context, bookingID string) (domain.Booking, error) {
	return s.adapter.GetBooking(ctx, bookingID)
}

// LogPhase appends one action log phase event.
func (s *Service) LogPhase(ctx context.Context, phase, action string, details map[string]any) error {
	return s.logs.Append(ctx, domain.ActionEntry{
		RunID:   s.runID,
		Phase:   phase,
		Action:  action,
		Details: details,
	})
}

// GetActionLog returns all recorded action entries.
func (s *Service) GetActionLog(ctx context.Context) ([]domain.ActionEntry, error) {
	return s.logs.ReadAll(ctx)
}
