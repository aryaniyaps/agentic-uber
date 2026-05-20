package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	adkagent "google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	adktool "google.golang.org/adk/tool"
	"google.golang.org/adk/tool/mcptoolset"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
	appmodel "github.com/aryaniyaps/agentic-uber/internal/model"
)

const rideAgentInstruction = `You are Agentic Uber, a careful ride-booking assistant.
Use tools for every marketplace action.

Rules:
- For route setup, use set_pickup and set_destination before price checks.
- Check authentication with status/login tools; never ask users for passwords in tool calls.
- Never request or cancel rides without explicit user confirmation.
- If request/cancel is pending confirmation, ask the user for approval and wait.
- Explain surge multipliers and estimated cost before confirming a ride.
- For active trip updates, call get_ride_status.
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
	toolsets, err := maybePlaywrightToolsets()
	if err != nil {
		return nil, err
	}
	return llmagent.New(llmagent.Config{
		Name:        "ride_agent",
		Description: "Books and manages Uber rides with user confirmations.",
		Model:       llm,
		Instruction: rideAgentInstruction,
		Tools:       tools,
		Toolsets:    toolsets,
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
	for _, opt := range options[1:] {
		if opt.EstimateCents < cheapest.EstimateCents {
			cheapest = opt
		}
		if opt.EstimatedSeconds > 0 && (fastest.EstimatedSeconds == 0 || opt.EstimatedSeconds < fastest.EstimatedSeconds) {
			fastest = opt
		}
	}
	return map[string]any{
		"count":              len(options),
		"cheapest_option_id": cheapest.OptionID,
		"fastest_option_id":  fastest.OptionID,
	}
}

func confirmationHint(action string, details map[string]any) string {
	return fmt.Sprintf("%s. Please confirm to continue.", action)
}

func maybePlaywrightToolsets() ([]adktool.Toolset, error) {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("MARKETPLACE")), "uber-browser") {
		return nil, nil
	}
	runtime := strings.TrimSpace(strings.ToLower(os.Getenv("UBER_BROWSER_RUNTIME")))
	if runtime == "" {
		runtime = "playwright-mcp"
	}
	if runtime != "playwright-mcp" && runtime != "playwright" {
		return nil, nil
	}
	command := strings.TrimSpace(os.Getenv("PLAYWRIGHT_MCP_COMMAND"))
	if command == "" {
		command = "node"
	}
	args := strings.Fields(strings.TrimSpace(os.Getenv("PLAYWRIGHT_MCP_ARGS")))
	if len(args) == 0 {
		args = []string{"./mcp/uber-server/dist/index.js"}
	}
	cmd := exec.Command(command, args...)
	cmd.Env = os.Environ()
	if executable := strings.TrimSpace(os.Getenv("PLAYWRIGHT_MCP_EXECUTABLE_PATH")); executable != "" {
		cmd.Env = append(cmd.Env, "PLAYWRIGHT_MCP_EXECUTABLE_PATH="+executable)
	}

	toolset, err := mcptoolset.New(mcptoolset.Config{
		Transport: &mcp.CommandTransport{Command: cmd},
	})
	if err != nil {
		return nil, fmt.Errorf("agent: create playwright mcp toolset: %w", err)
	}
	return []adktool.Toolset{toolset}, nil
}
