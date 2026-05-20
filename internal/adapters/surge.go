package adapters

import (
	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

func surgeReconfirmationFromMap(optionID string, payload map[string]any) *domain.SurgeReconfirmationRequired {
	original := intCoalesce(
		intFromAny(payload["original_estimate_cents"]),
		intFromAny(payload["previous_estimate_cents"]),
	)
	updated := intCoalesce(
		intFromAny(payload["updated_price_cents"]),
		intFromAny(payload["price_cents"]),
	)
	return &domain.SurgeReconfirmationRequired{
		Update: domain.SurgeFareUpdate{
			OptionID:              defaultIfEmpty(stringFromAny(payload["option_id"]), optionID),
			OriginalEstimateCents: original,
			UpdatedPriceCents:     updated,
			SurgeMultiplier:       floatFromAny(payload["surge_multiplier"]),
			Currency:              defaultIfEmpty(stringFromAny(payload["currency"]), "INR"),
			FareText:              stringFromAny(payload["updated_fare_text"]),
		},
	}
}
