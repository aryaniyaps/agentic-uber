import { Page } from "patchright";
import { bookingTimeoutMs, navigationTimeoutMs } from "./browser.js";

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

/** Type into one Uber location field and require a matching autocomplete suggestion. */
export async function validateLocationOnUberWeb(
  page: Page,
  field: "pickup" | "destination",
  address: string
): Promise<void> {
  const navTimeout = navigationTimeoutMs();
  await page.goto("https://m.uber.com/go/home", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);
  await dismissBlockingModals(page);

  if (field === "pickup") {
    let pickupBox = page.getByPlaceholder(/pickup location/i);
    if ((await pickupBox.count()) === 0) {
      pickupBox = page.getByRole("combobox").first();
    }
    await pickupBox.waitFor({ state: "visible", timeout: navTimeout });
    await pickupBox.click();
    await pickupBox.fill(address);
    await page.waitForTimeout(1500);
    await selectAddressSuggestion(page, "pickup", address);
    return;
  }

  let destBox = page.getByPlaceholder(/dropoff location/i);
  if ((await destBox.count()) === 0) {
    destBox = page.getByRole("combobox").nth(1);
  }
  await destBox.waitFor({ state: "visible", timeout: navTimeout });
  await destBox.click();
  await destBox.fill(address);
  await page.waitForTimeout(1500);
  await selectAddressSuggestion(page, "destination", address);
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

  await validateLocationOnUberWeb(page, "pickup", pickup);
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

/** Strip scrape artifacts so "SharePerson" → "Share" for Request button matching. */
export function normalizeProductLabel(raw: string): string {
  let s = (raw ?? "")
    .replace(/radio button selected/gi, "")
    .replace(/\d+\s*min.*/gi, "")
    .replace(/[₹$€£]\s*[\d,.]+/g, "")
    .trim();
  s = s.replace(/person$/i, "").replace(/person/gi, " ").replace(/\s+/g, " ").trim();
  return s;
}

/** Regexes for dynamic CTA labels like "Request Uber Go", "Request Share", "Request Auto". */
export function requestButtonNamePatterns(productLabel: string): RegExp[] {
  const norm = normalizeProductLabel(productLabel);
  const patterns: RegExp[] = [];
  if (norm.length >= 2) {
    const escaped = norm.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    patterns.push(new RegExp(`^request\\s+${escaped}\\b`, "i"));
    patterns.push(new RegExp(`^request\\s+uber\\s*${escaped}\\b`, "i"));
  }
  patterns.push(
    /^request\s+(uber\s*)?(go(\s*ac)?|x|xl|auto|share|comfort|black|assist|electric|pet|green|moto|one|premier|bike(\s*saver)?|scooty)\b/i
  );
  return patterns;
}

export async function waitForRideOptionRows(page: Page): Promise<boolean> {
  const waitMs = Math.min(bookingTimeoutMs(), 90_000);
  if (page.url().includes("/product-selection")) {
    return true;
  }
  const chooseRide = page.getByText(/choose a ride/i).first();
  if (await chooseRide.isVisible({ timeout: waitMs }).catch(() => false)) {
    return true;
  }
  const requestCta = page.getByRole("button", { name: /^request\s+/i }).first();
  if (await requestCta.isVisible({ timeout: waitMs }).catch(() => false)) {
    return true;
  }
  const radios = page.getByRole("radio");
  if ((await radios.count().catch(() => 0)) > 0) {
    await radios.first().waitFor({ state: "visible", timeout: waitMs }).catch(() => undefined);
    return (await radios.count()) > 0;
  }
  const row = page
    .locator(
      '[data-testid*="product"], [class*="ProductSelector"], [class*="RideOption"]'
    )
    .first();
  return row.isVisible({ timeout: waitMs }).catch(() => false);
}

/** Read label from sticky CTA e.g. "Request Share" (m.uber.com uses cards, not radios). */
export async function readSelectedRideLabel(page: Page): Promise<string> {
  const requestBtn = page
    .getByRole("button", { name: /^request\s+(?!search)/i })
    .filter({ hasNotText: /^search$/i })
    .first();
  if (await requestBtn.isVisible({ timeout: 2500 }).catch(() => false)) {
    const text = ((await requestBtn.innerText().catch(() => "")) || "").trim();
    const m = text.match(/^request\s+(.+)$/i);
    if (m?.[1]) {
      return normalizeProductLabel(m[1]);
    }
  }

  const label = await page.evaluate(() => {
    const checked =
      document.querySelector('[role="radio"][aria-checked="true"]') ??
      document.querySelector('input[type="radio"]:checked')?.closest('[role="radio"]');
    if (checked) {
      return (checked.textContent ?? "").replace(/\s+/g, " ").trim();
    }
    const bordered = Array.from(document.querySelectorAll("div, li, button")).find((el) => {
      const style = getComputedStyle(el);
      const text = (el.textContent ?? "").replace(/\s+/g, " ");
      return (
        (style.borderWidth?.includes("2") || el.className.includes("selected")) &&
        /(Share|UberX|UberXL|Electric|Comfort|Auto|Go)\b/i.test(text) &&
        /[$₹€£]\s*\d/.test(text)
      );
    });
    return (bordered?.textContent ?? "").replace(/\s+/g, " ").trim();
  });
  return normalizeProductLabel(label);
}

export type SelectRideProductResult = { selected: boolean; label: string };

/** Click the Nth priced ride card on product-selection (same order as scrapeFareCardsFromPage). */
export async function clickRideCardByIndex(page: Page, index: number): Promise<boolean> {
  return page.evaluate((idx) => {
    const fareRe = /(?:₹|Rs\.?\s*|[$€£])\s*\d+/i;
    const productRe =
      /(Share|UberX|UberXL|Electric|Comfort|Assist|Black|Auto|Uber\s*Go|Green|Moto|Premier|One)/i;

    const candidates: HTMLElement[] = [];
    for (const el of Array.from(
      document.querySelectorAll("div, li, button, [role='button']")
    )) {
      const text = (el.textContent ?? "").replace(/\s+/g, " ").trim();
      if (!fareRe.test(text) || !productRe.test(text) || text.length < 12 || text.length > 240) {
        continue;
      }
      const childHasFare = Array.from(el.children).some((child: Element) => {
        const ct = (child.textContent ?? "").replace(/\s+/g, " ").trim();
        return fareRe.test(ct) && productRe.test(ct) && ct.length < 240;
      });
      if (childHasFare) continue;
      candidates.push(el as HTMLElement);
    }

    const unique: HTMLElement[] = [];
    const seen = new Set<string>();
    for (const el of candidates) {
      const key = (el.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 100);
      if (seen.has(key)) continue;
      seen.add(key);
      unique.push(el);
    }

    if (idx >= 0 && idx < unique.length) {
      unique[idx].click();
      return true;
    }
    return false;
  }, index);
}

/** Select a fare card on /go/product-selection (same order as scrapeFareCardsFromPage). */
export async function selectRideProduct(
  page: Page,
  rideType: string,
  optionId?: string
): Promise<SelectRideProductResult> {
  const index = parseOptionIndex(optionId);
  const fares = await scrapeFareCardsFromPage(page);
  let targetName = normalizeProductLabel(rideType);
  if (index !== null && index >= 0 && index < fares.length) {
    targetName = normalizeProductLabel(fares[index]?.type || fares[index]?.description || targetName);
  }

  if (index !== null && (await clickRideCardByIndex(page, index))) {
    await page.waitForTimeout(800);
    const label = await readSelectedRideLabel(page);
    return { selected: true, label: label || targetName };
  }

  if (targetName.length >= 2) {
    const token = targetName.split(/\s+/)[0].replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const byName = page
      .locator("div, li, button")
      .filter({ hasText: new RegExp(`\\b${token}\\b`, "i") })
      .filter({ hasText: /[$₹€£]\s*\d/ });
    const count = await byName.count().catch(() => 0);
    for (let i = 0; i < count; i++) {
      const el = byName.nth(i);
      const text = ((await el.innerText().catch(() => "")) || "").replace(/\s+/g, " ");
      if (text.length > 220) continue;
      await el.click({ timeout: 5000 });
      await page.waitForTimeout(800);
      return { selected: true, label: (await readSelectedRideLabel(page)) || targetName };
    }
  }

  const radios = page.getByRole("radio");
  const radioCount = await radios.count().catch(() => 0);
  if (index !== null && index < radioCount) {
    await radios.nth(index).click();
    await page.waitForTimeout(600);
    return { selected: true, label: (await readSelectedRideLabel(page)) || targetName };
  }

  const rideTypeEls = await page.$$(
    '[data-testid*="product"], [class*="ProductSelector"], [class*="RideOption"], [role="radio"]'
  );
  const want = rideType.toLowerCase();
  for (const el of rideTypeEls) {
    const text = (await el.textContent())?.toLowerCase() ?? "";
    if (want && text.includes(want)) {
      await el.click();
      await page.waitForTimeout(600);
      return { selected: true, label: (await readSelectedRideLabel(page)) || targetName };
    }
  }

  return { selected: false, label: targetName };
}

/** m.uber.com often opens /go/drop after picking a product; Search returns to product-selection. */
export async function confirmDropoffAndReturnToProducts(page: Page): Promise<boolean> {
  if (!page.url().includes("/go/drop")) {
    return false;
  }
  const searchBtn = page.getByRole("button", { name: /^search$/i }).first();
  if (!(await searchBtn.isVisible({ timeout: 4000 }).catch(() => false))) {
    return false;
  }
  await searchBtn.click({ timeout: 8000 });
  await page.waitForTimeout(3500);
  return page.url().includes("product-selection");
}

/** Select option, confirm /go/drop if needed, re-select so Request CTA matches the chosen product. */
export async function prepareProductSelectionForRequest(
  page: Page,
  rideType: string,
  optionId?: string
): Promise<SelectRideProductResult> {
  let selection = await selectRideProduct(page, rideType, optionId);
  if (!selection.selected) {
    return selection;
  }

  if (await confirmDropoffAndReturnToProducts(page)) {
    selection = await selectRideProduct(page, rideType, optionId);
    const label = await readSelectedRideLabel(page);
    if (selection.selected && label) {
      selection = { selected: true, label };
    }
  }

  return selection;
}

export type BookingWizardResult = {
  completed: boolean;
  steps: string[];
  blocked_reason?: string;
  page_url: string;
};

/**
 * Steps after "Request {product}" on m.uber.com: pickup refinement (Next) → Confirm and request → optional drop Search.
 */
export async function completeBookingWizardAfterRequest(
  page: Page,
  timeoutMs = bookingTimeoutMs()
): Promise<BookingWizardResult> {
  const steps: string[] = [];
  const deadline = Date.now() + timeoutMs;

  while (Date.now() < deadline) {
    await dismissBlockingModals(page);
    const url = page.url();

    if (await isSurgeDialogVisible(page)) {
      return {
        completed: false,
        steps,
        blocked_reason: "surge_dialog",
        page_url: url,
      };
    }

    if (await page.getByText(/add payment method/i).first().isVisible({ timeout: 1200 }).catch(() => false)) {
      return {
        completed: false,
        steps,
        blocked_reason: "payment_method_required",
        page_url: url,
      };
    }

    if (
      await page
        .getByRole("button", { name: /select another ride/i })
        .first()
        .isVisible({ timeout: 800 })
        .catch(() => false)
    ) {
      const snippet = await page.evaluate(() =>
        (document.body.innerText ?? "").replace(/\s+/g, " ").trim().slice(0, 240)
      );
      return {
        completed: false,
        steps,
        blocked_reason: snippet || "booking_blocked",
        page_url: url,
      };
    }

    if (url.includes("/on-trip") || url.includes("/status")) {
      steps.push("on_trip_url");
      return { completed: true, steps, page_url: url };
    }

    const trip = await scrapeTripStatus(page);
    if (trip.has_active_ride) {
      steps.push("active_trip_detected");
      return { completed: true, steps, page_url: trip.page_url ?? url };
    }

    if (url.includes("pickup/refinement")) {
      const nextBtn = page.getByRole("button", { name: /^next$/i }).first();
      if (await nextBtn.isVisible({ timeout: 2000 }).catch(() => false)) {
        await nextBtn.click({ timeout: 5000 });
        steps.push("pickup_next");
        await page.waitForTimeout(2500);
        continue;
      }
    }

    if (url.includes("/go/drop")) {
      const searchBtn = page.getByRole("button", { name: /^search$/i }).first();
      if (await searchBtn.isVisible({ timeout: 2000 }).catch(() => false)) {
        await searchBtn.click({ timeout: 5000 });
        steps.push("drop_search");
        await page.waitForTimeout(3000);
        continue;
      }
    }

    const confirmBtns = page.getByRole("button", { name: /confirm and request/i });
    const confirmCount = await confirmBtns.count().catch(() => 0);
    if (confirmCount > 0) {
      const btn = confirmBtns.nth(confirmCount - 1);
      if (await btn.isVisible({ timeout: 2000 }).catch(() => false)) {
        await btn.click({ timeout: 8000 });
        steps.push("confirm_and_request");
        await page.waitForTimeout(4000);
        continue;
      }
    }

    const confirmOnly = page.getByRole("button", { name: /^confirm$/i }).first();
    if (await confirmOnly.isVisible({ timeout: 1500 }).catch(() => false)) {
      await confirmOnly.click({ timeout: 5000 });
      steps.push("confirm");
      await page.waitForTimeout(2500);
      continue;
    }

    await page.waitForTimeout(Math.min(2000, Math.max(500, deadline - Date.now())));
  }

  return {
    completed: false,
    steps,
    blocked_reason: "wizard_incomplete",
    page_url: page.url(),
  };
}

export type ClickRequestRideResult = { clicked: boolean; button_text: string };

/** Click the product-specific primary CTA (e.g. "Request Share"), not generic Search/Confirm. */
export async function clickRequestRideButton(
  page: Page,
  productLabel = ""
): Promise<ClickRequestRideResult> {
  await dismissBlockingModals(page);

  const patterns = requestButtonNamePatterns(productLabel);
  for (const pattern of patterns) {
    const btn = page.getByRole("button", { name: pattern }).first();
    if (!(await btn.isVisible({ timeout: 2500 }).catch(() => false))) {
      continue;
    }
    const text = ((await btn.innerText().catch(() => "")) || "").trim();
    if (!text || /^search$/i.test(text)) {
      continue;
    }
    await btn.click({ timeout: 5000 });
    return { clicked: true, button_text: text };
  }

  const requestButtons = page.getByRole("button", { name: /^request\b/i });
  const count = await requestButtons.count().catch(() => 0);
  for (let i = 0; i < count; i++) {
    const btn = requestButtons.nth(i);
    const text = ((await btn.innerText().catch(() => "")) || "").trim();
    if (!text || /^search$/i.test(text)) {
      continue;
    }
    if (!/^request\s+/i.test(text)) {
      continue;
    }
    await btn.click({ timeout: 5000 });
    return { clicked: true, button_text: text };
  }

  const fallback = page.locator(
    '[data-testid="request-button"], [class*="RequestButton"] button, button:has-text("Request")'
  );
  if (await fallback.first().isVisible({ timeout: 2000 }).catch(() => false)) {
    const text = ((await fallback.first().innerText().catch(() => "")) || "").trim();
    await fallback.first().click({ timeout: 5000 });
    return { clicked: true, button_text: text || "Request" };
  }

  return { clicked: false, button_text: "" };
}

/** @deprecated Use clickRequestRideButton */
export async function clickPrimaryRideAction(page: Page): Promise<boolean> {
  const result = await clickRequestRideButton(page);
  return result.clicked;
}

export async function isSurgeDialogVisible(page: Page): Promise<boolean> {
  const dialog = page.locator('[role="dialog"]').first();
  if (await dialog.isVisible({ timeout: 1500 }).catch(() => false)) {
    const text = (await dialog.textContent()) ?? "";
    if (/surge|higher|updated|increased|busy/i.test(text)) {
      return true;
    }
  }
  const banner = page
    .locator('[class*="surge"], [class*="Surge"], [data-testid*="surge"]')
    .first();
  if (await banner.isVisible({ timeout: 1000 }).catch(() => false)) {
    return true;
  }
  const acceptSurgeBtn = page.getByRole("button", {
    name: /accept.*(higher|surge|fare)|request anyway|i understand/i,
  });
  return acceptSurgeBtn.first().isVisible({ timeout: 1000 }).catch(() => false);
}

export async function readSurgeDialogFare(page: Page): Promise<{
  fare_text: string;
  cents: number;
  multiplier: number;
  dialog_text: string;
}> {
  const snapshot = await page.evaluate(() => {
    const dialog =
      document.querySelector('[role="dialog"]') ??
      document.querySelector('[class*="modal"], [class*="Modal"]');
    const text = (dialog?.textContent ?? document.body.textContent ?? "")
      .replace(/\s+/g, " ")
      .trim();
    const fareRe = /(?:₹|Rs\.?\s*|[$€£])\s*\d+(?:\.\d{1,2})?/gi;
    const fares = text.match(fareRe) ?? [];
    const lastFare = fares.length > 0 ? fares[fares.length - 1] : "";
    return { text: text.slice(0, 800), lastFare };
  });
  const multiplier = parseSurgeMultiplier(snapshot.text);
  return {
    fare_text: snapshot.lastFare,
    cents: parseFareCents(snapshot.lastFare),
    multiplier,
    dialog_text: snapshot.text,
  };
}

export type RequestProbeResult =
  | {
      outcome: "fare_updated";
      original_estimate_cents: number;
      updated_price_cents: number;
      updated_fare_text: string;
      surge_multiplier: number;
      dialog_text: string;
    }
  | {
      outcome: "no_surge";
      price_cents: number;
      fare_text: string;
      surge_multiplier: number;
      wizard_steps?: string[];
      wizard_blocked?: string;
    }
  | { outcome: "not_clicked" };

export type TripVerification = {
  has_active_ride: boolean;
  status: string;
  driver?: string;
  vehicle?: string;
  eta?: string;
  page_url?: string;
};

/** After Request click, poll m.uber.com for a real active trip (not just a local request_id). */
export async function verifyActiveTripAfterRequest(
  page: Page,
  timeoutMs = bookingTimeoutMs()
): Promise<TripVerification> {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    await dismissBlockingModals(page);
    if (await isSurgeDialogVisible(page)) {
      await page.waitForTimeout(1200);
      continue;
    }
    let trip = await scrapeTripStatus(page);
    if (trip.has_active_ride) {
      return {
        has_active_ride: true,
        status: trip.status || "active",
        driver: trip.driver,
        vehicle: trip.vehicle,
        eta: trip.eta,
        page_url: trip.page_url,
      };
    }
    await navigateToActiveTrip(page);
    trip = await scrapeTripStatus(page);
    if (trip.has_active_ride) {
      return {
        has_active_ride: true,
        status: trip.status || "active",
        driver: trip.driver,
        vehicle: trip.vehicle,
        eta: trip.eta,
        page_url: trip.page_url,
      };
    }
    await page.waitForTimeout(1500);
  }
  const last = await scrapeTripStatus(page);
  return {
    has_active_ride: false,
    status: last.status || "no_active_ride",
    page_url: last.page_url,
  };
}

