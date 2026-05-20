#!/usr/bin/env node
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";

const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");
const { DEFAULT_PICKUP, DEFAULT_DESTINATION, browserContextOptions } = await import(
  "./test-route.mjs"
);
const pickup = DEFAULT_PICKUP;
const dest = DEFAULT_DESTINATION;

async function main() {
  const cookies = JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
  const browser = await chromium.launch({
    headless: false,
    executablePath: process.env.PLAYWRIGHT_MCP_EXECUTABLE_PATH?.trim() || undefined,
  });
  const ctx = await browser.newContext(browserContextOptions());
  await ctx.addCookies(cookies);
  const page = await ctx.newPage();
  await page.goto("https://m.uber.com/go/home", { waitUntil: "domcontentloaded", timeout: 60000 });
  await page.waitForTimeout(5000);

  const pickupBox = page.getByRole("combobox").first();
  await pickupBox.click();
  await pickupBox.fill(pickup);
  await page.waitForTimeout(2000);
  await page.getByRole("option").first().click({ timeout: 8000 }).catch(() => page.keyboard.press("Enter"));
  await page.waitForTimeout(1500);

  const destBox = page.getByRole("combobox").nth(1);
  await destBox.click();
  await destBox.fill(dest);
  await page.waitForTimeout(2000);
  await page.getByRole("option").first().click({ timeout: 8000 }).catch(() => page.keyboard.press("Enter"));
  await page.waitForTimeout(5000);

  const fares = await page.evaluate(() => {
    const els = document.querySelectorAll('[data-testid*="product"], [class*="Product"], [class*="price"], li');
    return Array.from(els)
      .slice(0, 15)
      .map((el) => el.textContent?.trim().slice(0, 120))
      .filter(Boolean);
  });
  console.log("fare snippets:", fares);
  await page.screenshot({ path: "inspect-after-route.png", fullPage: true });
  console.log("saved inspect-after-route.png");
  await page.waitForTimeout(30000);
  await browser.close();
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
