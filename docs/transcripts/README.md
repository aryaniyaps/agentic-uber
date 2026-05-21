# Session transcripts

Exported **ADK web UI** session JSON from successful demo runs (`MARKETPLACE=uber-browser`, Playwright MCP + CloakBrowser). Each file is a full `ride_agent` event log (user messages, tool calls, tool responses, and model replies).

## Files

| File | Scenario | Route | Outcome | Pair with action log |
|------|----------|-------|---------|----------------------|
| [`1_happy_path.json`](1_happy_path.json) | End-to-end booking (cheapest ride) | Kotturpuram → Phoenix Marketcity, Velachery (Chennai) | `status` → `get_ride_options` → `request_ride` (ADK confirm) → **booked** Bike Saver @ ₹68.00 (`uber-web-4`) | [`logs/runs/20260521T052521Z.jsonl`](../../logs/runs/20260521T052521Z.jsonl) |
| [`2_cancellation.json`](2_cancellation.json) | Cancel after booking (continuation of happy path) | Same session as `1_happy_path` | User confirms cancel → `cancel_ride` → **cancelled** (`uber-web-1779341274252`) | Same as happy path |
| [`3_price_comparision.json`](3_price_comparision.json) | Fare discovery / price comparison (no book) | Kotturpuram → Phoenix Marketcity Velachery | `status` → `set_route` → `get_ride_options` → lists **10 real INR fares** (cheapest Parcel Bike ₹67) | [`logs/runs/20260521T054301Z.jsonl`](../../logs/runs/20260521T054301Z.jsonl) |
| [`4_bad_address.json`](4_bad_address.json) | Invalid / non-resolvable addresses | Fictional UK + US street addresses | `set_pickup` / `set_destination` → `get_ride_options` **blocked** (route not validated); agent asks user for a clearer pickup | Same as price comparison run |

## How to read these exports

- **Format:** ADK web session export (JSON). Open in the ADK UI replay/import if available, or search for `"functionCall"` / `"text"` fields.
- **Session IDs:** `1_happy_path` and `2_cancellation` share session `6bb091bc-0dfd-452e-9e8d-ee419bf296d0`; `3_price_comparision` and `4_bad_address` use separate web sessions on the same server run (`20260521T054301Z`).
- **Tool audit:** Correlate tool names and timestamps with the matching JSONL under [`logs/runs/`](../../logs/runs/) (`action_log_path` appears inside `status` tool responses in the JSON).

## Capture new transcripts

1. Run web UI: `scripts/windows-run-web.ps1` (or `go run ./cmd/agentic-uber web -port 8080 webui api`).
2. Complete a flow at http://localhost:8080/ui/ (`status` → `login` if needed → `set_pickup` → `set_destination` → `get_ride_options` → optional `request_ride` / `cancel_ride`).
3. Export the session from the ADK web UI and save as `NN-scenario-name.json` in this folder.
4. Add a row to the table above and note the `logs/runs/*.jsonl` file from the same process start.

Name files by scenario when possible (e.g. `5-surge-reconfirm.json`). Keep filenames lowercase with underscores or hyphens for consistency.
