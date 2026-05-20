#!/usr/bin/env node
/**
 * Probe m.uber.com active-trip UI for cancel controls (headful).
 * Usage: node scripts/probe-cancel.mjs [--cancel]
 */
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";
import { fileURLToPath } from "url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");
const doCancel = process.argv.includes("--cancel");

function loadCookies() {
  if (!fs.existsSync(COOKIES_FILE)) {
    console.error("No cookies:", COOKIES_FILE);
    process.exit(1);
  }
  return JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
}

async function dumpControls(page, label) {
  const data = await page.evaluate(() => {
    const items = [];
    for (const el of document.querySelectorAll("button, a, [role='button'], [data-testid]")) {
      const r = el.getBoundingClientRect();
      if (r.width < 20 || r.height < 10 || r.bottom < 0 || r.top > innerHeight * 1.2)
        continue;
      const text = (el.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 120);
      const aria = el.getAttribute("aria-label") ?? "";
      const testid = el.getAttribute("data-testid") ?? "";
      const role = el.getAttribute("role") ?? el.tagName.toLowerCase();
      if (
        !/cancel|trip|track|ride|activity|menu|more|options|driver|arriving|finding|shared/i.test(
          `${text} ${aria} ${testid}`
        )
      )
        continue;
      items.push({ role, text, aria, testid, href: el.getAttribute("href") ?? "" });
    }
    return {
      url: location.href,
      title: document.title,
      bodySnippet: (document.body.textContent ?? "")
        .replace(/\s+/g, " ")
        .slice(0, 800),
      items: items.slice(0, 80),
    };
  });
  console.log(`\n=== ${label} ===`);
  console.log(JSON.stringify(data, null, 2));
}

async function tryLocators(page) {
  const names = [
    ["getByRole button cancel", () => page.getByRole("button", { name: /cancel/i })],
    ["getByRole link cancel", () => page.getByRole("link", { name: /cancel/i })],
    ["getByText Cancel trip", () => page.getByText(/cancel\s+(trip|ride)/i)],
    ["locator aria cancel", () => page.locator('[aria-label*="Cancel" i]')],
    ["locator data-testid cancel", () => page.locator('[data-testid*="cancel" i]')],
    ["button:has-text Cancel", () => page.locator('button:has-text("Cancel")')],
    ["getByTestId activity", () => page.locator('[data-testid*="activity" i]')],
  ];
  for (const [name, fn] of names) {
    const loc = fn().first();
    const visible = await loc.isVisible({ timeout: 2000 }).catch(() => false);
    let text = "";
    if (visible) {
      text = (await loc.textContent().catch(() => ""))?.trim() ?? "";
    }
    console.log(`locator ${name}: visible=${visible} text=${JSON.stringify(text.slice(0, 80))}`);
  }
}

async function clickIfVisible(page, locator, label) {
  if (await locator.isVisible({ timeout: 2500 }).catch(() => false)) {
    await locator.click();
    await page.waitForTimeout(3000);
    console.log(`clicked: ${label} -> ${page.url()}`);
    return true;
  }
  return false;
}

