#!/usr/bin/env node
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import {
  CallToolRequestSchema,
  ListToolsRequestSchema,
} from "@modelcontextprotocol/sdk/types.js";
import { Page } from "patchright";
import {
  withPage,
  saveSessionCookies,
  navigationTimeoutMs,
  closeBrowser,
} from "./browser.js";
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
          confirm: {
            type: "boolean",
            description: "Set true to actually confirm and place the ride request. Default false (preview only).",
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
          a.confirm === true,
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
      return okJSON({
        authenticated: true,
        message: "Sign-in detected from saved session files.",
      });
    }

    for (const p of ctx.pages()) {
      if (await appearsLoggedIn(p)) {
        return await finishLoginSuccess(p);
      }
    }

    await page.waitForTimeout(pollMs);
  }
  return null;
}

async function handleLogin(headless: boolean, waitSeconds: number) {
  // Always relaunch when switching to headful login (avoids reusing a headless instance).
  if (!headless) {
    await closeBrowser();
  }
  try {
    const result = await withPage(async (page: Page) => {
      if (waitSeconds < 30) {
        waitSeconds = 30;
      }
      const navTimeout = navigationTimeoutMs();

      // Fast-path: if session cookies already authenticate, keep persisted auth.
      await page.goto("https://riders.uber.com/", {
        waitUntil: "domcontentloaded",
        timeout: navTimeout,
      });
      await page.waitForTimeout(1000);
      if (await appearsLoggedIn(page)) {
        return await finishLoginSuccess(page, true);
      }

      // Open Uber login and poll until sign-in completes.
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

    return result;
  } finally {
    if (!headless) {
      try {
        await closeBrowser();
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
  const signIn = await page.$('a:has-text("Sign in"), button:has-text("Sign in")');
  if (!signIn) {
    return false;
  }
  return signIn.isVisible().catch(() => false);
}

async function appearsLoggedIn(page: Page): Promise<boolean> {
  const url = page.url().toLowerCase();

  if (url.includes("riders.uber.com") && !url.includes("login") && !url.includes("/auth")) {
    return true;
  }
  if (url.includes("m.uber.com") && !url.includes("login")) {
    return true;
  }
  if (url.includes("uber.com/go/") && !url.includes("login")) {
    return true;
  }

  if (await hasUberSessionCookies(page)) {
    if (url.includes("auth.uber.com")) {
      const emailField = await page.$(
        'input[type="email"], input[type="tel"], input[name="email"], input[id*="phone"]'
      );
      if (emailField && (await emailField.isVisible().catch(() => false))) {
        return false;
      }
    }
    return true;
  }

  if (await pageShowsSignIn(page)) {
    return false;
  }

  const accountMarker = await page.$(
    '[data-testid="user-name"], [class*="UserName"], [class*="account"], [aria-label*="Account"]'
  );
  return accountMarker !== null;
}

async function extractDisplayName(page: Page): Promise<string | undefined> {
  const nameEl = await page.$(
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
  if (!address) return err("address is required");
  saveRoute({ pickup: address });
  return ok(`Pickup set to: ${address}`);
}

async function handleSetDestination(address: string) {
  if (!address) return err("address is required");
  saveRoute({ destination: address });
  return ok(`Destination set to: ${address}`);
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

function parseFareCents(text?: string): number {
  const normalized = text?.replace(/,/g, "").trim() ?? "";
  const match = normalized.match(/(?:[$₹€£]|USD|INR|EUR|GBP)?\s*(\d+(?:\.\d{1,2})?)/i);
  if (!match) return 0;
  return Math.round(Number(match[1]) * 100);
}

function isPreviewOption(option: { option_id?: string; product?: string }): boolean {
  const id = (option.option_id ?? "").toLowerCase();
  const product = (option.product ?? "").toLowerCase();
  return id.includes("preview") || product.includes("preview");
}

async function selectFirstSuggestion(page: Page) {
  const option = page.getByRole("option").first();
  if (await option.isVisible({ timeout: 5000 }).catch(() => false)) {
    await option.click();
    return;
  }
  await page.keyboard.press("Enter");
}

async function fillRouteOnUberWeb(page: Page, pickup: string, destination: string) {
  const navTimeout = navigationTimeoutMs();
  await page.goto("https://m.uber.com/go/home", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(3000);

  // Live session probe: m.uber.com uses role=combobox (not riders.uber.com inputs).
  let pickupBox = page.getByPlaceholder(/pickup location/i);
  if ((await pickupBox.count()) === 0) {
    pickupBox = page.getByRole("combobox").first();
  }
  await pickupBox.waitFor({ state: "visible", timeout: navTimeout });
  await pickupBox.click();
  await pickupBox.fill(pickup);
  await page.waitForTimeout(1500);
  await selectFirstSuggestion(page);
  await page.waitForTimeout(1000);

  let destBox = page.getByPlaceholder(/dropoff location/i);
  if ((await destBox.count()) === 0) {
    destBox = page.getByRole("combobox").nth(1);
  }
  await destBox.waitFor({ state: "visible", timeout: navTimeout });
  await destBox.click();
  await destBox.fill(destination);
  await page.waitForTimeout(1500);
  await selectFirstSuggestion(page);
  await page.waitForTimeout(1000);

  const searchBtn = page.getByRole("button", { name: /^search$/i });
  if (await searchBtn.isVisible({ timeout: 5000 }).catch(() => false)) {
    await searchBtn.click();
  } else {
    await clickFirstVisible(page, 'button:has-text("Search")');
  }
  await page.waitForTimeout(5000);
}

async function scrapeFareCardsFromPage(page: Page) {
  return page.evaluate(() => {
    const fareRe = /(?:₹|Rs\.?\s*|[$€£])\s*\d+/i;
    const rows = Array.from(
      document.querySelectorAll(
        '[role="radio"], li[role="radio"], [data-testid*="product"], [class*="ProductSelector"], [class*="RideOption"], [class*="product-row"], [class*="vehicle"]'
      )
    );

    const parsed = rows
      .map((el) => {
        const text = (el.textContent ?? "").replace(/\s+/g, " ").trim();
        if (!text || text.length < 3) return null;
        const priceMatch = text.match(fareRe);
        const price = priceMatch?.[0] ?? "";
        const type = text
          .replace(price, "")
          .replace(/Radio button selected/i, "")
          .replace(/\d+\s*min.*/i, "")
          .trim()
          .split(/\d/)[0]
          ?.trim();
        if (!type && !price) return null;
        return {
          type: type || "Uber",
          price,
          eta: "",
          description: text.slice(0, 120),
        };
      })
      .filter(Boolean) as { type: string; price: string; eta: string; description: string }[];

    if (parsed.length > 0) {
      return parsed.slice(0, 12);
    }

    const priceEls = Array.from(document.querySelectorAll('[class*="Price"], [class*="price"]'));
    return priceEls
      .slice(0, 8)
      .map((el) => ({
        type: "Uber",
        price: el.textContent?.trim() ?? "",
        eta: "",
        description: "",
      }))
      .filter((f) => fareRe.test(f.price));
  });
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

    const options = fares
      .map((f, i) => ({
        option_id: `uber-web-${i + 1}`,
        product: f.type || f.description || "Uber",
        currency: f.price?.includes("₹") ? "INR" : "USD",
        estimate_cents: parseFareCents(f.price),
        fare_text: f.price || "",
        eta_seconds: 0,
      }))
      .filter((option) => (option.product || option.fare_text) && !isPreviewOption(option))
      .filter((option) => option.estimate_cents > 0 || (option.fare_text?.trim().length ?? 0) > 0);

    if (options.length === 0) {
      return err(
        `Uber did not expose parseable fares for this route (${page.url()}). Try refining addresses or re-running login.`
      );
    }

    return ok(
      JSON.stringify(
        {
          options,
          summary: {
            count: options.length,
            page_url: page.url(),
          },
        },
        null,
        2
      )
    );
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

async function handleRequestRide(
  rideType = "UberX",
  confirm = false,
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

  if (!confirm) {
    return ok(
      `**Ride Request Preview**\n\n` +
      `Ride type: ${rideType}\n` +
      `From: ${pickup}\n` +
      `To: ${destination}\n\n` +
      `Call \`request_ride\` with \`confirm: true\` to place this ride request.\n` +
      `Note: A cancellation fee may apply if you cancel after a driver accepts.`
    );
  }

  return withPage(async (page: Page) => {
    await fillRouteOnUberWeb(page, pickup, destination);
    await page.waitForTimeout(2000);

    // Select ride type
    try {
      const rideTypeEls = await page.$$(
        '[data-testid*="product"], [class*="ProductSelector"], [class*="RideOption"]'
      );
      for (const el of rideTypeEls) {
        const text = await el.textContent();
        if (text?.toLowerCase().includes(rideType.toLowerCase())) {
          await el.click();
          await page.waitForTimeout(1000);
          break;
        }
      }
    } catch {
      // Continue with default selection
    }

    // Get fare info before confirming
    const fareInfo = await page.evaluate(() => {
      const priceEl = document.querySelector(
        '[class*="fare"], [class*="Price"], [class*="price"], [data-testid*="price"]'
      );
      const etaEl = document.querySelector('[class*="eta"], [class*="ETA"], [class*="time"]');
      return {
        price: priceEl?.textContent?.trim() ?? "unknown",
        eta: etaEl?.textContent?.trim() ?? "unknown",
      };
    });

    // Click Request / Confirm button
    const requestBtn = await page.$(
      'button:has-text("Request"), button:has-text("Confirm"), [data-testid="request-button"], [class*="RequestButton"]'
    );

    if (!requestBtn) {
      return ok(
        `**Ride Request Setup**\n\n` +
        `Ride type: ${rideType}\n` +
        `From: ${pickup}\n` +
        `To: ${destination}\n` +
        `Estimated fare: ${fareInfo.price}\n` +
        `ETA: ${fareInfo.eta}\n\n` +
        `Could not locate the confirm button automatically. ` +
        `Please run with headless=false to complete the request manually.\n` +
        `URL: ${page.url()}`
      );
    }

    await requestBtn.click();
    await page.waitForTimeout(4000);

    const postUrl = page.url();
    return ok(
      `**Ride Requested!**\n\n` +
      `Ride type: ${rideType}\n` +
      `From: ${pickup}\n` +
      `To: ${destination}\n` +
      `Estimated fare: ${fareInfo.price}\n` +
      `ETA: ${fareInfo.eta}\n\n` +
      `Use \`get_ride_status\` to track your driver.\n` +
      `URL: ${postUrl}`
    );
  }, headless);
}

async function handleGetRideStatus(headless = true) {
  if (!isLoggedIn()) {
    return err("Not logged in. Use the `login` tool first.");
  }

  return withPage(async (page: Page) => {
    await page.goto("https://riders.uber.com/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(3000);

    const status = await page.evaluate(() => {
      // Look for active ride indicators
      const activeRideEl = document.querySelector(
        '[data-testid="active-trip"], [class*="ActiveTrip"], [class*="TripStatus"], [class*="tripStatus"]'
      );

      const driverEl = document.querySelector(
        '[class*="DriverName"], [data-testid="driver-name"], [class*="driverInfo"]'
      );

      const etaEl = document.querySelector(
        '[class*="eta"], [class*="ETA"], [class*="ArrivalTime"], [data-testid="eta"]'
      );

      const statusEl = document.querySelector(
        '[class*="statusMessage"], [class*="StatusMessage"], [class*="tripPhase"], [data-testid="trip-status"]'
      );

      const vehicleEl = document.querySelector(
        '[class*="vehicleInfo"], [class*="VehicleInfo"], [data-testid="vehicle"]'
      );

      return {
        hasActiveRide: !!activeRideEl,
        driver: driverEl?.textContent?.trim() ?? "",
        eta: etaEl?.textContent?.trim() ?? "",
        statusMessage: statusEl?.textContent?.trim() ?? "",
        vehicle: vehicleEl?.textContent?.trim() ?? "",
        pageSnippet: document.body.textContent?.slice(0, 500) ?? "",
      };
    });

    if (!status.hasActiveRide && !status.driver && !status.statusMessage) {
      return ok("No active ride found. You may not have a current trip in progress.");
    }

    const lines = ["**Current Ride Status**\n"];
    if (status.statusMessage) lines.push(`Status: ${status.statusMessage}`);
    if (status.driver) lines.push(`Driver: ${status.driver}`);
    if (status.vehicle) lines.push(`Vehicle: ${status.vehicle}`);
    if (status.eta) lines.push(`ETA: ${status.eta}`);
    lines.push(`\nURL: ${page.url()}`);

    return ok(lines.join("\n"));
  }, headless);
}

async function handleCancelRide(confirm = false, headless = true) {
  if (!isLoggedIn()) {
    return err("Not logged in. Use the `login` tool first.");
  }

  if (!confirm) {
    return ok(
      `**Cancel Ride**\n\n` +
      `This will cancel your current pending or active ride request.\n` +
      `Note: A cancellation fee may apply if a driver has already been assigned.\n\n` +
      `Call \`cancel_ride\` with \`confirm: true\` to proceed with cancellation.`
    );
  }

  return withPage(async (page: Page) => {
    await page.goto("https://riders.uber.com/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(3000);

    // Look for cancel button
    const cancelBtn = await page.$(
      'button:has-text("Cancel"), [data-testid="cancel-button"], [class*="CancelButton"], [aria-label*="Cancel ride"]'
    );

    if (!cancelBtn) {
      return err(
        "No active ride to cancel, or the cancel button could not be located. " +
        "Try with headless=false to check the current state."
      );
    }

    await cancelBtn.click();
    await page.waitForTimeout(2000);

    // Handle confirmation dialog
    const confirmCancelBtn = await page.$(
      'button:has-text("Cancel ride"), button:has-text("Confirm cancel"), [data-testid="confirm-cancel"]'
    );
    if (confirmCancelBtn) {
      await confirmCancelBtn.click();
      await page.waitForTimeout(2000);
    }

    return ok(
      "Ride cancellation submitted.\n\n" +
      "Note: A cancellation fee may have been applied if a driver had been assigned. " +
      "Check the Uber app or your email for confirmation."
    );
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
