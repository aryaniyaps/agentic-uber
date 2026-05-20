#!/usr/bin/env node
/**
 * Headful visual probe for request_ride: logs buttons/radios at each step and screenshots.
 */
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";
import { fileURLToPath, pathToFileURL } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");
const OUT_DIR = path.join(__dirname, "..", "probe-output");
const { DEFAULT_PICKUP, DEFAULT_DESTINATION, browserContextOptions } = await import(
  "./test-route.mjs"
);

const pickup = DEFAULT_PICKUP;
const destination = DEFAULT_DESTINATION;
const optionId = "uber-web-1";

async function listUi(page, label) {
  const data = await page.evaluate(() => {
    const buttons = Array.from(document.querySelectorAll("button"))
      .map((b) => ({
        text: (b.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 120),
        aria: b.getAttribute("aria-label") ?? "",
        visible: b.offsetParent !== null,
        disabled: b.disabled,
      }))
      .filter((b) => b.text || b.aria);

    const radios = Array.from(
      document.querySelectorAll('[role="radio"], input[type="radio"]')
    ).map((r, i) => {
      const row = r.closest('[role="radio"]') ?? r.parentElement;
      return {
        index: i,
        checked:
          r.getAttribute("aria-checked") === "true" ||
          r.checked === true,
        text: (row?.textContent ?? r.textContent ?? "")
          .replace(/\s+/g, " ")
          .trim()
          .slice(0, 140),
      };
    });

    const sticky = Array.from(
      document.querySelectorAll(
        '[class*="Request"], [class*="request"], [data-testid*="request"], footer button, [class*="footer"] button'
      )
    )
      .map((el) => (el.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 120))
      .filter(Boolean);

    return {
      url: location.href,
      title: document.title,
      buttons: buttons.filter((b) => b.visible).slice(0, 40),
      radios: radios.slice(0, 15),
      sticky_request_like: [...new Set(sticky)].slice(0, 10),
      body_snippet: (document.body.innerText ?? "").slice(0, 500),
    };
  });
  console.log(`\n=== ${label} ===`);
  console.log(JSON.stringify(data, null, 2));
  return data;
}

async function main() {
  if (!fs.existsSync(COOKIES_FILE)) {
    console.error("Missing cookies:", COOKIES_FILE);
    process.exit(1);
  }
  fs.mkdirSync(OUT_DIR, { recursive: true });

  const flowPath = path.join(__dirname, "..", "dist", "uber-web-flow.js");
  const flow = await import(pathToFileURL(flowPath).href);

  const cookies = JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
  const exe = process.env.PLAYWRIGHT_MCP_EXECUTABLE_PATH?.trim();
  const browser = await chromium.launch({
    headless: false,
    executablePath: exe || undefined,
    timeout: 120000,
    args: ["--window-size=1400,900"],
  });
  const ctx = await browser.newContext(browserContextOptions());
  await ctx.addCookies(cookies);
  const page = await ctx.newPage();

  const shot = async (name) => {
    const p = path.join(OUT_DIR, `${name}.png`);
    await page.screenshot({ path: p, fullPage: true });
    console.log("screenshot:", p);
  };

  try {
    console.log("Step 1: fillRouteOnUberWeb (pickup, dest, Search)");
    await flow.fillRouteOnUberWeb(page, pickup, destination);
    await page.waitForTimeout(2000);
    await listUi(page, "after-search");
    await shot("01-after-search");

    const hasRows = await flow.waitForRideOptionRows(page);
    console.log("waitForRideOptionRows:", hasRows);

    console.log("\nStep 2: selectRideProduct", optionId);
    const selection = await flow.selectRideProduct(page, "Uber", optionId);
    console.log("selection:", selection);
    await page.waitForTimeout(1500);
    await listUi(page, "after-select-option");
    await shot("02-after-select");

    const label = await flow.readSelectedRideLabel(page);
    console.log("readSelectedRideLabel:", label);
    console.log("requestButtonNamePatterns:", flow.requestButtonNamePatterns(label).map((r) => r.source));

    console.log("\nStep 3: probeRequestForSurgeUpdate (Request + wizard)");
    const probe = await flow.probeRequestForSurgeUpdate(page, 0, "", label);
    console.log("probe:", probe);
    await page.waitForTimeout(2000);
    await listUi(page, "after-probe");
    await shot("03-after-probe");

    console.log("\nStep 4: verifyActiveTripAfterRequest");
    const verified = await flow.verifyActiveTripAfterRequest(page, 15000);
    console.log("verified:", verified);
    await shot("04-after-verify");

    const trip = await flow.scrapeTripStatus(page);
    console.log("scrapeTripStatus:", trip);

    console.log("\nDone. Browser stays open 45s for visual inspection...");
    await page.waitForTimeout(45000);
  } catch (e) {
    console.error("PROBE ERROR:", e);
    await shot("error");
    await page.waitForTimeout(20000);
    process.exitCode = 1;
  } finally {
    await browser.close();
  }
}

main();
