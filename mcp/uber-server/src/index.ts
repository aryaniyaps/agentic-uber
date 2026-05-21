#!/usr/bin/env node
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import {
  CallToolRequestSchema,
  ListToolsRequestSchema,
} from "@modelcontextprotocol/sdk/types.js";
import { BrowserContext, Page } from "patchright";
import {
  withPage,
  withLoginPage,
  saveSessionCookies,
  navigationTimeoutMs,
  bookingTimeoutMs,
  closeBrowser,
  forceCloseBrowser,
  beginLoginFlow,
  endLoginFlow,
} from "./browser.js";
import {
  cancelActiveRide,
  fillRouteOnUberWeb,
  validateLocationOnUberWeb,
  navigateToActiveTrip,
  parseFareCents,
  acceptSurgeAndConfirmRide,
  parseOptionIndex,
  probeRequestForSurgeUpdate,
  scrapeFareCardsFromPage,
  scrapeTripStatus,
  selectRideProduct,
  prepareProductSelectionForRequest,
  detectPageSurge,
  verifyActiveTripAfterRequest,
  waitForRideOptionRows,
} from "./uber-web-flow.js";
import {
  isLoggedIn,
  loadAuth,
  saveAuth,
  clearCookies,
  saveRoute,
  loadRoute,
  clearRoute,
} from "./session.js";

// ─── Server setup ─────────────────────────────────────────────────────────────

const server = new Server(
  { name: "uber", version: "0.1.0" },
  { capabilities: { tools: {} } }
);

// ─── Tool definitions ─────────────────────────────────────────────────────────

server.setRequestHandler(ListToolsRequestSchema, async () => ({
  tools: [
    {
      name: "status",
      description: "Check Uber authentication and session status, including current pickup/destination if set",
      inputSchema: { type: "object", properties: {}, required: [] },
    },
    {
      name: "login",
      description:
        "Open Uber browser authentication, let the user sign in manually, and persist session cookies. This tool never accepts username/password.",
      inputSchema: {
        type: "object",
        properties: {
          headless: {
            type: "boolean",
            description:
              "Run browser in headless mode (default: false). Keep false for interactive browser sign-in.",
          },
          wait_seconds: {
            type: "number",
            description:
              "How long to wait for interactive browser login completion before timing out (default: 180 seconds).",
          },
        },
        required: [],
      },
    },
    {
      name: "logout",
      description: "Clear Uber session and stored cookies",
      inputSchema: { type: "object", properties: {}, required: [] },
    },
    {
      name: "close_browser",
      description: "Close the headful CloakBrowser window after login completes",
      inputSchema: { type: "object", properties: {}, required: [] },
    },
    {
      name: "set_pickup",
      description: "Set the pickup location for a ride request",
      inputSchema: {
        type: "object",
        properties: {
          address: {
            type: "string",
            description: "Pickup address (e.g., '123 Main St, New York, NY' or 'JFK Airport')",
          },
        },
        required: ["address"],
      },
    },
    {
      name: "set_destination",
      description: "Set the destination for a ride request",
      inputSchema: {
        type: "object",
        properties: {
          address: {
            type: "string",
            description: "Destination address (e.g., '456 Park Ave, New York, NY' or 'LaGuardia Airport')",
          },
        },
        required: ["address"],
      },
    },
    {
      name: "get_fare_estimate",
      description:
        "Get fare estimates for all available ride types between the current pickup and destination. Requires pickup and destination to be set first.",
      inputSchema: {
        type: "object",
        properties: {
          pickup: {
            type: "string",
            description: "Override pickup address (optional, uses stored pickup if not provided)",
          },
          destination: {
            type: "string",
            description: "Override destination address (optional, uses stored destination if not provided)",
          },
          headless: {
            type: "boolean",
            description: "Run browser in headless mode (default: true)",
          },
        },
      },
    },
    {
      name: "get_ride_options",
      description:
        "Get available ride types (UberX, Comfort, XL, Black, etc.) with pricing and ETAs for the current route.",
      inputSchema: {
        type: "object",
        properties: {
          pickup: {
            type: "string",
            description: "Override pickup address (optional)",
          },
          destination: {
            type: "string",
            description: "Override destination address (optional)",
          },
          headless: {
            type: "boolean",
            description: "Run browser in headless mode (default: true)",
          },
        },
      },
    },
    {
      name: "request_ride",
      description:
        "Request an Uber ride. Returns a confirmation prompt — does NOT automatically confirm the ride. Requires login and pickup/destination to be set.",
      inputSchema: {
        type: "object",
        properties: {
          ride_type: {
            type: "string",
            description: "Ride type to request (e.g., 'UberX', 'Comfort', 'XL', 'Black'). Defaults to UberX.",
          },
          option_id: {
            type: "string",
            description: "Option id from get_ride_options (e.g. uber-web-2). Preferred over ride_type when set.",
          },
          confirm: {
            type: "boolean",
            description: "Set true to actually confirm and place the ride request. Default false (preview only).",
          },
          accept_surge: {
            type: "boolean",
            description:
              "Set true only after the user re-confirms an updated surge fare (status fare_updated). Accepts surge dialogs and completes booking.",
          },
          headless: {
            type: "boolean",
            description: "Run browser in headless mode (default: true)",
          },
        },
      },
    },
    {
      name: "get_ride_status",
      description: "Get the status of your current or most recent Uber ride",
      inputSchema: {
        type: "object",
        properties: {
          headless: {
            type: "boolean",
            description: "Run browser in headless mode (default: true)",
          },
        },
      },
    },
    {
      name: "cancel_ride",
      description: "Cancel a pending or active Uber ride request",
      inputSchema: {
        type: "object",
        properties: {
          confirm: {
            type: "boolean",
            description: "Set true to confirm cancellation. Default false (shows cancellation info only).",
          },
          headless: {
            type: "boolean",
            description: "Run browser in headless mode (default: true)",
          },
        },
      },
    },
    {
      name: "get_ride_history",
      description: "Get recent Uber ride history",
      inputSchema: {
        type: "object",
        properties: {
          limit: {
            type: "number",
            description: "Number of recent trips to return (default: 10)",
          },
          headless: {
            type: "boolean",
            description: "Run browser in headless mode (default: true)",
          },
        },
      },
    },
  ],
}));

