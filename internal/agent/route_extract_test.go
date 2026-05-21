package agent

import "testing"

func TestExtractPickupDestination(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text    string
		pickup  string
		dropoff string
		ok      bool
	}{
		{
			text:    "book me the cheapest ride from kotturpuram to pheonix marketcity velachery",
			pickup:  "kotturpuram",
			dropoff: "pheonix marketcity velachery",
			ok:      true,
		},
		{
			text:    "Kotturpuram to Phoenix Marketcity, Velachery",
			pickup:  "Kotturpuram",
			dropoff: "Phoenix Marketcity, Velachery",
			ok:      true,
		},
		{text: "hello", ok: false},
	}
	for _, tc := range tests {
		p, d, ok := extractPickupDestination(tc.text)
		if ok != tc.ok {
			t.Fatalf("extractPickupDestination(%q) ok=%v want %v", tc.text, ok, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if p != tc.pickup || d != tc.dropoff {
			t.Fatalf("extractPickupDestination(%q) = (%q, %q) want (%q, %q)", tc.text, p, d, tc.pickup, tc.dropoff)
		}
	}
}

func TestEnrichRouteFromUserTextSetRoute(t *testing.T) {
	out := enrichRouteFromUserText(
		"from Kotturpuram to Phoenix Marketcity",
		"set_route",
		map[string]any{},
	)
	if out["pickup"] != "Kotturpuram" || out["destination"] != "Phoenix Marketcity" {
		t.Fatalf("enriched = %#v", out)
	}
}
