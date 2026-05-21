import { existsSync, readFileSync, realpathSync } from "node:fs";
import { chromium, Browser, BrowserContext, Page } from "patchright";
import { loadCookies, saveCookies } from "./session.js";

// Stealth script to patch common bot-detection vectors
const STEALTH_INIT_SCRIPT = `
  // Remove webdriver flag
  Object.defineProperty(navigator, 'webdriver', {
    get: () => undefined,
    configurable: true,
  });

  // Spoof plugins
  Object.defineProperty(navigator, 'plugins', {
    get: () => {
      const arr = [
        { name: 'Chrome PDF Plugin', filename: 'internal-pdf-viewer' },
        { name: 'Chrome PDF Viewer', filename: 'mhjfbmdgcfjbbpaeojofohoefgiehjai' },
        { name: 'Native Client', filename: 'internal-nacl-plugin' },
      ];
      arr.__proto__ = PluginArray.prototype;
      return arr;
    },
  });

  // Spoof languages
  Object.defineProperty(navigator, 'languages', {
    get: () => ['en-US', 'en'],
  });

  // Patch permissions query
  const origQuery = window.navigator.permissions.query;
  window.navigator.permissions.query = (parameters) =>
    parameters.name === 'notifications'
      ? Promise.resolve({ state: Notification.permission, onchange: null })
      : origQuery(parameters);

  // Remove automation-related chrome properties
  delete window.cdc_adoQpoasnfa76pfcZLmcfl_Array;
  delete window.cdc_adoQpoasnfa76pfcZLmcfl_Promise;
  delete window.cdc_adoQpoasnfa76pfcZLmcfl_Symbol;
`;

let browserInstance: Browser | null = null;
let contextInstance: BrowserContext | null = null;
let cachedHeadless: boolean | null = null;
let workflowPage: Page | null = null;
let loginFlowActive = false;

/** Prevents concurrent tools from closing the browser during interactive sign-in. */
export function beginLoginFlow(): void {
  loginFlowActive = true;
}

export function endLoginFlow(): void {
  loginFlowActive = false;
}

export function isLoginFlowActive(): boolean {
  return loginFlowActive;
}

function persistWorkflowPageEnabled(): boolean {
  const raw = process.env.UBER_MCP_PERSIST_PAGE?.trim().toLowerCase();
  return raw === "1" || raw === "true" || raw === "yes";
}

/** Native Windows Node process (not WSL Linux). */
export function isWindows(): boolean {
  return process.platform === "win32";
}

/** True on WSL/WSL2 (common for Arch-on-Windows setups). */
export function isWSL(): boolean {
  if (isWindows()) return false;
  try {
    return readFileSync("/proc/version", "utf8").toLowerCase().includes("microsoft");
  } catch {
    return false;
  }
}

/** WSLg GUI stack (Wayland/X11 forwarded to Windows). */
export function hasWSLg(): boolean {
  if (!isWSL()) return false;
  if (process.env.WAYLAND_DISPLAY?.trim()) return true;
  return existsSync("/mnt/wslg");
}

type WslGpuMode = "auto" | "off" | "wayland" | "x11";

function wslGpuMode(): WslGpuMode {
  const raw = process.env.PLAYWRIGHT_MCP_WSL_GPU?.trim().toLowerCase();
  if (raw === "off" || raw === "wayland" || raw === "x11") return raw;
  return "auto";
}

/** Navigation timeouts are higher on WSL where Chromium startup and DNS can be slower. */
export function navigationTimeoutMs(): number {
  const raw = process.env.PLAYWRIGHT_NAV_TIMEOUT_MS?.trim();
  if (raw) {
    const parsed = Number.parseInt(raw, 10);
    if (Number.isFinite(parsed) && parsed > 0) {
      return parsed;
    }
  }
  return isWSL() ? 60_000 : 30_000;
}

const DEFAULT_BOOKING_TIMEOUT_MS = 300_000; // 5 minutes