/** Clicks Request {product}, runs airport/drop wizard, detects surge before accepting. */
export async function probeRequestForSurgeUpdate(
  page: Page,
  originalEstimateCents: number,
  fallbackFareText: string,
  productLabel = ""
): Promise<RequestProbeResult & { request_button_text?: string }> {
  await dismissBlockingModals(page);

  if (page.url().includes("/go/drop")) {
    await confirmDropoffAndReturnToProducts(page);
    await page.waitForTimeout(1000);
  }

  let label = (await readSelectedRideLabel(page)) || productLabel;
  const wantToken = normalizeProductLabel(productLabel).split(/\s+/)[0];
  if (
    wantToken.length >= 2 &&
    label &&
    !label.toLowerCase().includes(wantToken.toLowerCase())
  ) {
    label = productLabel;
  }
  const click = await clickRequestRideButton(page, label);
  if (!click.clicked) {
    return { outcome: "not_clicked" };
  }
  await page.waitForTimeout(2000);

  if (page.url().includes("product-selection") && (await isSurgeDialogVisible(page))) {
    const updated = await readSurgeDialogFare(page);
    const updatedCents =
      updated.cents > 0 ? updated.cents : originalEstimateCents;
    return {
      outcome: "fare_updated",
      original_estimate_cents: originalEstimateCents,
      updated_price_cents: updatedCents,
      updated_fare_text: updated.fare_text || fallbackFareText,
      surge_multiplier: Math.max(updated.multiplier, await detectPageSurge(page)),
      dialog_text: updated.dialog_text,
    };
  }

  const wizard = await completeBookingWizardAfterRequest(page);
  if (wizard.blocked_reason === "surge_dialog") {
    const updated = await readSurgeDialogFare(page);
    const updatedCents =
      updated.cents > 0 ? updated.cents : originalEstimateCents;
    return {
      outcome: "fare_updated",
      original_estimate_cents: originalEstimateCents,
      updated_price_cents: updatedCents,
      updated_fare_text: updated.fare_text || fallbackFareText,
      surge_multiplier: Math.max(updated.multiplier, await detectPageSurge(page)),
      dialog_text: updated.dialog_text,
    };
  }

  const postFare = await page.evaluate(() => {
    const priceEl = document.querySelector(
      '[class*="fare"], [class*="Price"], [class*="price"], [data-testid*="price"]'
    );
    return priceEl?.textContent?.trim() ?? "";
  });
  const cents = parseFareCents(postFare) || originalEstimateCents;
  return {
    outcome: "no_surge",
    price_cents: cents,
    fare_text: postFare || fallbackFareText,
    surge_multiplier: await detectPageSurge(page),
    request_button_text: click.button_text,
    wizard_steps: wizard.steps,
    wizard_blocked: wizard.blocked_reason,
  };
}

