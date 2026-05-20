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

### Gotchas

- **Env var leakage in tests:** Injected secrets (e.g. `LLM_MODEL`, `LLM_BASE_URL`, `MARKETPLACE`) leak into unit tests that use `t.Setenv` but don't clear every relevant variable. Run tests with a clean env to avoid false failures: `env -i HOME="$HOME" PATH="$PATH" GOPATH="$GOPATH" GOROOT="$(go env GOROOT)" GOTOOLCHAIN="$(go env GOTOOLCHAIN)" go test ./...`
- **ADK web UI port:** The pre-compiled ADK web UI JS bundle defaults to connecting to the API on port `8080`. Use `-port 8080` (or the matching `webui_address` flag) when running `web` to avoid CORS/connection issues. The `web` subcommand also requires sublaunchers: `webui api`.
- **MARKETPLACE=deeplink fallback:** When Uber OAuth tokens or browser sessions are unavailable, use `MARKETPLACE=deeplink` to run the agent with the deeplink adapter (generates Uber deep links instead of calling the Uber REST API). No OAuth token or browser session required.
- **Go 1.25.0 required:** The `go.mod` specifies `go 1.25.0`. The VM has this version pre-installed.
