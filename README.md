# Agentic Uber

**Internship take-home:** an AI agent that books Uber rides end-to-end — discover options, compare prices, book, track, and cancel — with a swappable marketplace layer, tool-level confirmation gates, and a full audit trail.

<p align="left">
  <img src="banner.png" alt="Project Banner" width="300">
</p>

**Reviewers:** start with **[SUBMISSION.md](SUBMISSION.md)** (3‑minute path, transcript ↔ log map, what to skip).

**Video demo:** [Agentic ride booking](https://www.youtube.com/watch?v=UJohBP8uclA) (unlisted walkthrough — discover, compare, book, track, cancel).

## What you’re reviewing


| Requirement                                                        | Where it lives                                                                                                                                                                                                                                          |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Platform adapter** (swappable backend)                           | `[internal/adapters/adapter.go](internal/adapters/adapter.go)` — `MarketplaceAdapter`; wired via `MARKETPLACE` in `[internal/platform/registry.go](internal/platform/registry.go)`. See **[1-page swap writeup](MARKETPLACE_SWAP.md)** (Lyft / Zocdoc). |
| **Agent tools** on top of the adapter                              | `[internal/agent/toolset.go](internal/agent/toolset.go)` — `status`, `set_pickup`, `get_ride_options`, `request_ride`, `cancel_ride`, etc.                                                                                                              |
| **Confirmation gates** (no book without user yes)                  | ADK `toolconfirmation` on `request_ride` / `cancel_ride`; web UI text replies normalized in `[internal/sessionwrap/confirm_normalize.go](internal/sessionwrap/confirm_normalize.go)`.                                                                   |
| **Action log** (requested → verified → executed / failed / denied) | Append-only JSONL per process start; see [Action log](#action-log) below.                                                                                                                                                                               |


## Deliverables & where to find them


| Artifact                               | Location                                                                                                             |
| -------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| **Video demo** (unlisted)              | [YouTube — agentic ride booking](https://www.youtube.com/watch?v=UJohBP8uclA)                                        |
| **This repo**                          | Source + setup                                                                                                       |
| **1-page marketplace swap writeup**    | `[MARKETPLACE_SWAP.md](MARKETPLACE_SWAP.md)` — what changes for Lyft vs Zocdoc, what breaks first in prod            |
| **Session transcripts** (demo chats)   | `[docs/transcripts/](docs/transcripts/)` — export console/web conversations here                                     |
| **Run action logs** (tool audit trail) | Sample lines in `[logs/runs/](logs/runs/)` (`20260521T052521Z.jsonl`, `20260521T054301Z.jsonl`); new runs gitignored |
| **Windows setup notes**                | `[docs/windows-native.md](docs/windows-native.md)`                                                                   |


On startup the CLI prints the active log path, e.g. `action log: .../logs/runs/20260520T225737Z.jsonl (run_id=...)`. Use the `get_action_log` tool or `status` (`action_log_path`) during a session.

## Tech stack

- **Go 1.25** + **[Google ADK for Go](https://adk.dev)** — `LlmAgent`, ADK **console** / **web** launchers (`full.NewLauncher()`), in-memory sessions
- **LLM** — pluggable via `[internal/model](internal/model/factory.go)`: OpenCode (default), OpenAI, or Gemini (`LLM_PROVIDER` in `.env`)
- **Geocoding** — Google Geocoding API (pickup/destination normalization, not needed for browser based flow)
- **Playwright MCP** — local MCP server (`[mcp/uber-server](mcp/uber-server/)`) exposing browser tools (`login`, `get_ride_options`, `request_ride`, …). When `MARKETPLACE=uber-browser`, the **Go adapter** spawns it as a subprocess (`PLAYWRIGHT_MCP_COMMAND` + `PLAYWRIGHT_MCP_ARGS`) and calls tools via the MCP Go SDK — the ADK agent exposes **Go function tools** (`status`, `get_ride_options`, …), not ADK `mcptoolset`. `**.cursor/mcp.json` is Cursor-IDE-only** and is not used at runtime (see `[.cursor/README.md](.cursor/README.md)`).
- **CloakBrowser** — Patchright’s bundled Chromium (not stock Chrome) for m.uber.com automation; installed with `npx patchright install chromium`
- **Uber integration (default)** — `uber-browser` adapter orchestrates MCP + **m.uber.com** for real fares and booking
- **Optional paths** — Uber Riders OAuth REST adapter (`MARKETPLACE=uber`), deeplink-only demo (`MARKETPLACE=deeplink`)

## Key design decision: browser automation vs Riders OAuth API

The take-home asks for real discover → compare → book → track → cancel. Uber’s **Riders REST API** needs an OAuth app, correct scopes, and (for production-like booking) **business approval** from an Uber point of contact. That wasn’t realistic on the internship timeline.

**What we shipped instead:** `MARKETPLACE=uber-browser` — the agent uses the same surfaces a rider sees on **m.uber.com**, via Playwright MCP and **CloakBrowser** (Patchright’s anti-automation browser), not stock Chromium. That gives real fares and booking UI without waiting on API access.

Tradeoffs we accepted:

- **Brittle DOM** — selectors in `mcp/uber-server` break when Uber changes the mobile web UI (see writeup).
- **Interactive login** — agent `login` tool opens CloakBrowser when needed; no passwords through tool calls. Optional CLI: `browser-auth`.
- **Heavier setup** — Node build + CloakBrowser install (scripted on Windows).

The **adapter interface** is still the swap point: a future `lyft` adapter could use Lyft’s API or another browser stack; see `[MARKETPLACE_SWAP.md](MARKETPLACE_SWAP.md)`.

`MARKETPLACE=uber` (Riders API) and `MARKETPLACE=deeplink` (no auth, deep links only) remain in the tree for comparison and reviewer fallback.

---

## Quick start (clone & run)

### Prerequisites

- **Go 1.25+**
- **Node.js 18+** (for Playwright MCP when using `uber-browser`)
- API keys in `.env`: LLM provider key, and for `MARKETPLACE=uber-browser` also `UBER_BROWSER_SESSION_KEY` (`openssl rand -base64 32`). `GOOGLE_MAPS_API_KEY` is only required for `uber` or `deeplink` marketplaces.

### 1. Clone and configure

```bash
git clone https://github.com/aryaniyaps/agentic-uber
cd agentic-uber
cp .env.example .env
```

Edit `.env`:

```env
LLM_PROVIDER=opencode          # or openai | gemini
OPENCODE_GO_API_KEY=...        # matching provider key
MARKETPLACE=uber-browser
UBER_BROWSER_SESSION_KEY=...   # openssl rand -base64 32
# After npm/patchright setup, windows-setup.ps1 sets PLAYWRIGHT_MCP_EXECUTABLE_PATH
```

### 2. Build (all platforms)

```bash
# Go agent
make build

# Playwright MCP + CloakBrowser (required for uber-browser)
cd mcp/uber-server && npm ci && npx patchright install chromium && npm run build && cd ../..
```

**Windows (recommended for browser login):** one-shot setup writes CloakBrowser path into `.env` and builds the exe:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\windows-setup.ps1
```

Details: `[docs/windows-native.md](docs/windows-native.md)`.

### 3. Run the agent

No separate auth step for `uber-browser` — start the agent and use the `**login**` tool (or ask in chat) when `status` reports unauthenticated. CloakBrowser opens for sign-in; cookies are reused on later runs.

Optional health check:

```bash
go run ./cmd/agentic-uber doctor
```

**ADK console** (terminal chat):

```bash
make run
# or: ./bin/agentic-uber console
```

**ADK web UI** (browser chat + tool confirmations):

```bash
go run ./cmd/agentic-uber web -port 8080 webui api
# Open http://localhost:8080/ui/
```

First-time browser path: run `status`, then `login` if needed, then `set_pickup` → `set_destination` → `get_ride_options`.

### Reviewer fallback (no Uber login, no live fares)

`MARKETPLACE=deeplink` only generates Uber deep links — it does **not** run `get_ride_options` / `request_ride` with real pricing. For the full flow use `uber-browser` (default in `.env.example`).

```bash
# Requires GOOGLE_MAPS_API_KEY in .env for address geocoding
MARKETPLACE=deeplink go run ./cmd/agentic-uber console
```

---

## Booking flow (agent tools)

Typical `uber-browser` flow:

1. `status` / `login` — session check
2. `set_pickup` / `set_destination`
3. `get_ride_options` — real m.uber.com fares
4. User picks a product; agent states **ride type and final price** in chat (before the tool call)
5. `request_ride` — ADK confirmation gate (type **yes** in web UI)
6. `get_ride_status` / `cancel_ride` as needed

## Action log

Each server or `web` process appends one **JSONL** file under `logs/runs/` (set `ACTION_LOG_DIR` to override).

Phases include **requested**, **verified**, **executed**, **failed**, **denied**, and **fare_updated**, with `session_id` / `invocation_id` when using the web UI.

Example line shape:

```json
{"run_id":"...","phase":"executed","action":"get_ride_options","details":{...}}
```

## LLM providers


| Provider             | Env                                                         |
| -------------------- | ----------------------------------------------------------- |
| `opencode` (default) | `OPENCODE_GO_API_KEY`, `LLM_MODEL` (e.g. `deepseek-v4-pro`) |
| `openai`             | `OPENAI_API_KEY`                                            |
| `gemini`             | `GOOGLE_API_KEY`                                            |


```bash
LLM_PROVIDER=openai OPENAI_API_KEY=... go run ./cmd/agentic-uber console
```

## CLI reference


| Command                    | Purpose                                                                       |
| -------------------------- | ----------------------------------------------------------------------------- |
| `console`                  | ADK terminal UI                                                               |
| `web -port 8080 webui api` | ADK web UI + API                                                              |
| `browser-auth`             | Optional: headful Uber login outside the agent (same session as `login` tool) |
| `doctor`                   | Env / auth / MCP health check                                                 |
| `auth`                     | Riders OAuth (`MARKETPLACE=uber` only)                                        |


**Safety:** the `login` tool does not accept credentials. Never pass passwords through tool calls. For `MARKETPLACE=uber`, use the `auth` subcommand instead of `login`.

## Browser adapter env (summary)

Defaults in `[.env.example](.env.example)`:

- `UBER_BROWSER_RUNTIME=playwright-mcp`
- `PLAYWRIGHT_MCP_ARGS=./mcp/uber-server/dist/index.js`
- `UBER_BROWSER_TIMEOUT_MS=90000` (MCP tools)
- `UBER_BROWSER_LOGIN_TIMEOUT_MS=240000` (login; must exceed `UBER_BROWSER_LOGIN_WAIT_SECONDS`, default 180)
- `UBER_BROWSER_LOGIN_URL=https://m.uber.com/go/home`

Use **CloakBrowser** from Patchright — not system Chrome. Leave `PLAYWRIGHT_MCP_EXECUTABLE_PATH` unset unless pointing at the path printed by `npx patchright install chromium`.

## Project layout

```text
cmd/agentic-uber/     CLI entry (console, web, auth, doctor)
internal/
  adapters/           MarketplaceAdapter implementations
  agent/              ADK LlmAgent + function tools
  booking/            Orchestration + action log wiring
  platform/           MARKETPLACE registry
mcp/uber-server/      Playwright MCP (m.uber.com flows)
logs/runs/            Per-run JSONL audit files
docs/transcripts/     Demo session transcripts (for reviewers)
MARKETPLACE_SWAP.md   1-page adapter swap analysis
```

## Tests

```bash
go test ./...
```

For a clean env (avoids leaked `.env` in tests):

```bash
env -i HOME="$HOME" PATH="$PATH" GOPATH="$GOPATH" GOROOT="$(go env GOROOT)" GOTOOLCHAIN="$(go env GOTOOLCHAIN)" go test ./...
```

## Further reading

- [MARKETPLACE_SWAP.md](MARKETPLACE_SWAP.md) — plugging in Lyft or Zocdoc
- [AGENTS.md](AGENTS.md) — contributor / Cursor notes

