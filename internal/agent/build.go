package agent

import (
	"context"
	"fmt"
	"strings"

	adkagent "google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	appmodel "github.com/aryaniyaps/agentic-uber/internal/model"
)

const rideAgentInstruction = `You are Agentic Uber, a careful ride-booking assistant.
Use tools for every marketplace action.

Booking flow (strict order):
1. status — check authentication; login if needed.
2. Validate locations on m.uber.com BEFORE fares (requires login):
   - Call set_pickup({"pickup":"<full address>"}) — types into Uber and checks autocomplete. If the tool errors, tell the user that place was not found and ask for a clearer address. Do not continue.
   - Call set_destination({"destination":"<full address>"}) for the dropoff. Same rule on errors.
   - Alternatively set_route({"pickup":"...","destination":"..."}) only when the user gave both places at once (validates both on Uber).
   - Never call get_ride_options with pickup/destination arguments. Never skip set_pickup/set_destination.
3. get_ride_options — only after both locations validated; show prices and note estimate_cents for the chosen option.
4. Before request_ride (required — do this in chat first, not only in the tool call):
   - Tell the user the exact ride type/product name (e.g. "Bike Saver", "Uber Go AC") and the formatted price from get_ride_options for that option_id.
   - Include pickup and destination in the same message when helpful.
   - Example: "I will book Bike Saver from Kotturpuram to Phoenix Marketcity Velachery for ₹75.00."
   - Do NOT call request_ride until both ride type and price are stated clearly in your reply.
5. request_ride(option_id) — ADK then shows Confirm/Reject. Only say the ride is booked if status is "booked". If manual_action_required, tell the user to finish in the Uber browser window.

Rules:
- Real m.uber.com fares only (MARKETPLACE=uber-browser).
- After get_ride_options, call request_ride when the user chose a product or asked for cheapest — but always state ride type + price in chat immediately before the tool call.
- If request_ride returns fare_updated, tell the user the same ride type, the old price, and the new price; wait for agreement in chat, then state ride type + new price again before calling request_ride with accept_surge=true.
- Keep responses concise.`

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
		BeforeToolCallbacks: []llmagent.BeforeToolCallback{
			beforeToolFillRouteArgs,
			beforeToolRequireValidatedRoute(svc),
		},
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
		"count":                    len(options),
		"cheapest_option_id":       cheapest.OptionID,
		"fastest_option_id":        fastest.OptionID,
		"highest_surge_multiplier": highestSurge,
		"has_surge_pricing":        highestSurge > 1.01,
	}
}

func formatMoney(cents int, currency string) string {
	if cents <= 0 {
		return "estimated fare unavailable"
	}
	cur := strings.TrimSpace(currency)
	if cur == "" {
		cur = "USD"
	}
	switch cur {
	case "INR":
		return fmt.Sprintf("₹%.2f", float64(cents)/100)
	case "EUR":
		return fmt.Sprintf("€%.2f", float64(cents)/100)
	case "GBP":
		return fmt.Sprintf("£%.2f", float64(cents)/100)
	default:
		return fmt.Sprintf("$%.2f", float64(cents)/100)
	}
}
