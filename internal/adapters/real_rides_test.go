package adapters

import (
	"testing"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

func TestIsMockOptionID(t *testing.T) {
	cases := map[string]bool{
		"uber-web-4":           false,
		"uber-deeplink-default": true,
		"bu_opt_1_123":         true,
		"preview-1":            true,
		"":                     true,
	}
	for id, want := range cases {
		if got := IsMockOptionID(id); got != want {
			t.Fatalf("IsMockOptionID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestValidateRealRideOptionsRejectsPlaceholder(t *testing.T) {
	err := ValidateRealRideOptions([]domain.RideOption{
		{ID: "uber-deeplink-default", ProductName: "Uber App (delegated)", EstimateCents: 0},
	})
	if err == nil {
		t.Fatal("expected error for deeplink option")
	}
}

func TestValidateRealRideOptionsAcceptsScraped(t *testing.T) {
	err := ValidateRealRideOptions([]domain.RideOption{
		{ID: "uber-web-1", ProductName: "UberX", EstimateCents: 4000},
	})
	if err != nil {
		t.Fatalf("ValidateRealRideOptions() error = %v", err)
	}
}

func TestValidateRealBookingResultRejectsPreview(t *testing.T) {
	if err := ValidateRealBookingResult("preview_only", ""); err == nil {
		t.Fatal("expected error")
	}
}
