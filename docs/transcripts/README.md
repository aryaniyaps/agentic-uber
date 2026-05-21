# Session transcripts

Exported **ADK web UI** session JSON from successful demo runs (`MARKETPLACE=uber-browser`, Playwright MCP + CloakBrowser). Each file is a full `ride_agent` event log (user messages, tool calls, tool responses, and model replies).

## Files

| File | Scenario | Route | Outcome | Pair with action log |
|------|----------|-------|---------|----------------------|
| [`1_happy_path.json`](1_happy_path.json) | End-to-end booking (cheapest ride) | Kotturpuram → Phoenix Marketcity, Velachery (Chennai) | `status` → `get_ride_options` → `request_ride` (ADK confirm) → **booked** Bike Saver @ ₹68.00 (`uber-web-4`) | [`logs/runs/20260521T052521Z.jsonl`](../../logs/runs/20260521T052521Z.jsonl) (session `6bb091bc-…`, lines 1–12) |
| [`2_cancellation.json`](2_cancellation.json) | Cancel after booking (continuation of happy path) | Same session as `1_happy_path` | User confirms cancel → `cancel_ride` → **cancelled** (`uber-web-1779341274252`) | Same file, lines 13–17 |
| [`3_price_comparision.json`](3_price_comparision.json) | Fare discovery / price comparison (no book) | Kotturpuram → Phoenix Marketcity Velachery | `status` → `set_route` → `get_ride_options` → lists **10 real INR fares** (cheapest Parcel Bike ₹67) | [`logs/runs/20260521T054301Z.jsonl`](../../logs/runs/20260521T054301Z.jsonl) (session `2b227f6f-…`, lines 3–11) |
| [`4_bad_address.json`](4_bad_address.json) | Invalid / non-resolvable addresses | Fictional UK + US street addresses (Evergreen Crescent → Willowridge Lane) | `set_pickup` / `set_destination` → `get_ride_options` **blocked** (route not validated); agent asks for a clearer pickup | [`logs/runs/20260521T052521Z.jsonl`](../../logs/runs/20260521T052521Z.jsonl) (session `18fc8e00-…`, lines 26–32: same addresses, `get_ride_options` / `discover_options` **failed**) |
| [`5_surge_edge_case.json`](5_surge_edge_case.json) | Surge / fare re-confirmation at booking time | Chennai Airport → Phoenix Marketcity Velachery | `status` → `set_route` → `get_ride_options` (cheapest **Uber Go AC** @ ₹149.00, `uber-web-1`) → `request_ride` (ADK confirm) → **`fare_updated`** (no second confirm / not booked in this export) | [`logs/runs/20260521T054301Z.jsonl`](../../logs/runs/20260521T054301Z.jsonl) (session `8fb0cf7e-…`, lines 39–52: `create_booking` / `request_ride` phase **`fare_updated`**) |

## How to read these exports

- **Format:** ADK web session export (JSON). Open in the ADK UI replay/import if available, or search for `"functionCall"` / `"text"` fields.
- **Session IDs:** `1_happy_path` and `2_cancellation` share web session `6bb091bc-0dfd-452e-9e8d-ee419bf296d0`. `3_price_comparision` uses `2b227f6f-…` on server run `20260521T054301Z`. `4_bad_address` exports web session `1a6800ca-…` (same server process as #3 for `status` only); the matching **tool audit** for the fictional-address route is in the earlier run `20260521T052521Z.jsonl`. `5_surge_edge_case` uses `8fb0cf7e-…` on the same server run `20260521T054301Z` (after other sessions in that JSONL file).
- **Surge demo (#5):** Listing showed `surge_multiplier: 1`; surge was detected when clicking **Request** on m.uber.com (`fare_updated`). A full book would need a second `request_ride` with `accept_surge=true` after the user approves the new price in chat.
- **Tool audit:** JSONL files live under [`logs/runs/`](../../logs/runs/). `status` in a transcript may point at the current server log path; use the table above to find the lines that match each scenario.

## Capture new transcripts

1. Run web UI: `scripts/windows-run-web.ps1` (or `go run ./cmd/agentic-uber web -port 8080 webui api`).
2. Complete a flow at http://localhost:8080/ui/ (`status` → `login` if needed → `set_pickup` → `set_destination` → `get_ride_options` → optional `request_ride` / `cancel_ride`).
3. Export the session from the ADK web UI and save as `NN-scenario-name.json` in this folder.
4. Add a row to the table above and note the `logs/runs/*.jsonl` file (and line range / session id) from the matching tool activity.

Name files by scenario when possible (e.g. `5_surge_edge_case.json`). Keep filenames lowercase with underscores or hyphens for consistency.
