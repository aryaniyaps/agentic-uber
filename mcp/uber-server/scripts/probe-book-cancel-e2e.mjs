#!/usr/bin/env node
/**
 * Headful E2E: book Chennai route then cancel. Logs UI at each step.
 */
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";
import { fileURLToPath, pathToFileURL } from "url";
import { DEFAULT_PICKUP, DEFAULT_DESTINATION, browserContextOptions } from "./test-route.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const flow = await import(
  pathToFileURL(path.join(__dirname, "..", "dist", "uber-web-flow.js")).href
);
const cookies = JSON.parse(
  fs.readFileSync(path.join(os.homedir(), ".striderlabs", "uber", "cookies.json"), "utf8")
);

async function listButtons(page, label) {
  const data = await page.evaluate(() => ({
    url: location.href,
    buttons: Array.from(document.querySelectorAll("button,a,[role='button']"))
      .map((b) => ({
        tag: b.tagName,
        text: (b.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 100),
        aria: b.getAttribute("aria-label") ?? "",
      }))
      .filter((b) => b.text || b.aria)
      .slice(0, 35),
    snippet: (document.body.innerText ?? "").replace(/\s+/g, " ").slice(0, 400),
  }));
  console.log(`\n=== ${label} ===`);
  console.log(JSON.stringify(data, null, 2));
}

const browser = await chromium.launch({ headless: false, timeout: 120000 });
const ctx = await browser.newContext(browserContextOptions());
await ctx.addCookies(cookies);
const page = await ctx.newPage();

console.log("BOOK:", DEFAULT_PICKUP, "->", DEFAULT_DESTINATION);

await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
await page.waitForTimeout(2000);
const fares = await flow.scrapeFareCardsFromPage(page);
const cheapest = fares.reduce(
  (best, f, i) => {
    const c = flow.parseFareCents(f.price);
    return c > 0 && c < best.cents ? { idx: i, cents: c, type: f.type, price: f.price } : best;
  },
  { idx: 0, cents: Number.MAX_SAFE_INTEGER, type: "", price: "" }
);
const optionId = `uber-web-${cheapest.idx + 1}`;
console.log("cheapest:", optionId, cheapest.type, cheapest.price);

const sel = await flow.prepareProductSelectionForRequest(page, cheapest.type, optionId);
console.log("selected:", sel);

const probe = await flow.probeRequestForSurgeUpdate(page, cheapest.cents, cheapest.price, sel.label);
console.log("book probe:", JSON.stringify(probe, null, 2));

const booked = await flow.verifyActiveTripAfterRequest(page, 25000);
console.log("booked verify:", booked);
await listButtons(page, "after book");

if (!booked.has_active_ride) {
  console.log("SKIP cancel — no active trip detected");
  await page.waitForTimeout(20000);
  await browser.close();
  process.exit(1);
}

console.log("\n--- CANCEL ---");
await flow.navigateToActiveTrip(page);
await listButtons(page, "before cancel");

const cancelResult = await flow.cancelActiveRide(page);
console.log("cancelActiveRide:", cancelResult);

await page.waitForTimeout(3000);
await flow.navigateToActiveTrip(page);
const after = await flow.scrapeTripStatus(page);
console.log("after cancel trip status:", after);
await listButtons(page, "after cancel");

await page.waitForTimeout(15000);
await browser.close();