/** After user re-confirms, accept surge dialogs and complete the ride request. */
export async function acceptSurgeAndConfirmRide(page: Page): Promise<{
  clicked: boolean;
  surge_multiplier: number;
  dismissed: string[];
  fare_text: string;
  price_cents: number;
}> {
  const dismissed = await dismissBlockingModals(page);
  let surge = await detectPageSurge(page);

  const productLabel = await readSelectedRideLabel(page);

  if (await isSurgeDialogVisible(page)) {
    dismissed.push(...(await dismissBlockingModals(page)));
    surge = Math.max(surge, await detectPageSurge(page));
  }

  const requestClick = await clickRequestRideButton(page, productLabel);
  if (!requestClick.clicked) {
    return { clicked: false, surge_multiplier: surge, dismissed, fare_text: "", price_cents: 0 };
  }

  await page.waitForTimeout(1500);
  dismissed.push(...(await dismissBlockingModals(page)));
  surge = Math.max(surge, await detectPageSurge(page));
  await completeBookingWizardAfterRequest(page);

  const fareText = await page.evaluate(() => {
    const priceEl = document.querySelector(
      '[class*="fare"], [class*="Price"], [class*="price"], [data-testid*="price"]'
    );
    return priceEl?.textContent?.trim() ?? "";
  });

  return {
    clicked: true,
    surge_multiplier: surge,
    dismissed,
    fare_text: fareText,
    price_cents: parseFareCents(fareText),
  };
}

