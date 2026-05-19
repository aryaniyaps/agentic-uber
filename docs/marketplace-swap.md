# Marketplace Swap Guide

`MarketplaceAdapter` is the swap boundary for Uber/Lyft/other providers.

## Current providers

- `MARKETPLACE=uber`: `internal/adapters/UberRidersAdapter` (real Riders REST API with OAuth token file)
- `MARKETPLACE=uber-browser`: `internal/adapters/UberBrowserAdapter` (browser automation via Playwright MCP with encrypted local session artifacts)
- `MARKETPLACE=deeplink`: `internal/adapters/UberDeeplinkAdapter` (fallback delegation flow)

## Add a new provider

1. Implement `internal/adapters/MarketplaceAdapter`.
2. Register it in `internal/platform/registry.go`.
3. Keep `internal/booking` and `internal/agent` unchanged.
4. Configure provider-specific env vars and auth token file.

This keeps agent tools, action log phases, and ADK console behavior stable while changing only the backend adapter.

## Uber browser adapter quick notes

- Initial login bootstrap: `go run ./cmd/agentic-uber browser-auth`
- Session file default: `data/uber_browser_session.json.enc`
- Required key: `UBER_BROWSER_SESSION_KEY` (base64-encoded AES key)
- The adapter stores only browser session artifacts (cookies/storage), never raw user credentials.
