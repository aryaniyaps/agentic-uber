---
name: Agentic Uber System
overview: Go + ADK console launcher (session save/resume/replay per adk.dev); BookingService + MarketplaceAdapter; ADK tool confirmation; self-managed Uber OAuth; configurable LLM (OpenCode Go / OpenAI / Gemini); real Uber sandbox-first.
todos:
  - id: cursor-skills-setup
    content: Install Cursor agent skills (google-adk, golang curated), agentic-uber skill, stack rule, skills-lock.json; verify ADK import stub builds
    status: completed
  - id: uber-scope-unblock
    content: Dashboard — Ride Requests app, Request Scopes, privacy policy; BD/support if invalid_scope persists
    status: pending
  - id: go-scaffold-oauth
    content: Self-managed Uber OAuth (file tokens); doctor; auth before console; defer ADK request_credential until Go parity
    status: pending
  - id: adk-auth-patterns
    content: ADK AuthScheme/AuthCredential notes; console handles client role; migrate request_credential when adk-go#574 lands
    status: pending
  - id: uber-adapter
    content: UberRidersAdapter REST + UberDeeplinkAdapter fallback; same MarketplaceAdapter interface
    status: pending
  - id: gates-log
    content: ADK tool confirmation on book_ride/cancel_ride + JSONL ActionLog in BookingService
    status: pending
  - id: booking-service
    content: internal/booking Service — MarketplaceAdapter + action log (swap point for Uber/Lyft)
    status: pending
  - id: adk-agent-opencode
    content: llmagent + function tools + configurable LLM (opencode/openai/gemini); wire full.NewLauncher console
    status: pending
  - id: adk-console
    content: Console session options — save_session, resume, replay per adk.dev/runtime/command-line
    status: pending
  - id: ride-mcp-optional
    content: Optional cmd/ride-mcp — thin MCP wrapper over BookingService if time (Cursor/debug only)
    status: pending
  - id: transcripts-real
    content: 5 scenario replay JSON files; console --replay; commit transcripts/ + session exports
    status: pending
  - id: docs-tests
    content: marketplace-swap.md, README (make run), go test with httptest fixtures
    status: pending
isProject: false
---

# Agentic Uber — Go + ADK console + real Uber API (48h)

## Requirements (current)