async function hasCancelControl(page: Page): Promise<boolean> {
  const candidates = [
    page.getByRole("button", { name: /cancel\s*(trip|ride)?/i }),
    page.getByRole("link", { name: /cancel\s*(trip|ride)/i }),
    page.getByText(/cancel\s*(trip|ride)/i),
    page.locator('[data-testid*="cancel" i], [aria-label*="Cancel" i]'),
  ];
  for (const loc of candidates) {
    if (await loc.first().isVisible({ timeout: 1200 }).catch(() => false)) {
      return true;
    }
  }
  return false;
}

async function openActiveTripFromHome(page: Page): Promise<boolean> {
  const bottomTrip = page
    .locator(
      '[data-testid*="active-trip"], [data-testid*="trip-banner"], [class*="TripBanner"], [class*="ActiveTrip"], [class*="tripBar"]'
    )
    .first();
  if (await bottomTrip.isVisible({ timeout: 3000 }).catch(() => false)) {
    await bottomTrip.click();
    await page.waitForTimeout(2500);
    return true;
  }

  const track = page
    .getByRole("link", { name: /track|your ride|view (trip|ride)/i })
    .or(page.locator('a[href*="on-trip"], a[href*="/status"]'))
    .first();
  if (await track.isVisible({ timeout: 3000 }).catch(() => false)) {
    await track.click();
    await page.waitForTimeout(2500);
    return true;
  }
  return false;
}

