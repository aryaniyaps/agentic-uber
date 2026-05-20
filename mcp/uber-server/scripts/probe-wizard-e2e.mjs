#!/usr/bin/env node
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

console.log("route:", DEFAULT_PICKUP, "->", DEFAULT_DESTINATION);

const browser = await chromium.launch({ headless: false });
const ctx = await browser.newContext(browserContextOptions());
await ctx.addCookies(cookies);
const page = await ctx.newPage();

await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
await page.waitForTimeout(2000);

const fares = await flow.scrapeFareCardsFromPage(page);
console.log(
  "fares:",
  fares.map((f, i) => ({ option_id: `uber-web-${i + 1}`, type: f.type, price: f.price }))
);

const cheapestIdx = fares.reduce(
  (best, f, i) => {
    const cents = flow.parseFareCents(f.price);
    return cents > 0 && cents < best.cents ? { idx: i, cents, type: f.type } : best;
  },
  { idx: 0, cents: Number.MAX_SAFE_INTEGER, type: "" }
);
const optionId = `uber-web-${cheapestIdx.idx + 1}`;
console.log("cheapest:", optionId, cheapestIdx.type, cheapestIdx.cents / 100);

const sel = await flow.prepareProductSelectionForRequest(
  page,
  cheapestIdx.type || "Uber",
  optionId
);
console.log("selected:", sel);

const probe = await flow.probeRequestForSurgeUpdate(
  page,
  cheapestIdx.cents,
  fares[cheapestIdx.idx]?.price ?? "",
  sel.label
);
console.log("probe:", JSON.stringify(probe, null, 2));
console.log("url after probe:", page.url());

const verified = await flow.verifyActiveTripAfterRequest(page, 20000);
console.log("verified:", verified);

await page.waitForTimeout(15000);
await browser.close();