| Requirement         | Decision                                                                                                                                           |
| ------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Real Uber           | Official Riders REST API + OAuth; sandbox first, production when scope approved                                                                    |
| No fake marketplace | No `MockUberAdapter`; CI uses `httptest` + JSON fixtures only                                                                                      |
| Tech stack          | **Go 1.22+**                                                                                                                                       |
| Main interface      | **[ADK console launcher](https://adk.dev/runtime/command-line/)** (`full.NewLauncher` → `console`) — not a custom TUI                              |
| Pluggability        | `**MarketplaceAdapter`** interface + `MARKETPLACE` env (`uber`                                                                                     |
| MCP                 | **Optional** — thin `ride-mcp` over `BookingService` for external clients; **out of 48h critical path**                                            |
| LLM                 | **Configurable** via `LLM_PROVIDER`: `opencode` (default), `openai`, `gemini` — see `internal/model`                                               |
| Confirmations       | **[ADK Tool Confirmation](https://adk.dev/tools-custom/confirmation/)** — console prompts user (stdin)                                             |
| Tool auth           | **[ADK Authentication](https://adk.dev/tools-custom/authentication/#framework-components)** — self-managed for 48h; ADK-native when Go supports it |
| 48h                 | Sandbox E2E + 5 transcripts; production toggle documented                                                                                          |


---

## LLM: configurable backend (`LLM_PROVIDER`)

All providers implement ADK `model.LLM` via [`internal/model`](internal/model/factory.go). Agent code calls `model.NewFromEnv(ctx)` — no provider-specific imports outside that package.

| `LLM_PROVIDER` | Adapter | API key env | Default `LLM_MODEL` | Base URL |
| -------------- | ------- | ----------- | ------------------- | -------- |
| `opencode` (default) | `github.com/huytd/adk-openai-go` | `OPENCODE_GO_API_KEY` or `LLM_API_KEY` | `deepseek-v4-pro` | `https://opencode.ai/zen/go/v1` |
| `openai` | same (OpenAI-compatible) | `OPENAI_API_KEY` or `LLM_API_KEY` | `gpt-4o-mini` | `https://api.openai.com/v1` |
| `gemini` | `google.golang.org/adk/model/gemini` | `GOOGLE_API_KEY` or `GEMINI_API_KEY` | `gemini-2.5-flash` | (native GenAI client) |

Shared env: `LLM_PROVIDER`, `LLM_MODEL`, optional `LLM_BASE_URL` (openai/opencode only).

### OpenCode Go (default for dev)

- [OpenCode Go](https://opencode.ai/docs/go/) — OpenAI-compatible `/v1/chat/completions`.
- Recommended default model: **`deepseek-v4-pro`** (coding agent, strong tool JSON).
- Alternates via `LLM_MODEL`: `kimi-k2.5`, `deepseek-v4-flash`, etc. (see OpenCode model list).
- Model list: `GET https://opencode.ai/zen/go/v1/models`

### OpenAI

- Set `LLM_PROVIDER=openai`, `OPENAI_API_KEY`, optional `LLM_MODEL=gpt-4o` (or `gpt-4o-mini`).
- Uses same `adk-openai-go` adapter as OpenCode with `LLM_BASE_URL=https://api.openai.com/v1`.

### Gemini

- Set `LLM_PROVIDER=gemini`, `GOOGLE_API_KEY` (or `GEMINI_API_KEY`).
- Uses ADK built-in `gemini.NewModel` + `google.golang.org/genai` (same as [adk-go quickstart](https://github.com/google/adk-go/blob/main/examples/quickstart/main.go)).

### Wiring in agent

```go
llm, err := appmodel.NewFromEnv(ctx)
if err != nil {
    log.Fatal(err)
}
a, err := llmagent.New(llmagent.Config{Model: llm, /* tools, instruction */})
```

Hour 0 smoke test per provider: `go run . console` (one turn) + `doctor` + one tool call.

Copy [`.env.example`](.env.example) and set keys for your chosen provider.

---

## Architecture: ADK console → Agent → BookingService → Adapter

**No custom Bubble Tea app.** User-facing I/O is the [ADK command-line runtime](https://adk.dev/runtime/command-line/) ([session options](https://adk.dev/runtime/command-line/#session-options)).

```mermaid
flowchart TB
  subgraph cli [cmd/agentic-uber]
    Main[main.go]
    Launcher[full.NewLauncher console]
    Main --> Launcher
  end

  subgraph adk [google.golang.org/adk]
    LLM[llmagent]
    Tools[functiontool]
    LLM --> Tools
  end

  subgraph core [internal/booking]
    Svc[BookingService]
    Log[ActionLog]
    Svc --> Log
  end

  subgraph adapters [internal/adapters]
    Uber[UberRidersAdapter]
  end

  Launcher --> LLM
  Tools --> Svc --> Uber --> UberAPI[Uber API]
```



**Wiring** ([quickstart pattern](https://github.com/google/adk-go/blob/main/examples/quickstart/main.go)):

```go
func main() {
    ctx := context.Background()
    agent := buildRideAgent(ctx) // llmagent + tools + OpenCode model
    cfg := &launcher.Config{AgentLoader: agent.NewSingleLoader(agent)}
    if err := full.NewLauncher().Execute(ctx, cfg, os.Args[1:]); err != nil {
        log.Fatal(err)
    }
}
```

### What changes for Lyft vs Zocdoc


| Swap              | Change                                                                                                 |
| ----------------- | ------------------------------------------------------------------------------------------------------ |
| **Uber → Lyft**   | New `internal/adapters/lyft.go` implementing `MarketplaceAdapter`; set `MARKETPLACE=lyft`              |
| **Uber → Zocdoc** | New adapter (+ optional `AppointmentAdapter` extension for slots); same `BookingService` orchestration |
| **Unchanged**     | `BookingService`, action log, ADK tools, console UX                                                    |


### `BookingService` (single backend entry)

`[internal/booking/service.go](internal/booking/service.go)` — domain + action log; **no custom gate struct** (ADK owns pause/resume):

- `ResolveLocation`, `DiscoverOptions`, `ComparePrices`, `GetTripStatus`, `GetActionLog`
- `ExecuteBooking` / `ExecuteCancel` — called **only** from tool handlers **after** `ctx.ToolConfirmation().Confirmed`
- Action log phases: `requested` → `verified` (before `RequestConfirmation`) → `executed` → `outcome` (after adapter call); `denied` if `!confirmed`

Injected at startup: `adapters.NewFromEnv()` → `MARKETPLACE=uber|lyft|deeplink`.

### ADK tools + [Tool Confirmation](https://adk.dev/tools-custom/confirmation/) (Go v0.3.0+)

`[internal/agent/toolset.go](internal/agent/toolset.go)` — `functiontool` wrappers around `BookingService`.

**Read-only tools (no confirmation):** `resolve_pickup`, `resolve_dropoff`, `discover_ride_options`, `compare_prices`, `get_trip_status`, `get_action_log`

**Mutating tools (ADK confirmation required):**


| Tool          | ADK mechanism                                                                        | Notes                                                      |
| ------------- | ------------------------------------------------------------------------------------ | ---------------------------------------------------------- |
| `book_ride`   | `RequireConfirmation: true` **or** advanced `ctx.RequestConfirmation(hint, payload)` | Payload: price, surge, `option_id`, pickup/dropoff summary |
| `cancel_ride` | `RequireConfirmation: true`                                                          | Payload: trip id, fee if any                               |


**Surge / edge case:** use `RequireConfirmationProvider` returning `true` when `surge_multiplier > 1.5`, or always request advanced confirmation with surge called out in `hint` (matches submission scenario).

```go
bookTool, _ := functiontool.New(functiontool.Config{
    Name:        "book_ride",
    Description: "Book the selected ride option after user confirmation.",
    RequireConfirmation: true, // boolean; OR RequireConfirmationProvider for surge-only
}, func(ctx tool.Context, args BookRideArgs) (BookRideResult, error) {
    conf := ctx.ToolConfirmation()
    if conf == nil {
        svc.LogPhase("requested", ...)
        estimate, _ := svc.VerifyOption(args.OptionID)
        svc.LogPhase("verified", estimate)
        _ = ctx.RequestConfirmation(
            fmt.Sprintf("Book %s for $%.2f? Surge: %.1fx", ...),
            map[string]any{"option_id": args.OptionID, "price_cents": estimate.Cents},
        )
        return BookRideResult{Status: "awaiting_confirmation"}, nil
    }
    if !conf.Confirmed {
        svc.LogPhase("denied", ...)
        return BookRideResult{Status: "cancelled_by_user"}, nil
    }
    booking, err := svc.ExecuteBooking(ctx, args.OptionID)
    svc.LogPhase("executed", ...); svc.LogPhase("outcome", booking)
    return BookRideResult{Status: "booked", RequestID: booking.ID}, nil
})
```

Reference implementation: [adk-go/examples/toolconfirmation](https://github.com/google/adk-go/blob/main/examples/toolconfirmation/main.go).

```go
agent, _ := llmagent.New(llmagent.Config{
    Name:        "ride_agent",
    Model:       opencodeModel,
    Instruction: agentPrompt, // tell model to call book_ride and wait for user confirm in UI
    Tools:       []tool.Tool{resolveTool, discoverTool, bookTool, cancelTool, ...},
})
```

**Sessions:** `session.InMemoryService()` for 48h (ADK confirmation does **not** support `DatabaseSessionService` per [known limitations](https://adk.dev/tools-custom/confirmation/#known-limitations)).

### Optional MCP (`ride-mcp`) — only if it helps

**Not required for 48h.** Add only if you want:

- Cursor/Claude Desktop to call the same backend without the TUI
- ADK `mcptoolset` pointed at an external process (alternative to function tools)

Implementation: `[cmd/ride-mcp/main.go](cmd/ride-mcp/main.go)` — thin MCP handlers that delegate to the same `BookingService` methods (no duplicate business logic). Build tag or separate target: `make build-mcp`.

**48h default:** skip MCP; ship one binary `agentic-uber` with everything in-process.

### When to add MCP vs when the adapter is enough


| Goal                                     | Use                                                               |
| ---------------------------------------- | ----------------------------------------------------------------- |
| Swap Uber / Lyft / Zocdoc                | `MarketplaceAdapter` + `MARKETPLACE` env — **sufficient**         |
| Agent tools + TUI in one app             | ADK function tools → `BookingService` — **no MCP**                |
| Cursor/Claude call same tools externally | Optional `ride-mcp` re-exporting `BookingService`                 |
| Force agent/backend process isolation    | ADK `mcptoolset` → `ride-mcp` — **optional**, adds ops complexity |


MCP is a **transport**, not the plug boundary. The plug boundary is `**MarketplaceAdapter`**.

---

## Tech stack


| Layer             | Library                                               | Role                                             |
| ----------------- | ----------------------------------------------------- | ------------------------------------------------ |
| Language          | **Go 1.25+** (ADK v1.2 requirement)                   |                                                  |
| Agent             | `google.golang.org/adk`                               | `llmagent`, `runner`, `session`, function tools  |
| UX                | `google.golang.org/adk/cmd/launcher/full` + `console` | Interactive terminal; session save/resume/replay |
| LLM               | `internal/model` + `adk-openai-go` / `adk/model/gemini` | `LLM_PROVIDER` = opencode \| openai \| gemini      |
| Pluggable backend | `internal/adapters` + `internal/booking`              | Marketplace swap                                 |
| MCP (optional)    | `modelcontextprotocol/go-sdk`                         | Thin wrapper only                                |
| Uber              | `x/oauth2` + `net/http`                               | OAuth + REST                                     |


**Entry:** `make run` → `./bin/agentic-uber console`. Helpers: `auth`, `doctor` (not a second UI stack).

---

## ADK console + [session options](https://adk.dev/runtime/command-line/#session-options)

Use the built-in **console** sub-launcher (via `full.NewLauncher()`). Confirm exact flag spelling in hour 0 with `CommandLineSyntax()` — Go mirrors Python `adk run` options per [ADK docs](https://adk.dev/runtime/command-line/#session-options).


| User goal                                    | Command (illustrative)                                                    |
| -------------------------------------------- | ------------------------------------------------------------------------- |
| **Interactive ride booking**                 | `./agentic-uber console`                                                  |
| **Save transcript on exit**                  | `./agentic-uber console --save_session --session_id happy_path`           |
| **Resume a session**                         | `./agentic-uber console --resume transcripts/happy_path.session.json`     |
| **Non-interactive scenario (5 submissions)** | `./agentic-uber console --replay scenarios/happy_path.json`               |
| **Persistent sessions**                      | `./agentic-uber console --session_service_uri "sqlite://.adk/session.db"` |


### Replay file format ([docs](https://adk.dev/runtime/command-line/#replay-sessions))

```json
{
  "state": {},
  "queries": [
    "Get me an Uber from 1 Market St SF to the Ferry Building",
    "yes",
    "what's the trip status?"
  ]
}
```

- `**queries**` drives the five submission scenarios (happy path, compare, bad address, surge, cancel).
- For **confirmation** steps, include `"yes"` / `"no"` as user lines when the console prompts after `book_ride` / `cancel_ride`.
- Export saved sessions to `transcripts/` for reviewers.

### Tool confirmation in console

`book_ride` / `cancel_ride` use ADK `[RequireConfirmation](https://adk.dev/tools-custom/confirmation/)` or `RequestConfirmation` — the **console launcher** prompts the user in-terminal (no custom modal code). Action log still records phases inside the tool body.

### What we are NOT building

- Custom **Bubble Tea** UI, event bridges, or `internal/tui/interrupts.go`
- Custom `**record`** subcommand (use `**--replay`**)
- Manual `runner.Run` + `FunctionResponse` loops unless console lacks a needed flag (then minimal patch upstream or thin wrapper)

---

## ADK authentication ([framework components](https://adk.dev/tools-custom/authentication/#framework-components))

ADK separates **how** an API expects credentials from **what** you start with:


| Component                    | Role                                                                                           | Uber / OpenCode mapping                                                                     |
| ---------------------------- | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| **AuthScheme**               | OpenAPI-style method: `API_KEY`, `HTTP` Bearer, `OAUTH2`, `OPEN_ID_CONNECT`, `SERVICE_ACCOUNT` | Uber Riders = **OAuth2** authorization code; LLM = **API_KEY** (Bearer) per `LLM_PROVIDER`    |
| **AuthCredential**           | Initial secret: client ID/secret, API key, etc.                                                | `UBER_CLIENT_*` in env; LLM keys via `internal/model` (`OPENCODE_*`, `OPENAI_*`, `GOOGLE_*`) |
| **Exchange**                 | ADK exchanges code → access/refresh token before tool calls                                    | Uber: we do this in `internal/auth` for 48h                                                 |
| `**adk_request_credential`** | Agent pauses; **client** (console) completes OAuth                                             | Same pattern as confirmation — console is the client                                        |


Reference flow ([Journey 1](https://adk.dev/tools-custom/authentication/#2-handling-the-interactive-oauthoidc-flow-client-side)):

1. Tool needs auth → runner emits `**adk_request_credential`** with `authConfig` (includes `auth_uri`)
2. Console (or `auth` subcommand) opens browser → user completes OAuth at `http://127.0.0.1:8765/callback`
3. When #574 lands: console sends `FunctionResponse` for `adk_request_credential`
4. ADK exchanges code, stores tokens in session, **retries** the tool

### Go ADK gap (important for 48h)

**Tool auth is not fully implemented in `google.golang.org/adk` yet** ([issue #574](https://github.com/google/adk-go/issues/574)): `adk_request_credential` preprocessing and `tool.Context.RequestCredential` parity with Python are in progress. Do **not** block the build on ADK-managed Uber OAuth.

### 48h auth strategy (recommended by ADK for custom tools)


| Credential        | Approach                                                                                                                   | Storage                                                             |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| **LLM provider**  | Configure on ADK **model** via `LLM_PROVIDER` — not a ride tool                                                              | `.env` only; never in session state                                 |
| **Uber**          | **Self-managed** OAuth ([ADK doc: self-managed](https://adk.dev/tools-custom/authentication/#self-managed-authentication)) | `data/uber_tokens.json` (gitignored), loaded by `UberRidersAdapter` |
| **Lyft / Zocdoc** | Same pattern: per-adapter OAuth or API key in env + file store                                                             | `data/<marketplace>_tokens.json`                                    |


- `**agentic-uber auth`** before `console`: run OAuth **before** first session (outside ADK until #574 lands).
- **Do not** store long-lived refresh tokens in `session.InMemoryService` state (ADK [security warning](https://adk.dev/tools-custom/authentication/#authentication-and-credential-management)).
- Tools read Uber token via injected `BookingService` → adapter, not `tool.Context` session cache.

### Future: ADK-native tool auth (post-#574 or OpenAPI toolset)

When Go ADK ships `tool/toolauth` parity:

```go
// Inside book_ride or a dedicated ensure_uber_auth tool
if token := readFromSession(ctx); token == nil {
    ctx.RequestCredential(authConfig) // emits adk_request_credential
    return pendingStatus, nil
}
```

When #574 lands, **console** handles `adk_request_credential` the same way it handles tool confirmation (stdin / prompts).

Optional later: generate `**OpenAPIToolset`** from Uber OpenAPI spec with `AuthScheme: OAuth2` + `AuthCredential` so ADK drives exchange automatically (once Go REST auth path works).

### OpenAPI / RestApiTool note

If we ever expose Uber via [OpenAPI tools](https://adk.dev/tools-custom/openapi-tools/) instead of custom `functiontool`, pass `auth_scheme` + `auth_credential` at toolset init per ADK docs — marketplace swap becomes “new OpenAPI spec + auth block,” still behind `MarketplaceAdapter` for non-OpenAPI logic (gates, log).

---

### Swappable adapter

```go
// internal/adapters/adapter.go
type MarketplaceAdapter interface {
    PlatformID() string
    ResolveLocation(ctx context.Context, query string) (Location, error)
    ListOptions(ctx context.Context, pickup, dropoff Location, when *time.Time) ([]RideOption, error)
    CreateBooking(ctx context.Context, opt RideOption, idempotencyKey string) (Booking, error)
    GetBooking(ctx context.Context, id string) (Booking, error)
    CancelBooking(ctx context.Context, id string, reason string) (Booking, error)
}
```

Lyft/Zocdoc = new adapter + registry entry; **BookingService, ADK tools, console unchanged**.

---

## Repository layout (Go)

```
agentic-uber/
├── go.mod
├── Makefile                        # build agentic-uber; optional build-mcp
├── .env.example                    # LLM_PROVIDER, UBER_*, provider API keys
├── README.md
├── cmd/
│   ├── agentic-uber/main.go        # full.NewLauncher + buildRideAgent (primary)
│   └── ride-mcp/main.go            # OPTIONAL — MCP wrapper over Service
├── internal/
│   ├── adapters/
│   ├── platform/registry.go
│   ├── booking/service.go
│   ├── agent/                      # llmagent + function tools
│   ├── auth/
│   ├── actionlog/
│   ├── model/                      # NewFromEnv — opencode | openai | gemini
│   └── sandbox/
├── scenarios/                      # replay JSON for --replay
├── transcripts/                    # saved .session.json + replay outputs
├── testdata/uber/
└── docs/marketplace-swap.md
```

---

---

## Uber `request` scope — is the gating claim true?

**Short answer:** Your experience is **often true in practice**, even when [Uber’s scopes guide](https://developer.uber.com/docs/riders/guides/scopes) still says dev-team “Limited Access” should work without production Full Access.

### What Uber documents vs what the dashboard does today


| Source                                                                                                                | Says                                                                                                                                                                                                                                                      |
| --------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Scopes guide](https://developer.uber.com/docs/riders/guides/scopes)                                                  | Privileged `request` is limited to your dev team; you can use it for **your own account** and dashboard-listed developers **without** production Full Access.                                                                                             |
| [Configure application](https://developer.uber.com/docs/consumer-identity/setup/configure-application) (current flow) | Scopes come from the **API suite + legal agreement** at app creation. You must click **Request Scopes** and wait until scopes are **granted** before OAuth can include them. If the suite was `**Others`**, you need a **BD/POC** to get any ride scopes. |
| Developer reports (SO, dashboards)                                                                                    | `invalid_scope` on authorize; token returns only `profile history`; **request checkbox disabled** until Uber approves the app.                                                                                                                            |


So: sandbox does **not** bypass app-level scope entitlement. Both **authorization_code** and **client_credentials** fail with `invalid_scope` if the **application** has not been granted `request` yet—this matches what you’re seeing and is stricter than the old “sandbox works for dev accounts” mental model.

**mcp-uber does not bypass this** — same Uber app, same scopes, same approval.

### Resolve it (do in order — hour 0 blocker)

**1. Select the right API suite at creation (your dashboard screen)**

The old docs say “Ride Requests”; the current picker often shows different labels. For **consumer ride booking** (Riders API, `request` scope, book on behalf of a user with an Uber account):


| Pick                               | Why                                                                                                 |
| ---------------------------------- | --------------------------------------------------------------------------------------------------- |
| **3PL Consumer APIs** (1st choice) | Closest match to *consumer* third-party ride integrations — use this for the agentic rider app      |
| **Rider3PLTesting** (2nd choice)   | If you are only sandbox/testing and **3PL Consumer APIs** is unavailable or wrong after scope check |
| **Uber Third Party Support** (3rd) | Generic third-party bucket — try only if neither above grants `request` in Auth                     |


**Do not pick** (wrong product for this repo):

- **Eats Marketplace** — Uber Eats, not rides  
- **Uber Pay**, **Lending**, **Freight**, **Shifts**, **Insurance**, etc.  
- **Others** — last resort; requires BD/POC per [Uber docs](https://developer.uber.com/docs/vehicles/guides/developer-application-setup) and often blocks `request` without approval

**Not on this screen:** **Uber for Business** (Guest/Employee trips) is a different org/API path — use only if you pivot to booking for guests/employees under a company program, not personal rider OAuth.

After creation: **Auth / Access Token → Request Scopes** — confirm you can request `**request`**. If `request` never appears, delete the app and recreate with the next suite in the table above.

- If all fail: **Others** + contact Uber BD with [Riders / Ride Requests docs](https://developer.uber.com/docs/riders/ride-requests/tutorials/api/introduction) and your agentic booking demo plan.

**2. Request scopes on the app (not just in OAuth URL)**

- **Access Token** / **Auth** tab → **Request Scopes** → request `request` (and `profile`, `offline_access` if available).
- Complete **Setup**: redirect URI (`http://127.0.0.1:8765/callback`) + **public privacy policy URL** (required before scopes can be selected per Uber).
- Wait until status shows scopes **granted** (not “in review”). Until then, OAuth will keep returning `invalid_scope` or drop `request` from the token.

**3. Request Full Access / BD path (if Request Scopes stalls)**

- Auth tab → **Request Full Access** next to `request`.
- Submit: short video/screenshots of `console` session, confirmations, action log, sandbox-only testing.
- If no movement in 24–48h: dashboard **Support** / your Uber **BD or POC** (required for “Others” apps per Uber docs).

**4. OAuth request format (after scopes are granted on the app)**

Use OAuth **v2** and correct parameter names:

```
GET https://login.uber.com/oauth/v2/authorize
  ?client_id=...
  &response_type=code
  &redirect_uri=http://127.0.0.1:8765/callback
  &scope=profile request offline_access
```

- Parameter name is `**scope**`, not `scopes`.
- Scopes are **space-separated**, not comma-separated.
- URL-encode `redirect_uri` and `scope`.
- Authorize with an Uber account listed under the app’s **developers / team**, ideally the app owner.

Token exchange: `POST https://login.uber.com/oauth/v2/token` with `grant_type=authorization_code`.

**5. Verify token before `console`**

`agentic-uber doctor` must assert:

- Token response includes `request` in the `scope` field (not only `profile`).
- `GET /v1.2/products` or price estimates succeeds in sandbox.

**6. Client credentials**

Ride requests on behalf of a **rider** require a **user** access token (`authorization_code`). Client-credentials tokens are app-level and will not satisfy `POST /v1.2/requests` even if `request` is granted—do not use CC grant for booking.

### Contingency if `request` is not granted within 48h

Build the **full architecture anyway** (adapter, log, console, agent tools) so flipping scope on unblocks you in hours—not days.


| Mode                    | Adapter                                                          | What “works” without `request`                                                    |
| ----------------------- | ---------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| **REST (target)**       | `UberRidersAdapter`                                              | Full discover → prepare → confirm → track → cancel when scope granted             |
| **Deeplink (fallback)** | `UberDeeplinkAdapter`                                            | Opens Uber app via deep link after console confirmation; log `outcome: delegated` |
| **Transcripts**         | Record against REST when available; else deeplink path in README |                                                                                   |


Deeplink preserves **ADK confirmation** + **action log** while Uber approves scopes.

### Updated hour-0 gate

Do **not** run `console` until `doctor` shows `request` in token **or** `ADAPTER=deeplink` in `.env`.

---

## Uber integration

- **Auth:** Uber Developer app (Ride Requests suite), redirect `http://127.0.0.1:8765/callback`, scopes `**profile request offline_access`** only after app-level scope grant.
- **Env:** `UBER_*`, `LLM_PROVIDER`, `LLM_MODEL`, plus provider API key (`OPENCODE_GO_API_KEY`, `OPENAI_API_KEY`, or `GOOGLE_API_KEY`).
- **Endpoints (REST adapter):** estimates → request → status → cancel (v1.2 Riders API).
- **Sandbox:** `agentic-uber sandbox advance` when Uber sandbox state APIs are available for your app type.
- **Production:** same REST adapter, `UBER_ENVIRONMENT=production` after Full Access + scope grant.

---

## Action log

Append-only JSONL: `logs/runs/<run_id>.jsonl`. Phases per tool call; paths printed in console after runs; transcripts link `run_id` + redacted excerpt.

---

## Five scenarios + transcripts


| File                       | Scenario      | `scenarios/*.json` for `--replay` |
| -------------------------- | ------------- | --------------------------------- |
| `01_happy_path.json`       | Book + track  | queries + `"yes"` for confirm     |
| `02_price_comparison.json` | Compare only  | no `"yes"` needed                 |
| `03_bad_address.json`      | Bad geocode   | expect error in output            |
| `04_surge_edge.json`       | Surge book    | `"yes"` after compare             |
| `05_cancellation.json`     | Book + cancel | two `"yes"` lines                 |


Pre-validate: `agentic-uber doctor` before first `console` run.

---

## 48-hour schedule


| Window     | Deliverable                                          |
| ---------- | ---------------------------------------------------- |
| **0–5h**   | Uber scope + OAuth + `doctor` + adapter              |
| **5–12h**  | `BookingService` + ADK tools + `console` smoke       |
| **12–20h** | `--replay` all 5 scenarios; `--save_session` exports |
| **20–28h** | Polish replay files, action logs, sandbox advance    |
| **28–48h** | README, tests, marketplace-swap.md                   |


**Critical path:** `request` scope by hour 5; `**console --replay`** working by hour 20.

---

## Quickstart

```bash
git clone https://github.com/aryaniyaps/agentic-uber && cd agentic-uber
cp .env.example .env    # LLM_PROVIDER + provider API keys + UBER_*
make build
./bin/agentic-uber auth
./bin/agentic-uber console
# or: ./bin/agentic-uber console --replay scenarios/happy_path.json
```

`.env.example` keys:

```bash
LLM_PROVIDER=opencode          # opencode | openai | gemini
OPENCODE_GO_API_KEY=           # when LLM_PROVIDER=opencode
# OPENAI_API_KEY=              # when LLM_PROVIDER=openai
# GOOGLE_API_KEY=              # when LLM_PROVIDER=gemini
LLM_MODEL=deepseek-v4-pro
UBER_CLIENT_ID=
UBER_CLIENT_SECRET=
UBER_ENVIRONMENT=sandbox
```

See [`.env.example`](.env.example) for all provider blocks.

Transcripts (reviewers):

```bash
make replay-all   # runs console --replay for each scenario/*.json
```

---

## Tests (CI)

- `go test ./...` — log phase ordering; book tool denies when `confirmed: false`; adapter tests with `httptest` + `testdata/uber/*.json`.
- No integration tests in default CI (needs secrets); optional `go test -tags=integration`.

---

## What we dropped vs earlier plan


| Removed                        | Replaced with                                                                                                        |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------- |
| Python / uv / pydantic         | Go + struct tags                                                                                                     |
| Custom Bubble Tea TUI          | **ADK `console`** per [command-line session options](https://adk.dev/runtime/command-line/#session-options)          |
| Custom `record` subcommand     | `**console --replay**`                                                                                               |
| MCP as required path           | **Optional**; `MarketplaceAdapter` is the plug boundary                                                              |
| Custom `ConfirmationGate`      | **ADK Tool Confirmation** in console                                                                                 |
| ADK `request_credential` in Go | **Self-managed** Uber OAuth file store; migrate when [adk-go#574](https://github.com/google/adk-go/issues/574) ships |
| `pytest` / `httpx`             | `go test` / `httptest`                                                                                               |


---

## Risks (48h)


| Risk                               | Mitigation                                                                                          |
| ---------------------------------- | --------------------------------------------------------------------------------------------------- |
| Go console flag names differ       | Hour 0: `CommandLineSyntax()` on `full.NewLauncher()`                                               |
| ADK + OpenCode tool-call quirks    | Hour 0 validate `deepseek-v4-pro`; retry tool JSON once                                             |
| ADK confirmation experimental      | Use `InMemorySession`; track [adk-go#587](https://github.com/google/adk-go/issues/587) event IDs    |
| ADK tool auth not in Go yet        | Self-managed Uber OAuth file store; watch [adk-go#574](https://github.com/google/adk-go/issues/574) |
| OpenCode Go rate/$ caps            | Default `deepseek-v4-pro`; override to `kimi-k2.5` or enable Zen balance fallback                   |
| Tool JSON errors on cheaper models | Retry once; switch to `deepseek-v4-pro` if using Flash                                              |
| `**request` scope not granted**    | Request Scopes + Ride Requests app; BD/support; `UBER_ADAPTER=deeplink` fallback                    |
| 48h slip on transcripts            | `record` early; full REST transcripts when scope lands                                              |


---

## Docs

`[docs/marketplace-swap.md](docs/marketplace-swap.md)` — swap `internal/adapters/`; **BookingService / ADK console unchanged**.

---

## Implementation order

1. Uber scope + OAuth + `doctor` + `UberRidersAdapter`
2. `BookingService` + action log + ADK function tools (`book_ride` with confirmation)
3. `main.go` + `full.NewLauncher()` → `**console`** with session flags
4. Five `scenarios/*.json` + `make replay-all` → commit `transcripts/`
5. README, tests, swap doc
6. *(Optional)* `ride-mcp`

