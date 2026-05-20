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

const listBtn = async (page, label) => {
  console.log(
    label,
    page.url(),
    await page.evaluate(() =>
      Array.from(document.querySelectorAll("button"))
        .map((b) => (b.textContent ?? "").replace(/\s+/g, " ").trim())
        .filter((t) => t && t.length < 80)
    )
  );
};

const browser = await chromium.launch({ headless: false });
const ctx = await browser.newContext(browserContextOptions());
await ctx.addCookies(cookies);
const page = await ctx.newPage();

await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
await page.waitForTimeout(2000);
const sel = await flow.selectRideProduct(page, "Bike Saver", "uber-web-9");
await page.waitForTimeout(1500);
await listBtn(page, "on drop");

await page.getByRole("button", { name: /^search$/i }).click();
await page.waitForTimeout(4000);
await listBtn(page, "after drop search");

const label = sel.label || "Bike Saver";
const req = await flow.clickRequestRideButton(page, label);
console.log("request click:", req);
await page.waitForTimeout(3000);
await listBtn(page, "after request");

const wizard = await flow.completeBookingWizardAfterRequest(page);
console.log("wizard:", wizard);

await page.waitForTimeout(20000);
await browser.close();