async function navigateActive(page) {
  const navTimeout = 60000;
  const tryUrls = [
    "https://m.uber.com/go/home",
    "https://m.uber.com/go/on-trip",
    "https://m.uber.com/go/status",
    "https://m.uber.com/go/activity",
    "https://m.uber.com/go/activity/trips",
  ];

  for (const url of tryUrls) {
    await page.goto(url, { waitUntil: "domcontentloaded", timeout: navTimeout }).catch(() => {});
    await page.waitForTimeout(3000);
    const hasActive = await page
      .getByText(
        /finding your driver|driver is on the way|arriving|en route|your ride|trip in progress|pickup in|cancel\s+trip|cancel\s+ride|shareperson|shared/i
      )
      .first()
      .isVisible({ timeout: 2000 })
      .catch(() => false);
    console.log(`url ${url} active=${hasActive}`);
    if (hasActive) return;
  }

  await page.goto("https://m.uber.com/go/home", {
    waitUntil: "domcontentloaded",
    timeout: navTimeout,
  });
  await page.waitForTimeout(2500);

  await clickIfVisible(
    page,
    page.getByRole("button", { name: /activity|receipt/i }).first(),
    "activity button"
  );
  await clickIfVisible(
    page,
    page.locator('[data-testid*="activity" i], [href*="activity"]').first(),
    "activity testid/href"
  );
  await clickIfVisible(
    page,
    page.locator('a:has-text("Track"), a:has-text("Your ride"), [href*="on-trip"], [href*="status"]').first(),
    "track link"
  );

  const cards = page.locator(
    '[data-testid*="trip"], [class*="TripCard"], [class*="trip-card"], [class*="ActivityCard"]'
  );
  const n = await cards.count().catch(() => 0);
  console.log("trip cards:", n);
  for (let i = 0; i < Math.min(n, 3); i++) {
    const card = cards.nth(i);
    const text = (await card.textContent().catch(() => ""))?.slice(0, 100) ?? "";
    console.log(`  card[${i}]:`, text.replace(/\s+/g, " "));
    if (/in progress|arriving|finding|active|shared|cancel/i.test(text)) {
      await card.click();
      await page.waitForTimeout(3000);
      console.log("opened active card ->", page.url());
      break;
    }
  }
  if (n > 0 && !(await page.getByText(/cancel/i).first().isVisible({ timeout: 1000 }).catch(() => false))) {
    await cards.first().click();
    await page.waitForTimeout(3000);
    console.log("opened first card ->", page.url());
  }
}

async function attemptCancel(page) {
  const candidates = [
    page.getByRole("button", { name: /cancel/i }),
    page.getByRole("link", { name: /cancel/i }),
    page.getByText(/cancel\s+(trip|ride)/i),
    page.locator('[aria-label*="Cancel" i]'),
    page.locator('[data-testid*="cancel" i]'),
    page.locator('button:has-text("Cancel")'),
  ];
  let clicked = false;
  for (const loc of candidates) {
    const target = loc.first();
    if (await target.isVisible({ timeout: 2000 }).catch(() => false)) {
      await target.click();
      clicked = true;
      console.log("CANCEL: clicked", await target.textContent().catch(() => "?"));
      break;
    }
  }
  if (!clicked) {
    console.log("CANCEL: no primary control");
    return false;
  }
  await page.waitForTimeout(2000);

  const confirmCandidates = [
    page.getByRole("button", { name: /cancel\s+(trip|ride)|yes,?\s*cancel|confirm\s*cancel/i }),
    page.getByRole("button", { name: /^cancel$/i }),
    page.locator('[data-testid*="confirm-cancel" i]'),
  ];
  for (const loc of confirmCandidates) {
    const target = loc.first();
    if (await target.isVisible({ timeout: 3000 }).catch(() => false)) {
      await target.click();
      await page.waitForTimeout(2500);
      console.log("CANCEL: confirm", await target.textContent().catch(() => "?"));
      return true;
    }
  }
  console.log("CANCEL: no confirm (first click may suffice)");
  return true;
}

async function main() {
  const cookies = loadCookies();
  const exe = process.env.PLAYWRIGHT_MCP_EXECUTABLE_PATH?.trim();
  const browser = await chromium.launch({
    headless: false,
    executablePath: exe || undefined,
    timeout: 120000,
  });
  const ctx = await browser.newContext({ viewport: { width: 1400, height: 900 } });
  await ctx.addCookies(cookies);
  const page = await ctx.newPage();

  await navigateActive(page);
  await dumpControls(page, "active trip page");
  await tryLocators(page);

  if (doCancel) {
    const ok = await attemptCancel(page);
    await dumpControls(page, "after cancel");
    console.log("cancel result:", ok);
  }

  const shot = path.join(__dirname, "..", "probe-cancel.png");
  await page.screenshot({ path: shot, fullPage: true });
  console.log("screenshot:", shot);
  await browser.close();
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
