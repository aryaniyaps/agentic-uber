#!/usr/bin/env node
/** Continue after Request — click Next and log following screens. */
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";
import { fileURLToPath, pathToFileURL } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");
const OUT_DIR = path.join(__dirname, "..", "probe-output");

async function listButtons(page, label) {
  const data = await page.evaluate(() =>
    Array.from(document.querySelectorAll("button"))
      .map((b) => ({
        text: (b.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 100),
        aria: b.getAttribute("aria-label") ?? "",
        disabled: b.disabled,
        visible: b.offsetParent !== null,
      }))
      .filter((b) => b.visible && (b.text || b.aria))
  );
  console.log(`\n=== ${label} (${page.url()}) ===`);
  console.log(JSON.stringify(data, null, 2));
  return data;
}

async function main() {
  const flowPath = path.join(__dirname, "..", "dist", "uber-web-flow.js");
  const flow = await import(pathToFileURL(flowPath).href);
  const cookies = JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
  const { DEFAULT_PICKUP, DEFAULT_DESTINATION, browserContextOptions } = await import(
    "./test-route.mjs"
  );
  const browser = await chromium.launch({ headless: false, timeout: 120000 });
  const ctx = await browser.newContext(browserContextOptions());
  await ctx.addCookies(cookies);
  const page = await ctx.newPage();
  fs.mkdirSync(OUT_DIR, { recursive: true });

  await flow.fillRouteOnUberWeb(page, DEFAULT_PICKUP, DEFAULT_DESTINATION);
  await flow.selectRideProduct(page, "Uber", "uber-web-1");
  await page.waitForTimeout(1000);
  const label = (await flow.readSelectedRideLabel(page)) || "Uber";
  await flow.clickRequestRideButton(page, label);
  await page.waitForTimeout(2500);
  await listButtons(page, "pickup-refinement");
  await page.screenshot({ path: path.join(OUT_DIR, "05-pickup-refine.png"), fullPage: true });

  const next = page.getByRole("button", { name: /^next$/i }).first();
  if (await next.isVisible({ timeout: 5000 }).catch(() => false)) {
    await next.click();
    await page.waitForTimeout(4000);
    await listButtons(page, "after-next");
    await page.screenshot({ path: path.join(OUT_DIR, "06-after-next.png"), fullPage: true });

    for (const name of ["Confirm", "Request", "Done", "Book", "Pay"]) {
      const btn = page.getByRole("button", { name: new RegExp(name, "i") }).first();
      if (await btn.isVisible({ timeout: 2000 }).catch(() => false)) {
        const t = await btn.innerText();
        console.log(`found button matching ${name}:`, t);
      }
    }

    const confirm = page.getByRole("button", { name: /^confirm$/i }).first();
    if (await confirm.isVisible({ timeout: 3000 }).catch(() => false)) {
      await confirm.click();
      await page.waitForTimeout(4000);
      await listButtons(page, "after-confirm");
      await page.screenshot({ path: path.join(OUT_DIR, "07-after-confirm.png"), fullPage: true });
    }

    const req2 = await flow.clickRequestRideButton(page, label);
    console.log("second request click:", req2);
    await page.waitForTimeout(4000);
    await listButtons(page, "after-second-request");
    await page.screenshot({ path: path.join(OUT_DIR, "08-after-second-request.png"), fullPage: true });
  }

  const verified = await flow.verifyActiveTripAfterRequest(page, 12000);
  console.log("verified:", verified);
  await page.waitForTimeout(30000);
  await browser.close();
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
