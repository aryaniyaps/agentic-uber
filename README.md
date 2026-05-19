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
go run ./cmd/agentic-uber doctor
```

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
3. Set up Pelias (one-time) with the Pelias Docker stack:
   ```bash
   make pelias-clone
   make pelias-create
   make pelias-bootstrap
   # optional but required for real geocoding data:
   # make pelias-import
   make pelias-up
   make pelias-test
   ```
4. Run `go run ./cmd/agentic-uber auth`, complete OAuth in the browser, and the callback is captured automatically.
5. Run `go run ./cmd/agentic-uber doctor` (or use `MARKETPLACE=deeplink` fallback).
6. Start `go run ./cmd/agentic-uber console` and interact normally.

## Pelias via pelias/docker

This project now includes a helper script that wraps [`pelias/docker`](https://github.com/pelias/docker):

- `make pelias-clone` - clone Pelias Docker repo into `.local/pelias/docker`
- `make pelias-create` - create project config (`projects/agentic-uber/pelias.json`)
- `make pelias-bootstrap` - pull containers and bring up Elasticsearch
- `make pelias-import` - run full import pipeline (long-running)
- `make pelias-up` / `make pelias-down` - start/stop Pelias services
- `make pelias-status` - container status
- `make pelias-test` - smoke-test `/v1/search` at `PELIAS_BASE_URL`

Defaults:

- `PELIAS_BASE_URL=http://localhost:4000`
- `PELIAS_PROJECT_NAME=agentic-uber` (override if needed)

## Uber sandbox OAuth flow

When `UBER_ENVIRONMENT=sandbox`, `auth` now uses:

- authorize: `https://sandbox-login.uber.com/oauth/v2/authorize`
- token: `https://sandbox-login.uber.com/oauth/v2/token`

For production (`UBER_ENVIRONMENT=production`), it uses `https://login.uber.com/...`.

Scopes should be space-delimited (for example: `profile request offline_access`), and redirect URI must exactly match dashboard + `.env`:

`http://127.0.0.1:8765/callback`
