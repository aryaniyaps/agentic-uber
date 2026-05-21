package adapters

import (
	"context"
	"encoding/base64"
	"path/filepath"
	"testing"

	"github.com/aryaniyaps/agentic-uber/internal/auth"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

type fakeBrowserRuntime struct {
	listResult      browserRuntimeResult
	bookingResult   browserRuntimeResult
	statusResult    browserRuntimeResult
	cancelResult    browserRuntimeResult
	bootstrapResult browserRuntimeResult
	err             error
}

func (f fakeBrowserRuntime) Bootstrap(context.Context, *auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	return f.bootstrapResult, f.err
}
func (f fakeBrowserRuntime) ValidatePickup(context.Context, string) error { return f.err }
func (f fakeBrowserRuntime) ValidateDestination(context.Context, string) error {
	return f.err
}
func (f fakeBrowserRuntime) ListOptions(context.Context, string, string, auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	return f.listResult, f.err
}
func (f fakeBrowserRuntime) CreateBooking(context.Context, string, auth.BrowserSessionArtifacts, bool) (browserRuntimeResult, error) {
	return f.bookingResult, f.err
}
func (f fakeBrowserRuntime) GetBooking(context.Context, string, auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	return f.statusResult, f.err
}
func (f fakeBrowserRuntime) CancelBooking(context.Context, string, string, auth.BrowserSessionArtifacts) (browserRuntimeResult, error) {
	return f.cancelResult, f.err
}

func TestUberBrowserAdapter_ListOptions(t *testing.T) {
	t.Parallel()

	store := mustBrowserStore(t)
	if err := store.Save(auth.BrowserSession{
		SchemaVersion: auth.BrowserSessionSchemaVersion,
		Artifacts:     auth.BrowserSessionArtifacts{Cookies: []map[string]any{{"name": "sid", "value": "x"}}},
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	rt := fakeBrowserRuntime{
		listResult: browserRuntimeResult{
			Options: []browserRuntimeOption{
				{
					ID:            "opt_1",
					ProductName:   "UberX",
					Currency:      "USD",
					EstimateCents: 1550,
					ETASeconds:    180,
					Surge:         1.2,
				},
			},
		},
	}
	adapter, err := NewUberBrowserAdapter(rt, store, nil)
	if err != nil {
		t.Fatalf("NewUberBrowserAdapter: %v", err)
	}

	opts, err := adapter.ListOptions(context.Background(), domain.Location{Address: "A"}, domain.Location{Address: "B"}, nil)
	if err != nil {
		t.Fatalf("ListOptions() error = %v", err)
	}
	if len(opts) != 1 {
		t.Fatalf("len(opts) = %d, want 1", len(opts))
	}
	if opts[0].ID != "opt_1" {
		t.Fatalf("opts[0].ID = %q, want %q", opts[0].ID, "opt_1")
	}
}

func TestUberBrowserAdapter_CreateBooking(t *testing.T) {
	t.Parallel()

	store := mustBrowserStore(t)
	if err := store.Save(auth.BrowserSession{
		SchemaVersion: auth.BrowserSessionSchemaVersion,
		Artifacts:     auth.BrowserSessionArtifacts{Cookies: []map[string]any{{"name": "sid", "value": "x"}}},
	}); err != nil {
		t.Fatalf("save session: %v", err)
	}
	rt := fakeBrowserRuntime{
		bookingResult: browserRuntimeResult{
			Booking: &browserRuntimeBooking{
				ID:         "booking_1",
				Status:     "accepted",
				OptionID:   "opt_1",
				Currency:   "USD",
				PriceCents: 1800,
			},
		},
	}
	adapter, err := NewUberBrowserAdapter(rt, store, nil)
	if err != nil {
		t.Fatalf("NewUberBrowserAdapter: %v", err)
	}

	booking, err := adapter.CreateBooking(context.Background(), domain.RideOption{ID: "opt_1", Currency: "USD", EstimateCents: 1700}, "", false)
	if err != nil {
		t.Fatalf("CreateBooking() error = %v", err)
	}
	if booking.ID != "booking_1" {
		t.Fatalf("booking.ID = %q, want %q", booking.ID, "booking_1")
	}
}

func mustBrowserStore(t *testing.T) *auth.BrowserSessionStore {
	t.Helper()
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	store, err := auth.NewBrowserSessionStore(
		filepath.Join(t.TempDir(), "uber_browser_session.enc"),
		key,
	)
	if err != nil {
		t.Fatalf("NewBrowserSessionStore: %v", err)
	}
	return store
}
