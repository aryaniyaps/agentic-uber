/**
 * Default Chennai test route for headful probes (override via env).
 */
export const DEFAULT_PICKUP =
  process.env.UBER_MCP_TEST_PICKUP?.trim() || "Kotturpuram, Chennai, Tamil Nadu, India";

export const DEFAULT_DESTINATION =
  process.env.UBER_MCP_TEST_DESTINATION?.trim() ||
  "Phoenix Marketcity, Velachery, Chennai, Tamil Nadu, India";

/** Playwright context tuned for India / Chennai. */
export function browserContextOptions() {
  const lat = Number.parseFloat(process.env.UBER_MCP_LATITUDE?.trim() ?? "13.0067");
  const lng = Number.parseFloat(process.env.UBER_MCP_LONGITUDE?.trim() ?? "80.2206");
  return {
    viewport: { width: 1400, height: 900 },
    locale: process.env.UBER_MCP_LOCALE?.trim() || "en-IN",
    timezoneId: process.env.UBER_MCP_TIMEZONE?.trim() || "Asia/Kolkata",
    geolocation: {
      latitude: Number.isFinite(lat) ? lat : 13.0067,
      longitude: Number.isFinite(lng) ? lng : 80.2206,
    },
    permissions: ["geolocation"],
  };
}
