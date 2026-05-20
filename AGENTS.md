# Agentic Uber — Agent Instructions

See [README.md](README.md) for full setup and usage.

## Cursor Cloud specific instructions

### Quick reference

| Action | Command |
|--------|---------|
| Build | `make build` |
| Test | `go test ./...` |
| Lint / format | `gofmt -l ./cmd ./internal ./scripts` / `go vet ./...` |
| Run (console) | `MARKETPLACE=deeplink ./bin/agentic-uber console` |
| Run (web UI) | `MARKETPLACE=deeplink ./bin/agentic-uber web -port 8080 webui api` |
| Doctor | `./bin/agentic-uber doctor` |

### Browser automation

- **CloakBrowser required:** Uber browser flows must use Patchright's bundled CloakBrowser, not stock Chromium/Chrome. Install and build it with `cd mcp/uber-server && npm ci && npx patchright install chromium && npm run build`.
- **Executable path:** Leave `PLAYWRIGHT_MCP_EXECUTABLE_PATH` unset unless it points to the Patchright CloakBrowser path from `node -e 'const { chromium } = require("patchright"); console.log(chromium.executablePath())'`.

### Gotchas

- **Env var leakage in tests:** Injected secrets (e.g. `LLM_MODEL`, `LLM_BASE_URL`, `MARKETPLACE`) leak into unit tests that use `t.Setenv` but don't clear every relevant variable. Run tests with a clean env to avoid false failures: `env -i HOME="$HOME" PATH="$PATH" GOPATH="$GOPATH" GOROOT="$(go env GOROOT)" GOTOOLCHAIN="$(go env GOTOOLCHAIN)" go test ./...`
- **ADK web UI port:** The Go ADK `web` launcher defaults to port `8080` (unlike the Python CLI which defaults to `8000`). The pre-compiled web UI JS bundle also assumes `8080`. Use the default or pass `-port 8080` explicitly. The `web` subcommand requires sublaunchers: e.g. `web webui api`.
- **MARKETPLACE=deeplink fallback:** When Uber OAuth tokens or browser sessions are unavailable, use `MARKETPLACE=deeplink` to run the agent with the deeplink adapter (generates Uber deep links instead of calling the Uber REST API). No OAuth token or browser session required.
- **Go 1.25.0 required:** The `go.mod` specifies `go 1.25.0`. The VM has this version pre-installed.
