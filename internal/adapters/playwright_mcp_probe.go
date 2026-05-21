package adapters

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

// ProbePlaywrightMCPFromEnv starts the Uber MCP server configured in .env, calls its
// status tool, and closes the session. Used by doctor to verify the runtime path —
// not Cursor's .cursor/mcp.json.
func ProbePlaywrightMCPFromEnv(ctx context.Context) error {
	command := envOr("PLAYWRIGHT_MCP_COMMAND", "node")
	args := strings.Fields(envOr("PLAYWRIGHT_MCP_ARGS", "./mcp/uber-server/dist/index.js"))
	if len(args) == 0 {
		return fmt.Errorf("uber-browser: PLAYWRIGHT_MCP_ARGS is empty")
	}
	script := args[len(args)-1]
	if _, err := os.Stat(script); err != nil {
		return fmt.Errorf("uber-browser: MCP entry %q not found (run: cd mcp/uber-server && npm ci && npm run build): %w", script, err)
	}

	timeoutMS := envInt("UBER_BROWSER_TIMEOUT_MS", 90000)
	if timeoutMS <= 0 {
		timeoutMS = 90000
	}
	client, err := newPlaywrightMCPClient(playwrightMCPConfig{
		Command: command,
		Args:    args,
		Timeout: time.Duration(timeoutMS) * time.Millisecond,
		Env: map[string]string{
			"PLAYWRIGHT_MCP_EXECUTABLE_PATH": strings.TrimSpace(os.Getenv("PLAYWRIGHT_MCP_EXECUTABLE_PATH")),
		},
	})
	if err != nil {
		return err
	}

	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := client.callToolMap(probeCtx, "status", map[string]any{}); err != nil {
		return fmt.Errorf("uber-browser: MCP status probe failed: %w", err)
	}
	return nil
}
