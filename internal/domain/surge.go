package domain

import "fmt"

// SurgeFareUpdate captures a fare change detected during booking (e.g. surge popup).
type SurgeFareUpdate struct {
	OptionID              string  `json:"option_id"`
	OriginalEstimateCents int     `json:"original_estimate_cents"`
	UpdatedPriceCents     int     `json:"updated_price_cents"`
	SurgeMultiplier       float64 `json:"surge_multiplier"`
	Currency              string  `json:"currency"`
	FareText              string  `json:"fare_text,omitempty"`
}

// SurgeReconfirmationRequired means the user must approve an updated fare before booking continues.
type SurgeReconfirmationRequired struct {
	Update SurgeFareUpdate `json:"update"`
}

func (e *SurgeReconfirmationRequired) Error() string {
	u := e.Update
	return fmt.Sprintf(
		"fare updated from %d to %d %s (surge %.2fx) — re-confirmation required",
		u.OriginalEstimateCents,
		u.UpdatedPriceCents,
		u.Currency,
		u.SurgeMultiplier,
	)
}
