#!/usr/bin/env node
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";
import { fileURLToPath, pathToFileURL } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");
const flow = await import(
  pathToFileURL(path.join(__dirname, "..", "dist", "uber-web-flow.js")).href
);
const { DEFAULT_PICKUP, DEFAULT_DESTINATION, browserContextOptions } = await import(
  "./test-route.mjs"
);

async function dump(page) {
  const info = await page.evaluate(() => ({
    url: location.href,
    h1: Array.from(document.querySelectorAll("h1,h2,h3,p,label")).map((e) =>
      (e.textContent ?? "").replace(/\s+/g, " ").trim()
    ).filter((t) => t.length > 3 && t.length < 120).slice(0, 25),
    buttons: Array.from(document.querySelectorAll("button"))
      .map((b) => (b.textContent ?? "").replace(/\s+/g, " ").trim())
      .filter(Boolean),
    links: Array.from(document.querySelectorAll("a"))
      .map((a) => (a.textContent ?? "").replace(/\s+/g, " ").trim())
      .filter((t) => /confirm|request|next|search|book|pay/i.test(t))
      .slice(0, 15),
  }));
  console.log(JSON.stringify(info, null, 2));
}

const cookies = JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
const browser = await chromium.launch({ headless: false });
const ctx = await browser.newContext(browserContextOptions());
await ctx.addCookies(cookies);
const page = await ctx.newPage();

await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
const sel = await flow.selectRideProduct(page, "Uber", "uber-web-1");
await page.waitForTimeout(800);
await flow.clickRequestRideButton(page, sel.label || "Uber");
await page.waitForTimeout(3000);
console.log("--- after request ---");
await dump(page);

const url = page.url();
if (url.includes("pickup/refinement")) {
  await page.getByRole("button", { name: /^next$/i }).click();
  await page.waitForTimeout(3000);
  console.log("--- after next (pickup) ---");
  await dump(page);
}

if (page.url().includes("/drop")) {
  const search = page.getByRole("button", { name: /^search$/i });
  if (await search.isVisible().catch(() => false)) {
    await search.click();
    await page.waitForTimeout(4000);
    console.log("--- after search on drop ---");
    await dump(page);
  }
}

for (const pat of [/^next$/i, /^confirm$/i, /^request/i, /^done$/i, /^book/i]) {
  const b = page.getByRole("button", { name: pat }).first();
  if (await b.isVisible({ timeout: 1500 }).catch(() => false)) {
    const t = await b.innerText();
    console.log("clicking", pat, t);
    await b.click();
    await page.waitForTimeout(3500);
    console.log("--- after", pat, "---");
    await dump(page);
  }
}

await page.waitForTimeout(20000);
await browser.close();
