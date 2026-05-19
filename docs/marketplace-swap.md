# Marketplace Swap Guide

`MarketplaceAdapter` is the swap boundary for Uber/Lyft/other providers.

## Current providers

- `MARKETPLACE=uber`: `internal/adapters/UberRidersAdapter` (real Riders REST API with OAuth token file)
- `MARKETPLACE=deeplink`: `internal/adapters/UberDeeplinkAdapter` (fallback delegation flow)

## Add a new provider

1. Implement `internal/adapters/MarketplaceAdapter`.
2. Register it in `internal/platform/registry.go`.
3. Keep `internal/booking` and `internal/agent` unchanged.
4. Configure provider-specific env vars and auth token file.

This keeps agent tools, action log phases, and ADK console behavior stable while changing only the backend adapter.