/** Max wait for get_ride_options / request_ride wizard (user-approved up to 5 min). */
export function bookingTimeoutMs(): number {
  const raw =
    process.env.PLAYWRIGHT_BOOKING_TIMEOUT_MS?.trim() ??
    process.env.UBER_BROWSER_BOOKING_TIMEOUT_MS?.trim();
  if (raw) {
    const parsed = Number.parseInt(raw, 10);
    if (Number.isFinite(parsed) && parsed > 0) {
      return Math.min(parsed, DEFAULT_BOOKING_TIMEOUT_MS);
    }
  }
  return DEFAULT_BOOKING_TIMEOUT_MS;
}

/** Ensure WSLg display variables are set when the MCP server is spawned without them. */
export function guiEnvironment(): NodeJS.ProcessEnv {
  const env = { ...process.env };
  if (!hasWSLg()) return env;

  if (!env.DISPLAY?.trim()) {
    env.DISPLAY = ":0";
  }
  if (!env.WAYLAND_DISPLAY?.trim()) {
    env.WAYLAND_DISPLAY = "wayland-0";
  }
  const runtimeDir = "/mnt/wslg/runtime-dir";
  if (!env.XDG_RUNTIME_DIR?.trim() && existsSync(runtimeDir)) {
    env.XDG_RUNTIME_DIR = runtimeDir;
  }
  const pulse = "/mnt/wslg/PulseServer";
  if (!env.PULSE_SERVER?.trim() && existsSync(pulse)) {
    env.PULSE_SERVER = pulse;
  }
  return env;
}

function chromiumLaunchArgs(headless: boolean): string[] {
  const args = [
    "--no-sandbox",
    "--disable-blink-features=AutomationControlled",
    "--disable-dev-shm-usage",
    "--disable-infobars",
    "--window-size=1280,800",
  ];

  if (!isWSL()) {
    return args;
  }

  const gpuMode = wslGpuMode();

  if (headless || gpuMode === "off") {
    // Headless on WSL: software path is stable; headful+off is for broken GPU drivers.
    args.push("--disable-gpu", "--no-zygote");
    return args;
  }

  if (!hasWSLg()) {
    console.error(
      "uber-mcp: headful login on WSL without WSLg. Install/enable WSLg (wsl --update) or set DISPLAY to an X server."
    );
    args.push("--disable-gpu");
    return args;
  }

  // Headful + WSLg: do NOT disable GPU — that commonly yields blank/black windows on Windows.
  const useWayland =
    gpuMode === "wayland" ||
    (gpuMode === "auto" && !!process.env.WAYLAND_DISPLAY?.trim());
  if (useWayland) {
    args.push("--enable-features=UseOzonePlatform", "--ozone-platform=wayland");
  } else {
    args.push("--ozone-platform=x11");
  }
  return args;
}

function cloakBrowserExecutablePath(): string | undefined {
  const configured = process.env.PLAYWRIGHT_MCP_EXECUTABLE_PATH?.trim();
  if (!configured) return undefined;

  if (!existsSync(configured)) {
    throw new Error(`PLAYWRIGHT_MCP_EXECUTABLE_PATH does not exist: ${configured}`);
  }

  const realConfigured = realpathSync(configured);
  const realCloakBrowser = realpathSync(chromium.executablePath());
  if (realConfigured !== realCloakBrowser) {
    throw new Error(
      `PLAYWRIGHT_MCP_EXECUTABLE_PATH must point to CloakBrowser: ${realCloakBrowser}`
    );
  }
  return realConfigured;
}