// ─── Tool handlers ─────────────────────────────────────────────────────────────

server.setRequestHandler(CallToolRequestSchema, async (request) => {
  const { name, arguments: args } = request.params;
  const a = (args ?? {}) as Record<string, unknown>;

  try {
    switch (name) {
      case "status":
        return await handleStatus();
      case "login":
        return await handleLogin(
          a.headless === true,
          (a.wait_seconds as number | undefined) ?? 180
        );
      case "logout":
        return await handleLogout();
      case "close_browser":
        return await handleCloseBrowser();
      case "set_pickup":
        return await handleSetPickup(a.address as string);
      case "set_destination":
        return await handleSetDestination(a.address as string);
      case "get_fare_estimate":
        return await handleGetFareEstimate(
          a.pickup as string | undefined,
          a.destination as string | undefined,
          a.headless !== false
        );
      case "get_ride_options":
        return await handleGetRideOptions(
          a.pickup as string | undefined,
          a.destination as string | undefined,
          a.headless !== false
        );
      case "request_ride":
        return await handleRequestRide(
          (a.ride_type as string | undefined) ?? "UberX",
          a.option_id as string | undefined,
          a.confirm === true,
          a.accept_surge === true,
          a.headless !== false
        );
      case "get_ride_status":
        return await handleGetRideStatus(a.headless !== false);
      case "cancel_ride":
        return await handleCancelRide(a.confirm === true, a.headless !== false);
      case "get_ride_history":
        return await handleGetRideHistory(
          (a.limit as number | undefined) ?? 10,
          a.headless !== false
        );
      default:
        return err(`Unknown tool: ${name}`);
    }
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    return err(`Tool '${name}' failed: ${msg}`);
  }
});

// ─── Handler implementations ───────────────────────────────────────────────────

function authPollIntervalMs(): number {
  const raw = process.env.UBER_BROWSER_AUTH_POLL_INTERVAL_MS;
  if (!raw) return 500;
  const n = Number(raw);
  if (!Number.isFinite(n) || n < 250) return 500;
  return Math.min(n, 5000);
}

