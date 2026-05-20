import { Page } from "patchright";
import { navigationTimeoutMs } from "./browser.js";

export class AddressNotFoundError extends Error {
  constructor(
    public readonly field: "pickup" | "destination",
    public readonly address: string,
    detail?: string
  ) {
    super(
      `Address not recognized (${field}): ${address}${detail ? `. ${detail}` : ""}`
    );
    this.name = "AddressNotFoundError";
  }
}

export function parseFareCents(text?: string): number {
  const normalized = text?.replace(/,/g, "").trim() ?? "";
  const match = normalized.match(
    /(?:[$₹€£]|USD|INR|EUR|GBP)?\s*(\d+(?:\.\d{1,2})?)/i
  );
  if (!match) return 0;
  return Math.round(Number(match[1]) * 100);
}

export function parseSurgeMultiplier(text: string): number {
  const normalized = text.replace(/\s+/g, " ");
  let match = normalized.match(/(\d+(?:\.\d+)?)\s*x\b/i);
  if (match) return Math.max(1, parseFloat(match[1]));
  match = normalized.match(/surge[^0-9]*(\d+(?:\.\d+)?)/i);
  if (match) return Math.max(1, parseFloat(match[1]));
  if (
    /higher\s+than\s+usual|surge\s+pricing|fares?\s+are\s+higher|busy\s+area|increased\s+demand/i.test(
      normalized
    )
  ) {
    return 1.5;
  }
  return 1;
}

export function parseOptionIndex(optionId?: string): number | null {
  const match = (optionId ?? "").match(/uber-web-(\d+)/i);
  if (!match) return null;
  const idx = parseInt(match[1], 10) - 1;
  return Number.isFinite(idx) && idx >= 0 ? idx : null;
}

export async function dismissBlockingModals(page: Page): Promise<string[]> {
  const dismissed: string[] = [];
  const buttonPatterns: Array<{ label: string; locator: () => ReturnType<Page["getByRole"]> }> =
    [
      { label: "Accept", locator: () => page.getByRole("button", { name: /^accept$/i }) },
      {
        label: "Accept higher fare",
        locator: () =>
          page.getByRole("button", {
            name: /accept.*(higher|surge|fare)|request anyway/i,
          }),
      },
      { label: "Got it", locator: () => page.getByRole("button", { name: /^got it$/i }) },
      { label: "OK", locator: () => page.getByRole("button", { name: /^ok$/i }) },
      { label: "Continue", locator: () => page.getByRole("button", { name: /^continue$/i }) },
      {
        label: "I understand",
        locator: () => page.getByRole("button", { name: /i understand/i }),
      },
      { label: "Confirm", locator: () => page.getByRole("button", { name: /^confirm$/i }) },
      { label: "Close dialog", locator: () => page.locator('[aria-label*="Close" i]').first() },
    ];

  for (let round = 0; round < 4; round++) {
    let clicked = false;
    for (const pattern of buttonPatterns) {
      const btn = pattern.locator();
      if (!(await btn.isVisible({ timeout: 800 }).catch(() => false))) {
        continue;
      }
      await btn.click({ timeout: 3000 }).catch(() => undefined);
      dismissed.push(pattern.label);
      clicked = true;
      await page.waitForTimeout(600);
      break;
    }
    if (!clicked) break;
  }
  return dismissed;
}

export async function detectPageSurge(page: Page): Promise<number> {
  const snapshot = await page.evaluate(() => {
    const dialog = document.querySelector('[role="dialog"], [class*="modal"], [class*="Modal"]');
    const dialogText = dialog?.textContent ?? "";
    const bodyText = document.body.textContent ?? "";
    return { dialogText, bodyText: bodyText.slice(0, 4000) };
  });
  const combined = `${snapshot.dialogText}\n${snapshot.bodyText}`;
  return parseSurgeMultiplier(combined);
}

export async function selectAddressSuggestion(
  page: Page,
  field: "pickup" | "destination",
  address: string
): Promise<void> {
  const option = page.getByRole("option").first();
  if (await option.isVisible({ timeout: 5000 }).catch(() => false)) {
    await option.click();
    return;
  }

  const noResults = await page
    .getByText(/no results|couldn't find|can't find|not found|try a different/i)
    .first()
    .isVisible({ timeout: 2000 })
    .catch(() => false);
  const alertText =
    (await page.locator('[role="alert"]').first().textContent().catch(() => ""))?.trim() ??
    "";

  if (noResults || alertText) {
    throw new AddressNotFoundError(field, address, alertText || "No matching suggestions");
  }

  throw new AddressNotFoundError(
    field,
    address,
    "No address suggestions appeared — verify the address is valid"
  );
}