export async function navigateToActiveTrip(page: Page): Promise<boolean> {
  const navTimeout = navigationTimeoutMs();
  const directUrls = [
    "https://m.uber.com/go/on-trip",
    "https://m.uber.com/go/status",
  ];

  for (const url of directUrls) {
    await page.goto(url, { waitUntil: "domcontentloaded", timeout: navTimeout });
    await page.waitForTimeout(2500);
    await dismissBlockingModals(page);
    if (await hasCancelControl(page)) {
      return true;
    }
  }

  await page.goto("https://m.uber.com/go/home", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);
  await dismissBlockingModals(page);
  if (await openActiveTripFromHome(page) && (await hasCancelControl(page))) {
    return true;
  }

  // Stay on m.uber.com — do not use ReceiptActivity (it opens riders.uber.com/trips).
  await page.goto("https://m.uber.com/go/activity", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);
  await dismissBlockingModals(page);

  const ongoing = page
    .getByText(
      /in progress|finding your driver|driver is on the way|driver on the way|arriving|en route|matched with/i
    )
    .first();
  if (await ongoing.isVisible({ timeout: 3000 }).catch(() => false)) {
    const row = ongoing.locator("xpath=ancestor::*[self::a or self::button or @role='button'][1]").first();
    if (await row.isVisible({ timeout: 1000 }).catch(() => false)) {
      await row.click();
      await page.waitForTimeout(2500);
      if (await hasCancelControl(page)) {
        return true;
      }
    }
  }

  const tripCard = page
    .locator('[data-testid*="trip"], [class*="TripCard"], [class*="trip-card"]')
    .first();
  if (await tripCard.isVisible({ timeout: 3000 }).catch(() => false)) {
    await tripCard.click();
    await page.waitForTimeout(2500);
  }

  return hasCancelControl(page);
}

