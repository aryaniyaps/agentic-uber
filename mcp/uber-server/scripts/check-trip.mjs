#!/usr/bin/env node
import { navigateToActiveTrip, scrapeTripStatus } from "../dist/uber-web-flow.js";
import { withPage } from "../dist/browser.js";

const status = await withPage(async (page) => {
  const onTrip = await navigateToActiveTrip(page);
  const trip = await scrapeTripStatus(page);
  return { onTrip, trip, url: page.url() };
}, false);

console.log("=== ride status ===");
console.log(JSON.stringify(status, null, 2));

const history = await withPage(async (page) => {
  await page.goto("https://m.uber.com/go/activity", {
    waitUntil: "domcontentloaded",
    timeout: 60000,
  });
  await page.waitForTimeout(4000);
  const url = page.url();
  const snippet = await page.evaluate(() =>
    (document.body.textContent ?? "").replace(/\s+/g, " ").slice(0, 1500)
  );
  const rows = await page.evaluate(() => {
    const out = [];
    for (const el of document.querySelectorAll(
      '[data-testid*="trip"], [class*="TripCard"], a, button, [class*="Activity"]'
    )) {
      const t = (el.textContent ?? "").replace(/\s+/g, " ").trim();
      if (t.length < 10 || t.length > 300) continue;
      if (!/SFO|Domestic|Departures|Shared|Share|30|cancel|progress|unfulfilled|May|today/i.test(t))
        continue;
      out.push(t);
    }
    return [...new Set(out)].slice(0, 15);
  });
  return { url, snippet, rows };
}, false);

console.log("\n=== activity / history ===");
console.log(JSON.stringify(history, null, 2));