export async function fillRouteOnUberWeb(
  page: Page,
  pickup: string,
  destination: string
): Promise<void> {
  const navTimeout = navigationTimeoutMs();
  await page.goto("https://m.uber.com/go/home", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);
  await dismissBlockingModals(page);

  let pickupBox = page.getByPlaceholder(/pickup location/i);
  if ((await pickupBox.count()) === 0) {
    pickupBox = page.getByRole("combobox").first();
  }
  await pickupBox.waitFor({ state: "visible", timeout: navTimeout });
  await pickupBox.click();
  await pickupBox.fill(pickup);
  await page.waitForTimeout(1500);
  await selectAddressSuggestion(page, "pickup", pickup);
  await page.waitForTimeout(800);

  let destBox = page.getByPlaceholder(/dropoff location/i);
  if ((await destBox.count()) === 0) {
    destBox = page.getByRole("combobox").nth(1);
  }
  await destBox.waitFor({ state: "visible", timeout: navTimeout });
  await destBox.click();
  await destBox.fill(destination);
  await page.waitForTimeout(1500);
  await selectAddressSuggestion(page, "destination", destination);
  await page.waitForTimeout(800);

  const searchBtn = page.getByRole("button", { name: /^search$/i });
  if (await searchBtn.isVisible({ timeout: 5000 }).catch(() => false)) {
    await searchBtn.click();
  } else {
    const fallback = page.locator('button:has-text("Search")').first();
    if (await fallback.isVisible({ timeout: 3000 }).catch(() => false)) {
      await fallback.click();
    }
  }
  await page.waitForTimeout(4000);
  await dismissBlockingModals(page);
}

export async function scrapeFareCardsFromPage(page: Page) {
  const pageSurge = await detectPageSurge(page);
  return page.evaluate((fallbackSurge: number) => {
    const fareRe = /(?:₹|Rs\.?\s*|[$€£])\s*\d+/i;
    const surgeRe =
      /(\d+(?:\.\d+)?)\s*x|surge|higher\s+than\s+usual|fares?\s+are\s+higher/i;

    const parseSurge = (text: string): number => {
      const m = text.match(/(\d+(?:\.\d+)?)\s*x/i);
      if (m) return Math.max(1, parseFloat(m[1]));
      if (surgeRe.test(text)) return Math.max(fallbackSurge, 1.5);
      return 1;
    };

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
          description: text.slice(0, 160),
          surge_multiplier: parseSurge(text),
        };
      })
      .filter(Boolean) as Array<{
      type: string;
      price: string;
      eta: string;
      description: string;
      surge_multiplier: number;
    }>;

    if (parsed.length > 0) {
      return parsed.slice(0, 12);
    }

    const priceEls = Array.from(
      document.querySelectorAll('[class*="Price"], [class*="price"]')
    );
    return priceEls
      .slice(0, 8)
      .map((el) => ({
        type: "Uber",
        price: el.textContent?.trim() ?? "",
        eta: "",
        description: "",
        surge_multiplier: fallbackSurge > 1 ? fallbackSurge : 1,
      }))
      .filter((f) => fareRe.test(f.price));
  }, pageSurge);
}

export async function selectRideProduct(
  page: Page,
  rideType: string,
  optionId?: string
): Promise<boolean> {
  const index = parseOptionIndex(optionId);
  const radios = page.getByRole("radio");
  const radioCount = await radios.count().catch(() => 0);

  if (index !== null && index < radioCount) {
    await radios.nth(index).click();
    return true;
  }

  const rideTypeEls = await page.$$(
    '[data-testid*="product"], [class*="ProductSelector"], [class*="RideOption"], [role="radio"]'
  );
  const want = rideType.toLowerCase();
  for (const el of rideTypeEls) {
    const text = (await el.textContent())?.toLowerCase() ?? "";
    if (text.includes(want)) {
      await el.click();
      return true;
    }
  }
  if (radioCount > 0) {
    await radios.first().click();
    return true;
  }
  return false;
}

export async function clickPrimaryRideAction(page: Page): Promise<boolean> {
  const candidates = [
    page.getByRole("button", { name: /^(request|confirm|order)/i }),
    page.locator(
      'button:has-text("Request"), button:has-text("Confirm"), [data-testid="request-button"], [class*="RequestButton"]'
    ),
  ];
  for (const locator of candidates) {
    const target = locator.first();
    if (await target.isVisible({ timeout: 3000 }).catch(() => false)) {
      await target.click();
      return true;
    }
  }
  return false;
}

export async function requestRideWithSurgeHandling(
  page: Page
): Promise<{ clicked: boolean; surge_multiplier: number; dismissed: string[] }> {
  let dismissed = await dismissBlockingModals(page);
  let surge = await detectPageSurge(page);

  if (!(await clickPrimaryRideAction(page))) {
    return { clicked: false, surge_multiplier: surge, dismissed };
  }

  await page.waitForTimeout(2000);
  const postDismiss = await dismissBlockingModals(page);
  dismissed = dismissed.concat(postDismiss);
  surge = Math.max(surge, await detectPageSurge(page));

  if (surge > 1.01 || postDismiss.length > 0) {
    if (await clickPrimaryRideAction(page)) {
      await page.waitForTimeout(2000);
      dismissed = dismissed.concat(await dismissBlockingModals(page));
      surge = Math.max(surge, await detectPageSurge(page));
    }
  }

  return { clicked: true, surge_multiplier: surge, dismissed };
}