async function clickCancelRideControl(page: Page): Promise<boolean> {
  const direct = [
    () => page.getByRole("button", { name: /^cancel ride$/i }),
    () => page.getByRole("button", { name: /cancel\s*(trip|ride)/i }),
    () => page.getByRole("link", { name: /cancel\s*(trip|ride)/i }),
    () => page.getByText(/cancel\s*(trip|ride)/i),
    () => page.locator('[data-testid*="cancel" i]'),
    () => page.locator('[aria-label*="Cancel" i]'),
    () => page.locator('button:has-text("Cancel")'),
  ];
  for (const make of direct) {
    const target = make().first();
    if (await target.isVisible({ timeout: 2000 }).catch(() => false)) {
      await target.click({ timeout: 5000 });
      return true;
    }
  }

  const menu = page
    .getByRole("button", { name: /more|options|menu/i })
    .or(
      page.locator(
        '[aria-label*="More" i], [aria-label*="Options" i], [data-testid*="overflow" i], [data-testid*="menu" i]'
      )
    )
    .first();
  if (await menu.isVisible({ timeout: 2500 }).catch(() => false)) {
    await menu.click();
    await page.waitForTimeout(1000);
    const item = page
      .getByRole("menuitem", { name: /cancel/i })
      .or(page.getByRole("button", { name: /cancel/i }))
      .or(page.getByText(/cancel\s*(trip|ride)/i))
      .first();
    if (await item.isVisible({ timeout: 3000 }).catch(() => false)) {
      await item.click();
      return true;
    }
  }
  return false;
}