function postLoginGraceMs(): number {
  const raw = process.env.UBER_BROWSER_POST_LOGIN_GRACE_MS?.trim();
  if (raw) {
    const n = Number.parseInt(raw, 10);
    if (Number.isFinite(n) && n >= 0) {
      return Math.min(n, 30_000);
    }
  }
  return 5000;
}

function sleepMs(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function isPageUsable(page: Page): boolean {
  try {
    return !page.isClosed();
  } catch {
    return false;
  }
}

function livePages(ctx: BrowserContext): Page[] {
  return ctx.pages().filter(isPageUsable);
}

async function safePageQuery(
  page: Page,
  selector: string
): Promise<Awaited<ReturnType<Page["$"]>>> {
  if (!isPageUsable(page)) {
    return null;
  }
  try {
    return await page.$(selector);
  } catch {
    return null;
  }
}

async function handleStatus() {
  const loggedIn = isLoggedIn();
  const auth = loadAuth();
  const route = loadRoute();

  if (!loggedIn) {
    return okJSON({
      authenticated: false,
      message:
        "Not logged in. Use the `login` tool to authenticate with your Uber account.",
    });
  }

  const lines = [
    `Logged in as: ${auth?.identifier ?? "unknown"}`,
    `Name: ${auth?.name ?? "unknown"}`,
    `Session established: ${auth?.loggedInAt ?? "unknown"}`,
  ];

  if (route?.pickup || route?.destination) {
    lines.push("");
    lines.push("Current route:");
    if (route.pickup) lines.push(`  Pickup: ${route.pickup}`);
    if (route.destination) lines.push(`  Destination: ${route.destination}`);
  } else {
    lines.push("\nNo route set. Use `set_pickup` and `set_destination` to plan a ride.");
  }

  return okJSON({
    authenticated: true,
    identifier: auth?.identifier,
    name: auth?.name,
    logged_in_at: auth?.loggedInAt,
    pickup: route?.pickup,
    destination: route?.destination,
    message: lines.join("\n"),
  });
}

async function handleCloseBrowser() {
  await closeBrowser();
  return okJSON({ closed: true, message: "Browser closed." });
}

async function finishLoginSuccess(page: Page, already = false) {
  const existing = loadAuth();
  const name = (await extractDisplayName(page)) ?? existing?.name;
  await saveSessionCookies();
  saveAuth({
    identifier: existing?.identifier ?? "browser-auth",
    loggedInAt: new Date().toISOString(),
    name,
  });
  const prefix = already ? "Already authenticated" : "Successfully authenticated";
  return okJSON({
    authenticated: true,
    message: `${prefix}${name ? ` as ${name}` : ""}. Browser session saved.`,
  });
}

async function waitForInteractiveLogin(
  page: Page,
  waitSeconds: number
): Promise<ReturnType<typeof okJSON> | null> {
  const pollMs = authPollIntervalMs();
  const deadline = Date.now() + waitSeconds * 1000;
  const ctx = page.context();

  while (Date.now() < deadline) {
    if (isLoggedIn()) {
      const verified = await verifyRideSessionOnAnyPage(ctx);
      if (verified) {
        return await finishLoginSuccess(verified, true);
      }
    }

    for (const p of livePages(ctx)) {
      if (await appearsLoggedIn(p)) {
        const verified = await verifyRideSession(p);
        if (verified) {
          return await finishLoginSuccess(verified);
        }
      }
    }

    await sleepMs(pollMs);
  }
  return null;
}

async function verifyRideSessionOnAnyPage(ctx: BrowserContext): Promise<Page | null> {
  for (const p of livePages(ctx)) {
    const verified = await verifyRideSession(p);
    if (verified) {
      return verified;
    }
  }
  return null;
}

/** Confirms cookies work for m.uber.com ride flows (not only auth.uber.com). */
async function verifyRideSession(page: Page): Promise<Page | null> {
  if (!isPageUsable(page)) {
    return null;
  }
  try {
    await page.goto("https://m.uber.com/go/home", {
      waitUntil: "domcontentloaded",
      timeout: navigationTimeoutMs(),
    });
    await sleepMs(2000);
    const url = page.url().toLowerCase();
    if (url.includes("auth.uber.com")) {
      return null;
    }
    if (url.includes("/login") || url.includes("login-redirect")) {
      return null;
    }
    if (await appearsLoggedIn(page)) {
      return page;
    }
  } catch {
    return null;
  }
  return null;
}

async function handleLogin(headless: boolean, waitSeconds: number) {
  if (waitSeconds < 30) {
    waitSeconds = 30;
  }

  beginLoginFlow();
  try {
    // Relaunch headful CloakBrowser (never reuse a headless instance for sign-in).
    if (!headless) {
      await forceCloseBrowser();
    }

    const result = await withLoginPage(async (page: Page) => {
      const navTimeout = navigationTimeoutMs();

      await page.goto("https://riders.uber.com/", {
        waitUntil: "domcontentloaded",
        timeout: navTimeout,
      });
      await sleepMs(1500);
      if (await appearsLoggedIn(page)) {
        const verified = await verifyRideSession(page);
        if (verified) {
          return await finishLoginSuccess(verified, true);
        }
      }

      await page.goto("https://auth.uber.com/v2/", {
        waitUntil: "domcontentloaded",
        timeout: navTimeout,
      });

      const completed = await waitForInteractiveLogin(page, waitSeconds);
      if (completed) {
        return completed;
      }

      return err(
        `Interactive login not completed before timeout (${waitSeconds}s). Re-run login with headless=false and finish sign-in in the browser window.`
      );
    }, headless);

    if (!headless && !("isError" in result && result.isError)) {
      await sleepMs(postLoginGraceMs());
    }
    return result;
  } finally {
    endLoginFlow();
    if (!headless) {
      try {
        await forceCloseBrowser();
      } catch {
        // ignore shutdown races after successful login
      }
    }
  }
}

async function hasUberSessionCookies(page: Page): Promise<boolean> {
  try {
    const cookies = await page.context().cookies();
    return cookies.some((c) => {
      const domain = (c.domain || "").toLowerCase();
      if (!domain.includes("uber.com")) {
        return false;
      }
      const name = c.name.toLowerCase();
      if (["sid", "csid", "jwt-session", "smeta", "x-uber-session"].includes(name)) {
        return (c.value || "").length > 0;
      }
      return name.includes("session") && (c.value || "").length > 8;
    });
  } catch {
    return false;
  }
}

async function pageShowsSignIn(page: Page): Promise<boolean> {
  const signIn = await safePageQuery(
    page,
    'a:has-text("Sign in"), button:has-text("Sign in")'
  );
  if (!signIn) {
    return false;
  }
  return signIn.isVisible().catch(() => false);
}

async function appearsLoggedIn(page: Page): Promise<boolean> {
  if (!isPageUsable(page)) {
    return false;
  }

  let url = "";
  try {
    url = page.url().toLowerCase();
  } catch {
    return false;
  }

  if (url.includes("auth.uber.com")) {
    return false;
  }

  if (url.includes("riders.uber.com") && !url.includes("login") && !url.includes("/auth")) {
    return true;
  }
  if (
    url.includes("m.uber.com") &&
    !url.includes("login") &&
    !url.includes("login-redirect")
  ) {
    return true;
  }
  if (url.includes("uber.com/go/") && !url.includes("login")) {
    return true;
  }

  if (await pageShowsSignIn(page)) {
    return false;
  }

  const accountMarker = await safePageQuery(
    page,
    '[data-testid="user-name"], [class*="UserName"], [class*="account"], [aria-label*="Account"]'
  );
  return accountMarker !== null;
}

async function extractDisplayName(page: Page): Promise<string | undefined> {
  const nameEl = await safePageQuery(
    page,
    '[data-testid="user-name"], [class*="UserName"], [class*="firstName"]'
  );
  const text = (await nameEl?.textContent())?.trim();
  return text && text.length > 0 ? text : undefined;
}

async function handleLogout() {
  clearCookies();
  clearRoute();
  return ok("Logged out. Session cookies and route cleared.");
}

async function handleSetPickup(address: string) {
  const addr = (address ?? "").trim();
  if (!addr) return err("address is required");
  if (!isLoggedIn()) {
    return err(
      "Not logged in. Use the `login` tool first — location validation requires an authenticated Uber session."
    );
  }
  try {
    await withPage(async (page) => {
      await validateLocationOnUberWeb(page, "pickup", addr);
    });
    saveRoute({ pickup: addr });
    return ok(`Pickup validated on m.uber.com: ${addr}`);
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    return err(msg);
  }
}

async function handleSetDestination(address: string) {
  const addr = (address ?? "").trim();
  if (!addr) return err("address is required");
  if (!isLoggedIn()) {
    return err(
      "Not logged in. Use the `login` tool first — location validation requires an authenticated Uber session."
    );
  }
  try {
    await withPage(async (page) => {
      await validateLocationOnUberWeb(page, "destination", addr);
    });
    saveRoute({ destination: addr });
    return ok(`Destination validated on m.uber.com: ${addr}`);
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    return err(msg);
  }
}

async function clickFirstVisibleOrEnter(
  page: Page,
  selector: string,
  fallbackInput: { press(key: string): Promise<void> }
) {
  const matches = await page.$$(selector);
  for (const match of matches) {
    if (!(await match.isVisible().catch(() => false))) {
      continue;
    }
    await match.click();
    return;
  }
  await fallbackInput.press("Enter");
}

async function clickFirstVisible(page: Page, selector: string): Promise<boolean> {
  const matches = await page.$$(selector);
  for (const match of matches) {
    if (!(await match.isVisible().catch(() => false))) {
      continue;
    }
    await match.click();
    return true;
  }
  return false;
}

function isPreviewOption(option: { option_id?: string; product?: string }): boolean {
  const id = (option.option_id ?? "").toLowerCase();
  const product = (option.product ?? "").toLowerCase();
  return id.includes("preview") || product.includes("preview");
}

async function handleGetFareEstimate(
  pickupOverride?: string,
  destinationOverride?: string,
  headless = true
) {
  const route = loadRoute() ?? {};
  const pickup = pickupOverride ?? route.pickup;
  const destination = destinationOverride ?? route.destination;

  if (!pickup) {
    return err(
      "No pickup location set. Use `set_pickup` first or provide pickup parameter."
    );
  }
  if (!destination) {
    return err(
      "No destination set. Use `set_destination` first or provide destination parameter."
    );
  }
  if (!isLoggedIn()) {
    return err(
      "Not logged in. Use the `login` tool first — real fare estimates require an authenticated Uber session."
    );
  }

  return withPage(async (page: Page) => {
    await fillRouteOnUberWeb(page, pickup, destination);
    await page.waitForTimeout(2000);

    const fares = await scrapeFareCardsFromPage(page);
    if (fares.length === 0 || fares.every((f) => !f.type && !f.price)) {
      return err(
        `Could not read priced ride options from Uber (${page.url()}). Run login, then set pickup/destination and retry.`
      );
    }

    const pageSurge = await detectPageSurge(page);

    const options = fares
      .map((f, i) => ({
        option_id: `uber-web-${i + 1}`,
        product: f.type || f.description || "Uber",
        currency: f.price?.includes("₹") ? "INR" : "USD",
        estimate_cents: parseFareCents(f.price),
        fare_text: f.price || "",
        eta_seconds: 0,
        surge_multiplier: Math.max(
          f.surge_multiplier ?? 1,
          pageSurge > 1 ? pageSurge : 1
        ),
      }))
      .filter((option) => (option.product || option.fare_text) && !isPreviewOption(option))
      .filter((option) => option.estimate_cents > 0 || (option.fare_text?.trim().length ?? 0) > 0);

    if (options.length === 0) {
      return err(
        `Uber did not expose parseable fares for this route (${page.url()}). No mock or placeholder fares are returned — run login, then set pickup/destination and retry.`
      );
    }
    const priced = options.filter((o) => o.estimate_cents > 0);
    if (priced.length === 0) {
      return err(
        `Scraped ride rows on ${page.url()} had no parseable prices. Refine addresses or retry after login.`
      );
    }

    let highestSurge = 1;
    for (const opt of options) {
      if (opt.surge_multiplier > highestSurge) highestSurge = opt.surge_multiplier;
    }

    return okJSON({
      options,
      summary: {
        count: options.length,
        page_url: page.url(),
        highest_surge_multiplier: highestSurge,
        has_surge_pricing: highestSurge > 1.01,
      },
    });
  }, headless);
}

async function handleGetRideOptions(
  pickupOverride?: string,
  destinationOverride?: string,
  headless = true
) {
  // get_ride_options uses the same flow as get_fare_estimate
  // but focuses on ride types. Reuse the fare estimate logic.
  return handleGetFareEstimate(pickupOverride, destinationOverride, headless);
}

function bookingRef(): string {
  return `uber-web-${Date.now()}`;
}

async function finishBookingAfterRequestClick(
  page: Page,
  base: Record<string, unknown>,
  requestButtonText?: string
) {
  const verified = await verifyActiveTripAfterRequest(page, bookingTimeoutMs());
  const payload: Record<string, unknown> = {
    ...base,
    request_button: requestButtonText ?? "",
    verified_on_uber: verified.has_active_ride,
    page_url: verified.page_url ?? page.url(),
  };
  if (verified.has_active_ride) {
    return okJSON({
      ...payload,
      status: "booked",
      request_id: bookingRef(),
      trip_status: verified.status,
      driver: verified.driver ?? "",
      vehicle: verified.vehicle ?? "",
      eta: verified.eta ?? "",
      message:
        "Ride confirmed on m.uber.com (active trip detected). request_id is an internal automation reference, not Uber's trip UUID.",
    });
  }
  return okJSON({
    ...payload,
    status: "manual_action_required",
    request_id: bookingRef(),
    message:
      "Request button was clicked but no active trip appeared on m.uber.com. Finish payment or confirmation in the browser (set headless=false or UBER_MCP_PERSIST_PAGE=true), then check Activity or ask for ride status.",
  });
}

async function handleRequestRide(
  rideType = "UberX",
  optionId?: string,
  confirm = false,
  acceptSurge = false,
  headless = true
) {
  if (!isLoggedIn()) {
    return err("Not logged in. Use the `login` tool first.");
  }

  const route = loadRoute() ?? {};
  const pickup = route.pickup;
  const destination = route.destination;

  if (!pickup) {
    return err("No pickup location set. Use `set_pickup` first.");
  }
  if (!destination) {
    return err("No destination set. Use `set_destination` first.");
  }

  const resolvedOptionId = optionId ?? (parseOptionIndex(rideType) !== null ? rideType : undefined);

  if (!confirm) {
    return okJSON({
      status: "preview_only",
      ride_type: rideType,
      option_id: resolvedOptionId,
      pickup,
      destination,
      next_step: "Call request_ride with confirm=true to place this ride request.",
    });
  }

  return withPage(async (page: Page) => {
    await fillRouteOnUberWeb(page, pickup, destination);
    await page.waitForTimeout(2000);

    if (!(await waitForRideOptionRows(page))) {
      return okJSON({
        status: "manual_action_required",
        ride_type: rideType,
        option_id: resolvedOptionId,
        pickup,
        destination,
        page_url: page.url(),
        message:
          "Ride options did not appear after Search. Retry or run with headless=false to complete the flow in the browser.",
      });
    }

    const selection = await prepareProductSelectionForRequest(
      page,
      rideType,
      resolvedOptionId
    );
    if (!selection.selected) {
      return okJSON({
        status: "manual_action_required",
        ride_type: rideType,
        option_id: resolvedOptionId,
        pickup,
        destination,
        page_url: page.url(),
        message: `Could not select ride option ${resolvedOptionId ?? rideType} on the fare list.`,
      });
    }
    await page.waitForTimeout(1000);

    const fareInfo = await page.evaluate(() => {
      const priceEl = document.querySelector(
        '[class*="fare"], [class*="Price"], [class*="price"], [data-testid*="price"]'
      );
      const etaEl = document.querySelector('[class*="eta"], [class*="ETA"], [class*="time"]');
      return {
        price: priceEl?.textContent?.trim() ?? "",
        eta: etaEl?.textContent?.trim() ?? "",
      };
    });
    const currency = fareInfo.price.includes("₹") ? "INR" : "USD";
    const originalCents = parseFareCents(fareInfo.price);

    const routeBase = {
      ride_type: rideType,
      option_id: resolvedOptionId,
      product_label: selection.label,
      pickup,
      destination,
      currency,
      eta: fareInfo.eta,
    };

    if (acceptSurge) {
      const accepted = await acceptSurgeAndConfirmRide(page);
      if (!accepted.clicked) {
        return okJSON({
          status: "manual_action_required",
          ...routeBase,
          page_url: page.url(),
          message:
            `Could not click a product Request button (e.g. Request ${selection.label}). Run headless=false to finish in the browser.`,
        });
      }
      const priceCents = accepted.price_cents > 0 ? accepted.price_cents : originalCents;
      return finishBookingAfterRequestClick(page, {
        ...routeBase,
        price_cents: priceCents,
        original_estimate_cents: originalCents,
        updated_price_cents: priceCents,
        surge_multiplier: accepted.surge_multiplier,
        surge_accepted: true,
      });
    }

    const probe = await probeRequestForSurgeUpdate(
      page,
      originalCents,
      fareInfo.price,
      selection.label
    );
    if (probe.outcome === "not_clicked") {
      return okJSON({
        status: "manual_action_required",
        ...routeBase,
        estimated_fare: fareInfo.price,
        page_url: page.url(),
        message:
          `Could not find Request button for "${selection.label}" (expected labels like Request ${selection.label} or Request Uber Go). Run headless=false to finish in the browser.`,
      });
    }

    if (probe.outcome === "fare_updated") {
      return okJSON({
        status: "fare_updated",
        ...routeBase,
        original_estimate_cents: probe.original_estimate_cents,
        updated_price_cents: probe.updated_price_cents,
        updated_fare_text: probe.updated_fare_text,
        surge_multiplier: probe.surge_multiplier,
        dialog_text: probe.dialog_text,
        page_url: page.url(),
        message:
          "Fares increased due to surge. Tell the user the new price and get re-confirmation before calling request_ride with accept_surge=true.",
        next_step:
          "After user approves the updated fare, call request_ride with confirm=true and accept_surge=true.",
      });
    }

    if (probe.wizard_blocked === "payment_method_required") {
      return okJSON({
        status: "manual_action_required",
        ...routeBase,
        wizard_steps: probe.wizard_steps,
        page_url: page.url(),
        message:
          "Uber requires a payment method on m.uber.com before this trip can be requested. Open the browser (headless=false), add a card, then retry request_ride.",
      });
    }

    if (probe.wizard_blocked && probe.wizard_blocked !== "wizard_incomplete") {
      return okJSON({
        status: "manual_action_required",
        ...routeBase,
        wizard_steps: probe.wizard_steps,
        wizard_blocked: probe.wizard_blocked,
        page_url: page.url(),
        message: `Booking did not complete on Uber: ${probe.wizard_blocked}. Finish remaining steps in the browser (headless=false).`,
      });
    }

    const priceCents = probe.price_cents > 0 ? probe.price_cents : originalCents;
    return finishBookingAfterRequestClick(
      page,
      {
        ...routeBase,
        price_cents: priceCents,
        surge_multiplier: probe.surge_multiplier,
        wizard_steps: probe.wizard_steps,
      },
      probe.request_button_text
    );
  }, headless);
}

async function handleGetRideStatus(headless = true) {
  if (!isLoggedIn()) {
    return err("Not logged in. Use the `login` tool first.");
  }

  return withPage(async (page: Page) => {
    await navigateToActiveTrip(page);
    const trip = await scrapeTripStatus(page);

    if (!trip.has_active_ride) {
      return okJSON({
        status: "no_active_ride",
        has_active_ride: false,
        message: "No active ride found on m.uber.com.",
        page_url: trip.page_url,
      });
    }

    return okJSON({
      status: trip.status || "active",
      has_active_ride: true,
      driver: trip.driver,
      vehicle: trip.vehicle,
      eta: trip.eta,
      currency: trip.currency,
      price_cents: trip.price_cents,
      page_url: trip.page_url,
    });
  }, headless);
}

async function handleCancelRide(confirm = false, headless = true) {
  if (!isLoggedIn()) {
    return err("Not logged in. Use the `login` tool first.");
  }

  if (!confirm) {
    return okJSON({
      status: "preview_only",
      next_step: "Call cancel_ride with confirm=true to proceed with cancellation.",
      message:
        "This will cancel your current pending or active ride. A fee may apply if a driver was assigned.",
    });
  }

  return withPage(async (page: Page) => {
    const result = await cancelActiveRide(page);
    if (!result.cancelled) {
      return err(result.message);
    }
    return okJSON({
      status: "cancelled",
      cancel_reason: "user_requested",
      message: result.message,
      page_url: page.url(),
    });
  }, headless);
}

async function handleGetRideHistory(limit = 10, headless = true) {
  if (!isLoggedIn()) {
    return err("Not logged in. Use the `login` tool first.");
  }

  return withPage(async (page: Page) => {
    await page.goto("https://riders.uber.com/trips", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(3000);

    try {
      await page.waitForSelector(
        '[data-testid="trip-card"], [class*="TripCard"], [class*="tripCard"], [class*="HistoryItem"]',
        { timeout: 15000 }
      );
    } catch {
      // Page may have loaded differently — try to get whatever content is there
      const pageText = await page.evaluate(() => {
        const main = document.querySelector("main, [role='main'], #app");
        return main?.textContent?.trim().slice(0, 1500) ?? "";
      });

      if (pageText) {
        return ok(`Ride history page content:\n\n${pageText}`);
      }
      return err("Failed to load ride history. Make sure you are logged in.");
    }

    const trips = await page.evaluate((limit: number) => {
      const tripEls = Array.from(
        document.querySelectorAll(
          '[data-testid="trip-card"], [class*="TripCard"], [class*="tripCard"], [class*="HistoryItem"], [class*="trip-list"] li'
        )
      ).slice(0, limit);

      return tripEls.map((el) => {
        const date =
          el.querySelector('[class*="date"], [class*="Date"], time')
            ?.textContent?.trim() ?? "";
        const pickup =
          el.querySelector('[class*="pickup"], [class*="Pickup"], [data-testid="pickup"]')
            ?.textContent?.trim() ?? "";
        const destination =
          el.querySelector('[class*="destination"], [class*="Destination"], [data-testid="destination"]')
            ?.textContent?.trim() ?? "";
        const fare =
          el.querySelector('[class*="fare"], [class*="Fare"], [class*="price"], [class*="Price"]')
            ?.textContent?.trim() ?? "";
        const rideType =
          el.querySelector('[class*="productName"], [class*="ProductName"], [class*="rideType"]')
            ?.textContent?.trim() ?? "";
        const status =
          el.querySelector('[class*="status"], [class*="Status"]')
            ?.textContent?.trim() ?? "";

        // Fallback to full card text
        const fullText = el.textContent?.trim().slice(0, 200) ?? "";

        return { date, pickup, destination, fare, rideType, status, fullText };
      });
    }, limit);

    if (trips.length === 0) {
      return ok("No ride history found.");
    }

    const lines = [`**Ride History (${trips.length} trip${trips.length !== 1 ? "s" : ""})**\n`];
    trips.forEach((trip: { date?: string; pickup?: string; destination?: string; fare?: string; rideType?: string; status?: string; fullText?: string }, i: number) => {
      if (trip.date || trip.pickup || trip.destination || trip.fare) {
        lines.push(
          `${i + 1}. ${trip.date || "Date N/A"}\n` +
          (trip.rideType ? `   Type: ${trip.rideType}\n` : "") +
          (trip.pickup ? `   From: ${trip.pickup}\n` : "") +
          (trip.destination ? `   To: ${trip.destination}\n` : "") +
          (trip.fare ? `   Fare: ${trip.fare}\n` : "") +
          (trip.status ? `   Status: ${trip.status}\n` : "")
        );
      } else if (trip.fullText) {
        lines.push(`${i + 1}. ${trip.fullText}\n`);
      }
    });

    return ok(lines.join("\n"));
  }, headless);
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

function ok(text: string) {
  return { content: [{ type: "text" as const, text }] };
}

function okJSON(data: Record<string, unknown>) {
  return { content: [{ type: "text" as const, text: JSON.stringify(data) }] };
}

function err(text: string) {
  return {
    content: [{ type: "text" as const, text: `Error: ${text}` }],
    isError: true,
  };
}

// ─── Start server ─────────────────────────────────────────────────────────────

async function main() {
  const transport = new StdioServerTransport();
  await server.connect(transport);
  process.stderr.write("Uber MCP server running on stdio\n");
}

main().catch((e) => {
  process.stderr.write(`Fatal: ${e}\n`);
  process.exit(1);
});