export async function getBrowserContext(headless = true): Promise<BrowserContext> {
  if (contextInstance && cachedHeadless === headless) {
    return contextInstance;
  }

  if (loginFlowActive && contextInstance) {
    throw new Error(
      "uber-mcp: interactive login is in progress; wait for sign-in to finish before other browser tools"
    );
  }

  await closeBrowser();
  cachedHeadless = headless;

  const env = guiEnvironment();
  if (!headless && isWSL()) {
    console.error(
      `uber-mcp: launching headful CloakBrowser (WSLg=${hasWSLg()}, DISPLAY=${env.DISPLAY ?? ""}, WAYLAND=${env.WAYLAND_DISPLAY ?? ""}, gpu=${wslGpuMode()})`
    );
  }

  browserInstance = await chromium.launch({
    headless,
    executablePath: cloakBrowserExecutablePath(),
    timeout: isWSL() ? 120_000 : 60_000,
    args: chromiumLaunchArgs(headless),
    env,
  });

  const lat = Number.parseFloat(process.env.UBER_MCP_LATITUDE?.trim() ?? "13.0067");
  const lng = Number.parseFloat(process.env.UBER_MCP_LONGITUDE?.trim() ?? "80.2206");
  contextInstance = await browserInstance.newContext({
    userAgent:
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
    viewport: { width: 1280, height: 800 },
    locale: process.env.UBER_MCP_LOCALE?.trim() || "en-IN",
    timezoneId: process.env.UBER_MCP_TIMEZONE?.trim() || "Asia/Kolkata",
    geolocation: {
      latitude: Number.isFinite(lat) ? lat : 13.0067,
      longitude: Number.isFinite(lng) ? lng : 80.2206,
    },
    permissions: ["geolocation"],
  });

  const cookies = loadCookies();
  if (cookies && cookies.length > 0) {
    await contextInstance.addCookies(
      cookies as Parameters<BrowserContext["addCookies"]>[0]
    );
  }

  return contextInstance;
}

export async function getPage(): Promise<Page> {
  const ctx = await getBrowserContext();
  const page = await ctx.newPage();
  await page.addInitScript(STEALTH_INIT_SCRIPT);
  return page;
}

export async function saveSessionCookies(): Promise<void> {
  if (!contextInstance) return;
  const cookies = await contextInstance.cookies();
  saveCookies(cookies);
}

export async function closeBrowser(): Promise<void> {
  if (loginFlowActive) {
    return;
  }
  await shutdownBrowser();
}

/** Tear down browser even during login (used before relaunching headful sign-in). */
export async function forceCloseBrowser(): Promise<void> {
  await shutdownBrowser();
}

async function shutdownBrowser(): Promise<void> {
  if (workflowPage && !workflowPage.isClosed()) {
    await workflowPage.close().catch(() => undefined);
  }
  workflowPage = null;
  if (contextInstance) {
    await saveSessionCookies();
    await contextInstance.close().catch(() => undefined);
    contextInstance = null;
  }
  if (browserInstance) {
    await browserInstance.close().catch(() => undefined);
    browserInstance = null;
  }
  cachedHeadless = null;
}

export async function withPage<T>(
  fn: (page: Page) => Promise<T>,
  headless = true
): Promise<T> {
  return withPageInternal(fn, headless, true);
}

/** Interactive login: keep the tab open until handleLogin finishes (no premature page.close). */
export async function withLoginPage<T>(
  fn: (page: Page) => Promise<T>,
  headless = false
): Promise<T> {
  return withPageInternal(fn, headless, false);
}

async function withPageInternal<T>(
  fn: (page: Page) => Promise<T>,
  headless: boolean,
  closePageWhenDone: boolean
): Promise<T> {
  const ctx = await getBrowserContext(headless);
  const reuse =
    persistWorkflowPageEnabled() &&
    workflowPage &&
    !workflowPage.isClosed() &&
    cachedHeadless === headless;

  let page: Page;
  let closeWhenDone = closePageWhenDone;
  if (reuse && workflowPage) {
    page = workflowPage;
    closeWhenDone = false;
  } else {
    page = await ctx.newPage();
    await page.addInitScript(STEALTH_INIT_SCRIPT);
    if (persistWorkflowPageEnabled()) {
      workflowPage = page;
    }
  }

  try {
    const result = await fn(page);
    await saveSessionCookies();
    return result;
  } finally {
    if (closeWhenDone) {
      if (workflowPage === page) {
        workflowPage = null;
      }
      await page.close().catch(() => undefined);
    }
  }
}

export async function navigateToUber(page: Page, path = "/"): Promise<void> {
  const url = `https://www.uber.com${path}`;
  await page.goto(url, { waitUntil: "domcontentloaded", timeout: navigationTimeoutMs() });
  await page.waitForTimeout(1500);
}
