#!/usr/bin/env node
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";

const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");
const cookies = JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
const exe = process.env.PLAYWRIGHT_MCP_EXECUTABLE_PATH?.trim();

const browser = await chromium.launch({
  headless: true,
  executablePath: exe || undefined,
});
const ctx = await browser.newContext({ viewport: { width: 1400, height: 900 } });
await ctx.addCookies(cookies);
const page = await ctx.newPage();

await page.goto("https://riders.uber.com/trips", {
  waitUntil: "domcontentloaded",
  timeout: 60000,
});
await page.waitForTimeout(5000);

const data = await page.evaluate(() => {
  const body = (document.body.textContent ?? "").replace(/\s+/g, " ");
  const upcoming = body.includes("no upcoming trips")
    ? "none"
    : body.match(/upcoming[\s\S]{0,400}/i)?.[0]?.slice(0, 400) ?? "unknown";
  const cards = [];
  for (const el of document.querySelectorAll("a, button, [class*='Trip'], li")) {
    const t = (el.textContent ?? "").replace(/\s+/g, " ").trim();
    if (/SFO|Domestic|Departures|Share|30\.00|today|May 20|unfulfilled|cancel/i.test(t) && t.length < 250) {
      cards.push(t);
    }
  }
  return {
    url: location.href,
    upcoming,
    matches: [...new Set(cards)].slice(0, 20),
    bodyHead: body.slice(0, 1200),
  };
});

console.log(JSON.stringify(data, null, 2));
await browser.close();
