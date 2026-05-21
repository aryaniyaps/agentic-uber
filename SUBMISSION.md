# Submission checklist (for reviewers)

**~3 minute path** to verify the take-home without reading the whole tree.

## 1. Requirements map (30 seconds)

| Take-home item | Proof |
|----------------|-------|
| Platform adapter | `internal/adapters/adapter.go` + `MARKETPLACE` in `internal/platform/registry.go` |
| Agent tools + confirmation gates | `internal/agent/toolset.go` (`request_ride` / `cancel_ride` use ADK `toolconfirmation`) |
| Action log | `internal/actionlog/`, sample lines in `logs/runs/` (see below) |
| 5 transcripts | `docs/transcripts/1_happy_path.json` … `5_surge_edge_case.json` |
| 1-page swap writeup | `MARKETPLACE_SWAP.md` |

## 2. How Uber MCP is loaded (not Cursor)

```text
ADK web/console  →  ride_agent (Go function tools in internal/agent/toolset.go)
                 →  booking.Service  →  UberBrowserAdapter
                 →  exec: node ./mcp/uber-server/dist/index.js  (stdio MCP)
                 →  MCP tools: status, login, get_ride_options, request_ride, …
```

- **`.env`** drives the subprocess (`PLAYWRIGHT_MCP_COMMAND`, `PLAYWRIGHT_MCP_ARGS`).
- **`.cursor/mcp.json`** is optional for Cursor IDE only; the agent does not read it.
- **`go run ./cmd/agentic-uber doctor`** should report `playwright_mcp_connect_ok: true` after `npm run build` in `mcp/uber-server`.

## 3. Fast setup

```bash
git clone <repo-url> && cd agentic-uber
cp .env.example .env
# Edit: LLM key, UBER_BROWSER_SESSION_KEY (openssl rand -base64 32)

make build
cd mcp/uber-server && npm ci && npx patchright install chromium && npm run build && cd ../..

go run ./cmd/agentic-uber doctor
go run ./cmd/agentic-uber web -port 8080 webui api
# → http://localhost:8080/ui/
```

**Windows:** `powershell -ExecutionPolicy Bypass -File scripts\windows-setup.ps1` then `scripts\windows-run-web.ps1`.

**No Uber account / no live fares:** set `MARKETPLACE=deeplink` (needs `GOOGLE_MAPS_API_KEY`; deep links only).

## 4. What to read first (skip the rest)

| Read | Skip (dev-only) |
|------|-----------------|
| `README.md` (overview) | `.agents/skills/` — Cursor agent context, not runtime |
| `docs/transcripts/README.md` + the 5 JSON exports | `.cursor/plans/`, `.cursor/debug-*.log` |
| `logs/runs/20260521T052521Z.jsonl` and `20260521T054301Z.jsonl` | `mcp/uber-server/scripts/` — DOM probes, not used by `npm run build` |
| `MARKETPLACE_SWAP.md` | Fresh `logs/runs/*.jsonl` from your own runs (gitignored) |

## 5. Transcripts ↔ action logs

| Transcript | Scenario | Matching action log |
|------------|----------|---------------------|
| `1_happy_path.json` | Book cheapest ride | `logs/runs/20260521T052521Z.jsonl` (lines 1–12) |
| `2_cancellation.json` | Cancel after book | same file (lines 13–17) |
| `3_price_comparison.json` | Compare fares, no book | `logs/runs/20260521T054301Z.jsonl` (lines 3–11) |
| `4_bad_address.json` | Invalid addresses blocked | `20260521T052521Z.jsonl` (session `18fc8e00-…`) |
| `5_surge_edge_case.json` | `fare_updated` at confirm | `20260521T054301Z.jsonl` (lines 39–52) |

## 6. Smoke-test in the web UI

1. `status` → `login` if unauthenticated (CloakBrowser opens; no passwords in tool args).
2. `set_pickup` / `set_destination` → `get_ride_options`.
3. Confirm ride type + price in chat → `request_ride` → type **yes** when ADK asks.
4. Optional: `get_ride_status`, `cancel_ride`.

## 7. Tests

```bash
go test ./...
```

On Windows, `internal/auth` file-permission assertion is skipped (NTFS does not enforce Unix `0600`).
