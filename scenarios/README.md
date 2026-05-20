# Scenario flows

JSON files in this directory drive console/ADK scenario tests. Each file lists user queries the agent should handle using tools (not hard-coded scripts).

| File | Flow |
|------|------|
| `01_happy_path.json` | Route → options → confirm book → `get_ride_status` |
| `02_price_comparison.json` | Compare options; agent uses `summary.cheapest_option_id` / `fastest_option_id` |
| `03_bad_address.json` | Invalid addresses → clear error from MCP (`Address not recognized`) |
| `04_surge_edge.json` | Surge detected in fares; Playwright dismisses surge/pricing dialogs on book |
| `05_cancellation.json` | Book → `cancel_ride` with confirmation |

Browser automation uses **m.uber.com** (combobox route entry, Activity/active-trip tracking). Surge popups are handled via Playwright role/text selectors in `mcp/uber-server/src/uber-web-flow.ts`.
