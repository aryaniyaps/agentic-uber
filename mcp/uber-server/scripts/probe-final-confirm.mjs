#!/usr/bin/env node
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";
import { fileURLToPath, pathToFileURL } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const flow = await import(
  pathToFileURL(path.join(__dirname, "..", "dist", "uber-web-flow.js")).href
);
const { DEFAULT_PICKUP, DEFAULT_DESTINATION, browserContextOptions } = await import(
  "./test-route.mjs"
);
const cookies = JSON.parse(
  fs.readFileSync(path.join(os.homedir(), ".striderlabs", "uber", "cookies.json"), "utf8")
);

const browser = await chromium.launch({ headless: false });
const ctx = await browser.newContext(browserContextOptions());
await ctx.addCookies(cookies);
const page = await ctx.newPage();

await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
const sel = await flow.selectRideProduct(page, "Uber", "uber-web-1");
await flow.clickRequestRideButton(page, sel.label || "Uber");
await page.waitForTimeout(2500);

await page.getByRole("button", { name: /^next$/i }).click();
await page.waitForTimeout(2500);

const final = page.getByRole("button", { name: /confirm and request/i });
console.log("Confirm and request visible:", await final.isVisible().catch(() => false));
await final.click();
await page.waitForTimeout(8000);

console.log("url:", page.url());
console.log(
  "buttons:",
  await page.evaluate(() =>
    Array.from(document.querySelectorAll("button"))
      .map((b) => (b.textContent ?? "").replace(/\s+/g, " ").trim())
      .filter(Boolean)
  )
);
const trip = await flow.scrapeTripStatus(page);
console.log("trip:", trip);
const verified = await flow.verifyActiveTripAfterRequest(page, 10000);
console.log("verified:", verified);

await page.waitForTimeout(25000);
await browser.close();
