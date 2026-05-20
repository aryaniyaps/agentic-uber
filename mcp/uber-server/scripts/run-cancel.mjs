#!/usr/bin/env node
/** Run cancel_ride with a visible browser. */
import { cancelActiveRide } from "../dist/uber-web-flow.js";
import { withPage } from "../dist/browser.js";

const result = await withPage(async (page) => cancelActiveRide(page), false);
console.log(JSON.stringify(result, null, 2));
process.exit(result.cancelled ? 0 : 1);
