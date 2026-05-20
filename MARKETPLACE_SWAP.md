# swapping uber for lyft / zocdoc (and what dies first)

For our project the idea was always "marketplace adapter" not "uber forever." The actual seam is `MarketplaceAdapter` in `internal/adapters/adapter.go` — resolve location, list options, create/get/cancel booking. `booking.Service` talks to that interface and the ADK tools call the service. `MARKETPLACE` in env picks the impl in `platform/registry.go` (right now only `uber`, `uber-browser`, `deeplink`).

So swapping is *supposed* to be: write `lyft_riders.go` (or whatever), implement the five methods, add a `case "lyft":` in the registry, point auth at a new token file. Geocoding already goes through Google and is not uber-specific which is nice.

## lyft (closest to what we have)

Lyft is basically the same shape as uber — rides, pickup/dropoff, fare tiers, surge-ish pricing. I'd probably copy `uber_riders.go` and swap endpoints + oauth. Riders API style if they give you one, or browser scrape like `uber-browser` if not.

Steps I'd do:

1. New adapter package implementing `MarketplaceAdapter` (+ `AuthCapable` if oauth).
2. Register in `NewMarketplaceAdapterFromEnv`.
3. Change agent prompt in `internal/agent/build.go` — it literally says "Agentic Uber" and "m.uber.com fares only".
4. Tool descriptions in `toolset.go` — every description mentions Uber / Playwright / m.uber.com. LLM will still call tools but it'll get confused and tell users to log into uber.
5. If browser path: fork `mcp/uber-server` or generalize it. All the CSS selectors and flows are m.uber.com. That's the painful part not the Go interface.

Optional capabilities (`AuthBootstrapCapable`, `ImportCookiesCapable`, `RideHistoryCapable`) — booking service returns "not supported" if missing. Fine for v1 but users will notice ride history just breaks.

## zocdoc (different problem)

Zocdoc isn't a ride. Our `domain.RideOption` / `Booking` model is pickup → dropoff → product → book. Appointments are provider + slot + insurance + reason for visit. You *could* hack it (treat "dropoff" as clinic address, "UberX" as "dermatology 2:30pm") but the adapter interface stops making sense and half the tools (`set_pickup`, surge, etc.) are nonsense.

You'd need either a second domain (appointments) + second agent, or redesign the interface to something generic like `SearchOfferings` / `CreateReservation`. Way more than env swap.

## what breaks first in prod

Ordered by how fast a real user hits it:

1. **LLM instructions + tool docs** — still says Uber everywhere. Agent will run `login` for uber when marketplace is lyft. Doesn't crash; just wrong UX and failed auth loops. This is the first thing I'd fix after the adapter compiles.
2. **Auth** — `UBER_TOKEN_FILE`, oauth client ids, cookie paths under `~/.striderlabs/uber/`. Lyft needs its own token store and oauth app approval. Zocdoc might be session cookies + MFA. First *hard* failure is usually 401 on first API call or browser login timeout.
3. **Browser automation** (if you use that path) — selectors on m.uber.com. One UI A/B test and `get_ride_options` returns empty or stale prices. We already saw this with fare scraping; new marketplace = new brittle DOM. This breaks silently (empty options) more often than with a loud stack trace.
4. `**AssertRealUberWebMarketplace()*`* — `get_ride_options` / `request_ride` explicitly guard on uber-browser. New marketplace won't pass unless you rename/generalize that check.
5. **Product IDs and booking** — option ids like `uber-web-4`, ride types "UberX". `request_ride` matching in toolset assumes that naming. Wrong id → book fails after user already confirmed price.
6. **Confirmation / surge flow** — tuned for uber fare_updated + accept_surge. Other marketplaces might change price at checkout differently; our action log phases might not match.
7. **Deeplink fallback** — `deeplink` adapter builds uber URLs. Fine as uber-only escape hatch, useless for lyft/zocdoc unless you add theirs.

Stuff that probably *won't* break day one: action log JSONL, ADK console launcher, geocoding (as long as google key is set), in-memory sessions.

## bottom line

Lyft = new adapter + auth + de-uber the agent strings + rebuild or fork browser MCP. Maybe a week if API access is easy, longer if you're scraping.

Zocdoc = don't pretend it's a ride adapter. Plan a new domain model or a separate agent.

The interface is real but the repo is still emotionally married to uber — prompts, tools, mcp server name, env var prefixes. Production dies on auth and browser selectors before it dies on Go compile errors.