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
- Resolve user locations first, then discover ride options.
- Never book or cancel without explicit user confirmation.
- If booking is pending confirmation, ask the user for approval and wait.
- Explain surge multipliers and estimated cost before booking.
- For status checks, call get_trip_status.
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
	cmd := playwrightMCPCommand(envBool("UBER_BROWSER_HEADLESS", false))
	toolset, err := mcptoolset.New(mcptoolset.Config{
		Transport: &mcp.CommandTransport{
			Command: cmd,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("agent: create playwright mcp toolset: %w", err)
	}
	return []adktool.Toolset{toolset}, nil
}

func envBool(key string, fallback bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch raw {
	case "1", "true", "yes", "y", "on":
		return true
	case "0", "false", "no", "n", "off":
		return false
	default:
		return fallback
	}
}

func playwrightMCPCommand(headless bool) *exec.Cmd {
	args := []string{"@playwright/mcp@latest", "--isolated"}
	if headless {
		args = append(args, "--headless")
	}
	if browser := strings.TrimSpace(os.Getenv("UBER_BROWSER_MCP_BROWSER")); browser != "" {
		args = append(args, "--browser", browser)
	}
	executable := strings.TrimSpace(os.Getenv("UBER_BROWSER_MCP_EXECUTABLE_PATH"))
	if executable == "" {
		if fallback, err := exec.LookPath("chromium"); err == nil {
			executable = fallback
		}
	}
	if executable != "" {
		args = append(args, "--executable-path", executable)
	}
	return exec.Command("npx", args...)
}