async function confirmCancelRide(page: Page): Promise<void> {
  await dismissBlockingModals(page);
  const confirm = [
    page.getByRole("button", { name: /yes,?\s*cancel/i }),
    page.getByRole("button", { name: /confirm\s*cancel/i }),
    page.getByRole("button", { name: /^cancel\s+(trip|ride)$/i }),
    page.locator('[data-testid*="confirm-cancel" i]'),
    page.getByRole("button", { name: /^cancel$/i }),
  ];
  for (const loc of confirm) {
    const target = loc.first();
    if (await target.isVisible({ timeout: 3000 }).catch(() => false)) {
      await target.click({ timeout: 5000 });
      await page.waitForTimeout(1500);
      await dismissBlockingModals(page);
      return;
    }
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
    const pageUrl = location.href;
    const onTripUrl = /\/go\/(on-trip|status)/i.test(pageUrl);
    const activeMarkers =
      onTripUrl &&
      /finding your driver|driver is on the way|driver on the way|arriving|en route|trip in progress|matched with/i.test(
        body
      );

    const bodyText = document.body.textContent ?? "";
    return {
      statusMessage,
      driver,
      vehicle,
      eta,
      priceText,
      activeMarkers,
      onTripUrl,
      pageUrl,
      bodyHasRupee: bodyText.includes("₹"),
    };
  });

  const status =
    raw.statusMessage ||
    (raw.activeMarkers ? "active" : "") ||
    (raw.driver ? "driver_assigned" : "no_active_ride");

  const hasExplicit =
    Boolean(raw.statusMessage?.trim()) ||
    Boolean(raw.driver?.trim()) ||
    raw.onTripUrl;

  return {
    has_active_ride: Boolean(
      hasExplicit && (raw.activeMarkers || raw.driver || raw.statusMessage)
    ),
    status,
    driver: raw.driver,
    vehicle: raw.vehicle,
    eta: raw.eta,
    price_cents: parseFareCents(raw.priceText),
    currency: raw.priceText.includes("₹") || raw.bodyHasRupee ? "INR" : "USD",
    page_url: raw.pageUrl,
  };
}

export async function cancelActiveRide(page: Page): Promise<{
  cancelled: boolean;
  message: string;
}> {
  const onTrip = await navigateToActiveTrip(page);
  if (!onTrip) {
    return {
      cancelled: false,
      message:
        "No active ride to cancel, or cancel control was not found on m.uber.com (checked /go/on-trip, /go/status, home banner, and activity).",
    };
  }

  if (!(await clickCancelRideControl(page))) {
    return {
      cancelled: false,
      message:
        "Active trip screen opened but no Cancel control was found (tried buttons, links, and overflow menu).",
    };
  }

  await page.waitForTimeout(1500);
  await dismissBlockingModals(page);
  await confirmCancelRide(page);
  await page.waitForTimeout(2000);

  const stillActive = await hasCancelControl(page);
  if (stillActive) {
    return {
      cancelled: false,
      message:
        "Cancel was clicked but the trip still appears active — confirm step may need manual completion in the browser.",
    };
  }

  return { cancelled: true, message: "Ride cancellation submitted on Uber web" };
}
