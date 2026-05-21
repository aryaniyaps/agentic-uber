# Cursor IDE config (not the ADK runtime)

| File | Purpose |
|------|---------|
| `mcp.json` | Optional MCP servers for **Cursor chat** (e.g. adk-docs, manual uber MCP debugging) |
| `rules/`, `skills/` | Agent instructions while editing this repo |

Running `./bin/agentic-uber console` or `web` does **not** read `mcp.json`.

The ride agent loads Uber automation via `.env`:

- `PLAYWRIGHT_MCP_COMMAND=node`
- `PLAYWRIGHT_MCP_ARGS=./mcp/uber-server/dist/index.js`

Go spawns that process from `internal/adapters/uber_playwright_runtime.go` and calls MCP tools (`status`, `login`, `get_ride_options`, …) over stdio. Verify with:

```bash
go run ./cmd/agentic-uber doctor
# look for playwright_mcp_connect_ok: true
```
