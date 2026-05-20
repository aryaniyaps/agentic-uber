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

const browser = await chromium.launch({ headless: false });
const ctx = await browser.newContext(browserContextOptions());
await ctx.addCookies(cookies);
const page = await ctx.newPage();

await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
await page.waitForTimeout(2000);
console.log("after search:", page.url());

const sel = await flow.selectRideProduct(page, "Bike Saver", "uber-web-9");
console.log("after select:", page.url(), sel);
const buttons = await page.evaluate(() =>
  Array.from(document.querySelectorAll("button"))
    .map((b) => (b.textContent ?? "").replace(/\s+/g, " ").trim())
    .filter(Boolean)
);
console.log("buttons:", buttons);

await page.waitForTimeout(15000);
await browser.close();
