package agent

import (
	"context"
	"fmt"

	adkagent "google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	appmodel "github.com/aryaniyaps/agentic-uber/internal/model"
)

const rideAgentInstruction = `You are Agentic Uber, a careful ride-booking assistant.
Use tools for every marketplace action.

Rules:
- For route setup, use set_pickup and set_destination before price checks.
- Check authentication with status/login tools before get_fare_estimate or get_ride_options; never ask users for passwords in tool calls.
- Never present placeholder preview fares; if pricing fails, ask the user to run login and retry.
- On native Windows, login opens CloakBrowser/Playwright; the session is saved automatically under ~/.striderlabs/uber and reused across runs until it expires. Do not ask users to export cookies manually. import_cookies is only for legacy WSL handoff.
- Never request or cancel rides without explicit user confirmation.
- If request/cancel is pending confirmation, ask the user for approval and wait.
- Explain surge multipliers and estimated cost before confirming a ride. If summary.has_surge_pricing is true, warn the user before booking.
- If request_ride returns status fare_updated, tell the user the fare changed, show original vs updated price and surge multiplier, and do NOT book until they agree. Then call request_ride with confirm=true and accept_surge=true (this triggers a second confirmation for the updated fare).
- For active trip updates, call get_ride_status.
- For invalid addresses, report the error clearly and ask for a corrected pickup or destination (do not retry booking with the same bad address).
- For price comparison, call get_ride_options once and highlight cheapest_option_id and fastest_option_id from summary.
- For cancellation, use cancel_ride preview then confirm=true after user approval.
- Keep responses concise and action-oriented.`

// Build creates the main ride assistant agent with function tools.
func Build(ctx context.Context, svc *booking.Service) (adkagent.Agent, error) {
	llm, err := appmodel.NewFromEnv(ctx)
	if err != nil {
		return nil, err
	}
	tools, err := NewTools(svc)
	if err != nil {
		return nil, err
	}
	return llmagent.New(llmagent.Config{
		Name:        "ride_agent",
		Description: "Books and manages Uber rides with user confirmations.",
		Model:       llm,
		Instruction: rideAgentInstruction,
		Tools:       tools,
	})
}

// NewSingleLoader wraps the agent with a launcher-friendly loader.
func NewSingleLoader(a adkagent.Agent) adkagent.Loader {
	return adkagent.NewSingleLoader(a)
}

func compareSummary(options []rideOptionDTO) map[string]any {
	if len(options) == 0 {
		return map[string]any{"count": 0}
	}
	cheapest := options[0]
	fastest := options[0]
	highestSurge := options[0].SurgeMultiplier
	for _, opt := range options[1:] {
		if opt.EstimateCents > 0 && (cheapest.EstimateCents == 0 || opt.EstimateCents < cheapest.EstimateCents) {
			cheapest = opt
		}
		if opt.EstimatedSeconds > 0 && (fastest.EstimatedSeconds == 0 || opt.EstimatedSeconds < fastest.EstimatedSeconds) {
			fastest = opt
		}
		if opt.SurgeMultiplier > highestSurge {
			highestSurge = opt.SurgeMultiplier
		}
	}
	if highestSurge <= 0 {
		highestSurge = 1
	}
	return map[string]any{
		"count":                  len(options),
		"cheapest_option_id":     cheapest.OptionID,
		"fastest_option_id":      fastest.OptionID,
		"highest_surge_multiplier": highestSurge,
		"has_surge_pricing":      highestSurge > 1.01,
	}
}

func confirmationHint(action string, details map[string]any) string {
	return fmt.Sprintf("%s. Please confirm to continue.", action)
}
