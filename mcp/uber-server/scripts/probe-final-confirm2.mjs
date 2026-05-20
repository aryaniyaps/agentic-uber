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

const body = await page.evaluate(() => document.body.innerText.slice(0, 2000));
console.log("body before confirm:\n", body);

const confirms = page.getByRole("button", { name: /confirm and request/i });
const n = await confirms.count();
console.log("confirm buttons count:", n);
for (let i = 0; i < n; i++) {
  const btn = confirms.nth(i);
  console.log(i, await btn.isVisible(), await btn.innerText());
}
await confirms.last().click({ force: true });
await page.waitForTimeout(5000);

const dialog = await page.locator('[role="dialog"]').first().textContent().catch(() => "");
console.log("dialog:", dialog?.slice(0, 500));
console.log("url:", page.url());
console.log("body after:\n", (await page.evaluate(() => document.body.innerText)).slice(0, 2000));

await page.waitForTimeout(30000);
await browser.close();
