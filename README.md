# Agentic Uber

Go ADK console agent for Uber ride booking (sandbox-first), with swappable `MarketplaceAdapter`, tool confirmation gates, and action logging.

## LLM backends

Set `LLM_PROVIDER` in `.env` (see [`.env.example`](.env.example)):

| Provider | Use case | Key env vars |
|----------|----------|--------------|
| `opencode` (default) | [OpenCode Go](https://opencode.ai/docs/go/) | `OPENCODE_GO_API_KEY`, `LLM_MODEL=deepseek-v4-pro` |
| `openai` | OpenAI API | `OPENAI_API_KEY`, `LLM_MODEL=gpt-4o-mini` |
| `gemini` | Google AI / Gemini | `GOOGLE_API_KEY`, `LLM_MODEL=gemini-2.5-flash` |

Implementation: [`internal/model`](internal/model/factory.go) — `model.NewFromEnv(ctx)` returns ADK `model.LLM`.

```bash
cp .env.example .env
# edit LLM_PROVIDER and the matching API key
go test ./internal/model/...
```

Run the ADK console launcher:

```bash
make run
# or:
go run ./cmd/agentic-uber console
```

OAuth and environment health checks:

```bash
go run ./cmd/agentic-uber auth
go run ./cmd/agentic-uber browser-auth
go run ./cmd/agentic-uber doctor
go run ./cmd/agentic-uber web
```

Tool-auth safety boundary:
- ADK `login` tool does not accept credentials.
- For `MARKETPLACE=uber-browser`, authenticate with `go run ./cmd/agentic-uber browser-auth`.
- For `MARKETPLACE=uber`, authenticate with `go run ./cmd/agentic-uber auth`.
- Passwords must never be passed through tool calls.

`auth` and `console` automatically host the local OAuth callback endpoint at `http://127.0.0.1:8765/callback` (or your configured `UBER_REDIRECT_URI`) while running.

Quick provider switches:

```bash
# OpenCode Go (default)
LLM_PROVIDER=opencode OPENCODE_GO_API_KEY=... go run ./cmd/agentic-uber console

# OpenAI
LLM_PROVIDER=openai OPENAI_API_KEY=... go run ./cmd/agentic-uber console

# Gemini
LLM_PROVIDER=gemini GOOGLE_API_KEY=... go run ./cmd/agentic-uber console
```

## Cursor agent skills

Project skills live under `.agents/skills/` and `.cursor/skills/agentic-uber/`. Lock file: `skills-lock.json`.

Use `/agentic-uber` and `/google-adk` when implementing. Restart Cursor after cloning.

See [.cursor/plans/agentic_uber_system_a01e4d65.plan.md](.cursor/plans/agentic_uber_system_a01e4d65.plan.md) for the full system design.

## Step-by-step flow

1. `cp .env.example .env` and set `LLM_PROVIDER` + corresponding API key.
2. Fill `UBER_CLIENT_ID` and `UBER_CLIENT_SECRET`.
3. Set a Google geocoding key (`GOOGLE_MAPS_API_KEY` preferred; `GOOGLE_API_KEY` also works).
4. Run `go run ./cmd/agentic-uber auth`, complete OAuth in the browser, and the callback is captured automatically.
5. Run `go run ./cmd/agentic-uber doctor` (or use `MARKETPLACE=deeplink` fallback).
6. Start `go run ./cmd/agentic-uber console` and interact normally.

## Browser adapter (`MARKETPLACE=uber-browser`)

Use this when Uber OAuth sandbox scopes are blocked for API-based booking.

1. Set `MARKETPLACE=uber-browser`.
2. Set `UBER_BROWSER_SESSION_KEY` to a base64-encoded AES key:
   - `openssl rand -base64 32`
3. Configure Browser Use Cloud MCP:
   - `UBER_BROWSER_RUNTIME=playwright-mcp` (default) or `browser-use-cloud`
   - Playwright MCP (recommended):
     - `PLAYWRIGHT_MCP_COMMAND=node`
     - `PLAYWRIGHT_MCP_ARGS="./mcp/uber-server/dist/index.js"`
     - Optional `PLAYWRIGHT_MCP_EXECUTABLE_PATH=/usr/bin/chromium`
     - Build once after clone: `npm install && npm run build` in `mcp/uber-server`
   - Browser Use Cloud (fallback):
     - `UBER_BROWSER_RUNTIME=browser-use-cloud`
     - `BROWSER_USE_API_KEY=<your_browser_use_api_key>`
     - Optional:
       - `BROWSER_USE_MCP_ENDPOINT=https://api.browser-use.com/v3/mcp`
       - `BROWSER_USE_MODEL=gpt-5.4-mini`
   - ADK loads Playwright MCP tools through `mcptoolset` in `ride_agent` when `MARKETPLACE=uber-browser` and runtime is Playwright.
4. Run `go run ./cmd/agentic-uber browser-auth`:
   - it initializes a Browser Use session and prints a live URL
   - complete Uber login in that live browser
   - press Enter in the terminal to validate and persist encrypted browser session metadata
5. Run `go run ./cmd/agentic-uber doctor` and then test using ADK web interface:
   - `go run ./cmd/agentic-uber web`
   - open `http://localhost:8000`

Default browser adapter env values are listed in [`.env.example`](.env.example):
- `UBER_BROWSER_SESSION_FILE=data/uber_browser_session.json.enc`
<<<<<<< HEAD
- `UBER_BROWSER_TIMEOUT_MS=45000`
=======
- `UBER_BROWSER_TIMEOUT_MS=90000` (non-login MCP tools)
- `UBER_BROWSER_LOGIN_TIMEOUT_MS=240000` (must exceed login wait + browser startup)
- `UBER_BROWSER_LOGIN_WAIT_SECONDS=180`
>>>>>>> 7f76eba (Improve Windows browser auth and m.uber.com ride selectors for real fares.)
- `UBER_BROWSER_LOGIN_URL=https://m.uber.com/go/home`
- `UBER_BROWSER_MAX_RETRIES=2`
- `UBER_BROWSER_RUNTIME=playwright-mcp`
- `PLAYWRIGHT_MCP_COMMAND=node`
- `PLAYWRIGHT_MCP_ARGS=./mcp/uber-server/dist/index.js`
- `PLAYWRIGHT_MCP_EXECUTABLE_PATH=/usr/bin/chromium`
- `BROWSER_USE_MCP_ENDPOINT=https://api.browser-use.com/v3/mcp`

In the ADK flow, use route-state tools in this order:
1. `status` / `login`
2. `set_pickup`
3. `set_destination`
4. `get_fare_estimate` or `get_ride_options`
5. `request_ride` (`confirm: false` preview, then `confirm: true`)

## ADK web interface

Use the ADK web interface for manual agent testing (development only):

```bash
go run ./cmd/agentic-uber web
```

Then open `http://localhost:8000` and test the `ride_agent` flow there.
Reference: [ADK web interface docs](https://adk.dev/runtime/web-interface/).

## Uber sandbox OAuth flow

When `UBER_ENVIRONMENT=sandbox`, `auth` now uses:

- authorize: `https://sandbox-login.uber.com/oauth/v2/authorize`
- token: `https://sandbox-login.uber.com/oauth/v2/token`

For production (`UBER_ENVIRONMENT=production`), it uses `https://login.uber.com/...`.

Scopes should be space-delimited (for example: `profile request offline_access`), and redirect URI must exactly match dashboard + `.env`:

`http://127.0.0.1:8765/callback`