export async function navigateToActiveTrip(page: Page): Promise<void> {
  const navTimeout = navigationTimeoutMs();
  await page.goto("https://m.uber.com/go/home", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);
  await dismissBlockingModals(page);

  const activeTripLink = page
    .locator(
      'a:has-text("Your ride"), a:has-text("Track"), [data-testid*="active-trip"], [class*="ActiveTrip"]'
    )
    .first();
  if (await activeTripLink.isVisible({ timeout: 4000 }).catch(() => false)) {
    await activeTripLink.click();
    await page.waitForTimeout(2500);
    return;
  }

  const activity = page.getByRole("link", { name: /activity/i }).first();
  if (await activity.isVisible({ timeout: 3000 }).catch(() => false)) {
    await activity.click();
    await page.waitForTimeout(2500);
    return;
  }

  await page.goto("https://m.uber.com/go/activity", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);

  const tripCard = page
    .locator('[data-testid*="trip"], [class*="TripCard"], [class*="trip-card"]')
    .first();
  if (await tripCard.isVisible({ timeout: 3000 }).catch(() => false)) {
    await tripCard.click();
    await page.waitForTimeout(2000);
  }
}

export type TripStatusSnapshot = {
  has_active_ride: boolean;
  status: string;
  driver: string;
  vehicle: string;
  eta: string;
  price_cents: number;
  currency: string;
  page_url: string;
};

export async function scrapeTripStatus(page: Page): Promise<TripStatusSnapshot> {
  const raw = await page.evaluate(() => {
    const pick = (selectors: string[]) => {
      for (const sel of selectors) {
        const el = document.querySelector(sel);
        const text = el?.textContent?.trim();
        if (text) return text;
      }
      return "";
    };

    const statusMessage = pick([
      '[data-testid="trip-status"]',
      '[class*="statusMessage"]',
      '[class*="StatusMessage"]',
      '[class*="tripPhase"]',
      '[class*="TripStatus"]',
    ]);

    const driver = pick([
      '[data-testid="driver-name"]',
      '[class*="DriverName"]',
      '[class*="driverInfo"]',
    ]);

    const vehicle = pick([
      '[class*="vehicleInfo"]',
      '[class*="VehicleInfo"]',
      '[data-testid="vehicle"]',
    ]);

    const eta = pick([
      '[data-testid="eta"]',
      '[class*="eta"]',
      '[class*="ETA"]',
      '[class*="ArrivalTime"]',
    ]);

    const priceText = pick([
      '[class*="fare"]',
      '[class*="Price"]',
      '[class*="price"]',
      '[data-testid*="price"]',
    ]);

    const body = document.body.textContent ?? "";
    const activeMarkers =
      /finding your driver|driver is on the way|arriving|en route|your ride|trip in progress|pickup in/i.test(
        body
      );

    return {
      statusMessage,
      driver,
      vehicle,
      eta,
      priceText,
      activeMarkers,
      pageUrl: location.href,
    };
  });

  const status =
    raw.statusMessage ||
    (raw.activeMarkers ? "active" : "") ||
    (raw.driver ? "driver_assigned" : "no_active_ride");

  return {
    has_active_ride: Boolean(
      raw.activeMarkers || raw.driver || raw.statusMessage
    ),
    status,
    driver: raw.driver,
    vehicle: raw.vehicle,
    eta: raw.eta,
    price_cents: parseFareCents(raw.priceText),
    currency: raw.priceText.includes("₹") ? "INR" : "USD",
    page_url: raw.pageUrl,
  };
}

export async function cancelActiveRide(page: Page): Promise<{
  cancelled: boolean;
  message: string;
}> {
  await navigateToActiveTrip(page);

  const cancelBtn = page
    .locator(
      'button:has-text("Cancel"), [data-testid="cancel-button"], [class*="CancelButton"], [aria-label*="Cancel ride" i]'
    )
    .first();

  if (!(await cancelBtn.isVisible({ timeout: 8000 }).catch(() => false))) {
    return {
      cancelled: false,
      message: "No active ride to cancel, or cancel control was not found on m.uber.com",
    };
  }

  await cancelBtn.click();
  await page.waitForTimeout(1500);
  await dismissBlockingModals(page);

  const confirmBtn = page
    .locator(
      'button:has-text("Cancel ride"), button:has-text("Confirm cancel"), button:has-text("Yes, cancel"), [data-testid="confirm-cancel"]'
    )
    .first();

  if (await confirmBtn.isVisible({ timeout: 5000 }).catch(() => false)) {
    await confirmBtn.click();
    await page.waitForTimeout(2000);
    await dismissBlockingModals(page);
  }

  return { cancelled: true, message: "Ride cancellation submitted on Uber web" };
}
