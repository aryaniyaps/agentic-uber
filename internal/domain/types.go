package domain

import "time"

// Location is a normalized location used by marketplace adapters.
type Location struct {
	Address   string  `json:"address"`
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
}

// RideOption represents one candidate ride product/estimate.
type RideOption struct {
	ID              string    `json:"id"`
	ProductName     string    `json:"product_name"`
	Currency        string    `json:"currency"`
	EstimateCents   int       `json:"estimate_cents"`
	SurgeMultiplier float64   `json:"surge_multiplier,omitempty"`
	ETASeconds      int       `json:"eta_seconds,omitempty"`
	Pickup          Location  `json:"pickup"`
	Dropoff         Location  `json:"dropoff"`
	RequestedAt     time.Time `json:"requested_at"`
}

// Booking stores a created ride request.
type Booking struct {
	ID           string    `json:"id"`
	Status       string    `json:"status"`
	Provider     string    `json:"provider"`
	OptionID     string    `json:"option_id"`
	Currency     string    `json:"currency,omitempty"`
	PriceCents   int       `json:"price_cents,omitempty"`
	DeepLinkURL  string    `json:"deep_link_url,omitempty"`
	LastUpdated  time.Time `json:"last_updated"`
	CancelReason string    `json:"cancel_reason,omitempty"`
}

// ActionEntry is one JSONL line in the run action log.
// Phases: requested, verified, executed, failed, denied, fare_updated.
type ActionEntry struct {
	RunID        string         `json:"run_id"`
	SessionID    string         `json:"session_id,omitempty"`
	InvocationID string         `json:"invocation_id,omitempty"`
	Timestamp    time.Time      `json:"timestamp"`
	Phase        string         `json:"phase"`
	Action       string         `json:"action"`
	Details      map[string]any `json:"details,omitempty"`
}

// RideHistoryEntry represents one historical ride.
type RideHistoryEntry struct {
	RequestID   string `json:"request_id,omitempty"`
	Date        string `json:"date,omitempty"`
	Pickup      string `json:"pickup,omitempty"`
	Destination string `json:"destination,omitempty"`
	RideType    string `json:"ride_type,omitempty"`
	Status      string `json:"status,omitempty"`
	Currency    string `json:"currency,omitempty"`
	PriceCents  int    `json:"price_cents,omitempty"`
}
