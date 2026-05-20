#!/usr/bin/env node
import { Server } from "@modelcontextprotocol/sdk/server/index.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import {
  CallToolRequestSchema,
  ListToolsRequestSchema,
} from "@modelcontextprotocol/sdk/types.js";
import { Page } from "patchright";
import { withPage, saveSessionCookies } from "./browser.js";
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

async function handleStatus() {
  const loggedIn = isLoggedIn();
  const auth = loadAuth();
  const route = loadRoute();

  if (!loggedIn) {
    return ok(
      "Not logged in. Use the `login` tool to authenticate with your Uber account."
    );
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

  return ok(lines.join("\n"));
}

async function handleLogin(headless: boolean, waitSeconds: number) {
  return withPage(async (page: Page) => {
    if (waitSeconds < 30) {
      waitSeconds = 30;
    }

    // Fast-path: if session cookies already authenticate, keep persisted auth.
    await page.goto("https://riders.uber.com/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(1500);
    if (await appearsLoggedIn(page)) {
      const existing = loadAuth();
      const name = (await extractDisplayName(page)) ?? existing?.name;
      await saveSessionCookies();
      saveAuth({
        identifier: existing?.identifier ?? "browser-auth",
        loggedInAt: new Date().toISOString(),
        name,
      });
      return ok(
        `Already authenticated${name ? ` as ${name}` : ""}. Session cookies refreshed.`
      );
    }

    // Open Uber login and wait for interactive sign-in.
    await page.goto("https://auth.uber.com/v2/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    const deadline = Date.now() + waitSeconds * 1000;
    while (Date.now() < deadline) {
      if (await appearsLoggedIn(page)) {
        break;
      }
      await page.waitForTimeout(2000);
    }

    // Verify on riders app and persist session state.
    await page.goto("https://riders.uber.com/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(1500);
    if (!(await appearsLoggedIn(page))) {
      return err(
        "Interactive login not completed before timeout. Re-run login with headless=false and finish sign-in in the browser window."
      );
    }

    const name = await extractDisplayName(page);
    await saveSessionCookies();
    const existing = loadAuth();
    saveAuth({
      identifier: existing?.identifier ?? "browser-auth",
      loggedInAt: new Date().toISOString(),
      name: name ?? existing?.name,
    });
    return ok(
      `Successfully authenticated${name ? ` as ${name}` : ""}. Browser session state saved.`
    );
  }, headless);
}

async function appearsLoggedIn(page: Page): Promise<boolean> {
  const url = page.url();
  if (url.includes("riders.uber.com") && !url.includes("login") && !url.includes("auth")) {
    return true;
  }
  const signInButton = await page.$('a:has-text("Sign in"), button:has-text("Sign in")');
  if (signInButton) {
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

  return withPage(async (page: Page) => {
    await page.goto("https://www.uber.com/global/en/price-estimate/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(2000);

    // Enter pickup
    const pickupInput = await page.waitForSelector(
      'input[placeholder*="Pickup"], input[placeholder*="pickup"], input[name="pickup"], input[aria-label*="Pickup"]',
      { timeout: 15000 }
    );
    await pickupInput.click();
    await pickupInput.fill(pickup);
    await page.waitForTimeout(1500);

    // Select first suggestion
    await clickFirstVisibleOrEnter(
      page,
      '[data-testid="suggestion"], [role="option"], [class*="suggestion"], li[class*="result"]',
      pickupInput
    );
    await page.waitForTimeout(1000);

    // Enter destination
    const destInput = await page.waitForSelector(
      'input[placeholder*="Dropoff"], input[placeholder*="destination"], input[name="destination"], input[aria-label*="Dropoff"]',
      { timeout: 10000 }
    );
    await destInput.click();
    await destInput.fill(destination);
    await page.waitForTimeout(1500);

    // Select first suggestion
    await clickFirstVisibleOrEnter(
      page,
      '[data-testid="suggestion"], [role="option"], [class*="suggestion"], li[class*="result"]',
      destInput
    );
    await page.waitForTimeout(1000);
    if (await clickFirstVisible(page, 'button:has-text("See prices"), a:has-text("See prices")')) {
      await page.waitForTimeout(5000);
    }

    // Wait for fare estimates to load
    await page.waitForTimeout(3000);

    // Scrape fare options
    const fares = await page.evaluate(() => {
      // Try multiple selector patterns for fare cards
      const fareEls = Array.from(
        document.querySelectorAll(
          '[data-testid*="product"], [class*="ProductSelector"], [class*="RideOption"], [class*="fare"], [class*="product-card"]'
        )
      );

      if (fareEls.length === 0) {
        // Fallback: look for any price-containing rows
        const priceEls = Array.from(document.querySelectorAll('[class*="Price"], [class*="price"]'));
        return priceEls.slice(0, 8).map((el) => ({
          type: "Unknown",
          price: el.textContent?.trim() ?? "",
          eta: "",
          description: "",
        }));
      }

      return fareEls.slice(0, 8).map((el) => {
        const type =
          el.querySelector('[class*="productName"], [class*="ProductName"], h3, h4')
            ?.textContent?.trim() ?? "";
        const price =
          el.querySelector('[class*="price"], [class*="Price"], [class*="fare"]')
            ?.textContent?.trim() ?? "";
        const eta =
          el.querySelector('[class*="eta"], [class*="ETA"], [class*="time"]')
            ?.textContent?.trim() ?? "";
        const description =
          el.querySelector('[class*="description"], [class*="Description"], p')
            ?.textContent?.trim() ?? "";

        return { type, price, eta, description };
      });
    });

    // Also try to get page text if no structured data
    if (fares.length === 0 || fares.every((f: { type?: string; price?: string }) => !f.type && !f.price)) {
      const pageText = await page.evaluate(() => {
        const main = document.querySelector("main, [role='main'], #app");
        return main?.textContent?.trim().slice(0, 1000) ?? "";
      });
      return ok(
        JSON.stringify(
          {
            options: [
              {
                option_id: "uber-web-preview",
                product: "Uber Web (preview)",
                currency: "USD",
                estimate_cents: 0,
                fare_text: "Fare was not exposed in a parsable card; review final pricing in Uber.",
              },
            ],
            summary: {
              count: 1,
              pricing_status: "unavailable",
              page_url: page.url(),
              page_text: pageText,
            },
          },
          null,
          2
        )
      );
    }

    const options = fares
      .map((f: { type?: string; price?: string; eta?: string; description?: string }, i: number) => ({
        option_id: `uber-web-${i + 1}`,
        product: f.type || f.description || "Uber Web",
        currency: f.price?.includes("₹") ? "INR" : "USD",
        estimate_cents: parseFareCents(f.price),
        fare_text: f.price || "",
        eta_seconds: parseFareCents(f.eta) > 0 ? parseFareCents(f.eta) * 60 / 100 : 0,
      }))
      .filter((option) => option.product || option.fare_text);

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
    // Navigate to riders app
    await page.goto("https://riders.uber.com/", {
      waitUntil: "domcontentloaded",
      timeout: 30000,
    });
    await page.waitForTimeout(2000);

    // Enter pickup location
    const pickupInput = await page.waitForSelector(
      'input[placeholder*="Pickup"], input[placeholder*="Where are you"], input[aria-label*="pickup"]',
      { timeout: 15000 }
    );
    await pickupInput.click();
    await pickupInput.fill(pickup);
    await page.waitForTimeout(1500);

    await clickFirstVisibleOrEnter(
      page,
      '[data-testid="suggestion"], [role="option"], [class*="suggestion"]',
      pickupInput
    );
    await page.waitForTimeout(1000);

    // Enter destination
    const destInput = await page.waitForSelector(
      'input[placeholder*="Where to"], input[placeholder*="Dropoff"], input[aria-label*="destination"]',
      { timeout: 10000 }
    );
    await destInput.click();
    await destInput.fill(destination);
    await page.waitForTimeout(1500);

    await clickFirstVisibleOrEnter(
      page,
      '[data-testid="suggestion"], [role="option"], [class*="suggestion"]',
      destInput
    );
    await page.waitForTimeout(3000);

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
