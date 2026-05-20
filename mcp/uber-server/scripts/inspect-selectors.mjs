#!/usr/bin/env node
import { chromium } from "patchright";
import fs from "fs";
import os from "os";
import path from "path";

const COOKIES_FILE = path.join(os.homedir(), ".striderlabs", "uber", "cookies.json");

function loadCookies() {
  if (!fs.existsSync(COOKIES_FILE)) {
    console.error("No cookies — run login first:", COOKIES_FILE);
    process.exit(1);
  }
  return JSON.parse(fs.readFileSync(COOKIES_FILE, "utf8"));
}

async function deepProbe(page) {
  return page.evaluate(() => {
    const out = [];
    const walk = (root, depth = 0) => {
      if (depth > 8) return;
      const nodes = root.querySelectorAll?.(
        "input, textarea, [contenteditable='true'], [role='combobox'], [role='textbox'], [role='searchbox'], button"
      );
      if (!nodes) return;
      for (const el of nodes) {
        const r = el.getBoundingClientRect();
        if (r.width < 30 || r.height < 8 || r.bottom < 0 || r.top > innerHeight) continue;
        const ph = el.getAttribute?.("placeholder") ?? "";
        const aria = el.getAttribute?.("aria-label") ?? "";
        const testid = el.getAttribute?.("data-testid") ?? "";
        const role = el.getAttribute?.("role") ?? "";
        const tag = el.tagName?.toLowerCase() ?? "";
        if (!ph && !aria && !testid && tag !== "button") continue;
        out.push({
          tag,
          role,
          ph: ph.slice(0, 80),
          aria: aria.slice(0, 80),
          testid: testid.slice(0, 80),
        });
      }
      for (const el of root.querySelectorAll?.("*") ?? []) {
        if (el.shadowRoot) walk(el.shadowRoot, depth + 1);
      }
    };
    walk(document);
    return out.slice(0, 40);
  });
}

async function playwrightProbe(page) {
  const locators = [
    "getByPlaceholder(/pickup|where from|from/i)",
    "getByPlaceholder(/where to|drop|destination/i)",
    "getByRole('combobox')",
    "getByRole('textbox')",
    "locator('input')",
    "locator('[data-testid]')",
  ];
  const results = {};
  for (const name of locators) {
    try {
      let loc;
      if (name.startsWith("getByPlaceholder")) {
        const m = name.match(/getByPlaceholder\((.+)\)/);
        loc = page.getByPlaceholder(new RegExp(m[1].slice(1, -1), "i"));
      } else if (name.startsWith("getByRole")) {
        const m = name.match(/getByRole\('([^']+)'\)/);
        loc = page.getByRole(m[1]);
      } else {
        loc = page.locator(name.replace("locator('", "").replace("')", ""));
      }
      const count = await loc.count();
      results[name] = count;
      if (count > 0 && count <= 5) {
        for (let i = 0; i < count; i++) {
          const el = loc.nth(i);
          results[`${name}[${i}]`] = {
            visible: await el.isVisible().catch(() => false),
            ph: await el.getAttribute("placeholder").catch(() => null),
            aria: await el.getAttribute("aria-label").catch(() => null),
            testid: await el.getAttribute("data-testid").catch(() => null),
          };
        }
      }
    } catch (e) {
      results[name] = `err: ${e.message}`;
    }
  }
  return results;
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

  const url = "https://m.uber.com/go/home";
  console.log("goto", url);
  await page.goto(url, { waitUntil: "networkidle", timeout: 90000 }).catch(() =>
    page.goto(url, { waitUntil: "domcontentloaded", timeout: 90000 })
  );
  await page.waitForTimeout(8000);
  console.log("url:", page.url());
  console.log("deepProbe:", JSON.stringify(await deepProbe(page), null, 2));
  console.log("playwrightProbe:", JSON.stringify(await playwrightProbe(page), null, 2));

  const shot = path.join(process.cwd(), "inspect-m-uber.png");
  await page.screenshot({ path: shot, fullPage: true });
  console.log("screenshot:", shot);

  await browser.close();
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
