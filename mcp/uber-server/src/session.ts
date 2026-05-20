import fs from "fs";
import os from "os";
import path from "path";

const SESSION_DIR = path.join(os.homedir(), ".striderlabs", "uber");
const COOKIES_FILE = path.join(SESSION_DIR, "cookies.json");
<<<<<<< HEAD
const AUTH_FILE = path.join(SESSION_DIR, "auth.json");
const ROUTE_FILE = path.join(SESSION_DIR, "route.json");

=======
const COOKIES_IMPORT_FILE = path.join(SESSION_DIR, "cookies.import.json");
const AUTH_FILE = path.join(SESSION_DIR, "auth.json");
const ROUTE_FILE = path.join(SESSION_DIR, "route.json");

export type PlaywrightCookie = {
  name: string;
  value: string;
  domain: string;
  path: string;
  expires?: number;
  httpOnly?: boolean;
  secure?: boolean;
  sameSite?: "Strict" | "Lax" | "None";
};

>>>>>>> 7f76eba (Improve Windows browser auth and m.uber.com ride selectors for real fares.)
export interface AuthInfo {
  identifier: string; // email or phone
  loggedInAt: string;
  name?: string;
}

export interface RouteInfo {
  pickup?: string;
  destination?: string;
}

export function ensureSessionDir(): void {
  fs.mkdirSync(SESSION_DIR, { recursive: true });
}

export function saveCookies(cookies: unknown[]): void {
  ensureSessionDir();
  fs.writeFileSync(COOKIES_FILE, JSON.stringify(cookies, null, 2));
}

export function loadCookies(): unknown[] | null {
  if (!fs.existsSync(COOKIES_FILE)) return null;
  try {
    return JSON.parse(fs.readFileSync(COOKIES_FILE, "utf-8"));
  } catch {
    return null;
  }
}

export function clearCookies(): void {
  if (fs.existsSync(COOKIES_FILE)) fs.unlinkSync(COOKIES_FILE);
  if (fs.existsSync(AUTH_FILE)) fs.unlinkSync(AUTH_FILE);
  if (fs.existsSync(ROUTE_FILE)) fs.unlinkSync(ROUTE_FILE);
}

export function saveAuth(info: AuthInfo): void {
  ensureSessionDir();
  fs.writeFileSync(AUTH_FILE, JSON.stringify(info, null, 2));
}

export function loadAuth(): AuthInfo | null {
  if (!fs.existsSync(AUTH_FILE)) return null;
  try {
    return JSON.parse(fs.readFileSync(AUTH_FILE, "utf-8")) as AuthInfo;
  } catch {
    return null;
  }
}

export function isLoggedIn(): boolean {
  return fs.existsSync(COOKIES_FILE) && fs.existsSync(AUTH_FILE);
}

export function saveRoute(route: RouteInfo): void {
  ensureSessionDir();
  const existing = loadRoute() ?? {};
  fs.writeFileSync(ROUTE_FILE, JSON.stringify({ ...existing, ...route }, null, 2));
}

export function loadRoute(): RouteInfo | null {
  if (!fs.existsSync(ROUTE_FILE)) return null;
  try {
    return JSON.parse(fs.readFileSync(ROUTE_FILE, "utf-8")) as RouteInfo;
  } catch {
    return null;
  }
}

export function clearRoute(): void {
  if (fs.existsSync(ROUTE_FILE)) fs.unlinkSync(ROUTE_FILE);
}

export function getSessionDir(): string {
  return SESSION_DIR;
}
<<<<<<< HEAD
=======

export function cookiesImportPath(): string {
  return COOKIES_IMPORT_FILE;
}

function normalizeSameSite(raw: unknown): "Strict" | "Lax" | "None" | undefined {
  if (typeof raw !== "string") return undefined;
  const v = raw.trim();
  if (v === "Strict" || v === "Lax" || v === "None") return v;
  if (v.toLowerCase() === "strict") return "Strict";
  if (v.toLowerCase() === "lax") return "Lax";
  if (v.toLowerCase() === "none") return "None";
  return undefined;
}

function normalizeCookie(raw: unknown): PlaywrightCookie | null {
  if (!raw || typeof raw !== "object") return null;
  const c = raw as Record<string, unknown>;
  const name = typeof c.name === "string" ? c.name.trim() : "";
  const value = typeof c.value === "string" ? c.value : String(c.value ?? "");
  const domain = typeof c.domain === "string" ? c.domain.trim() : "";
  const path = typeof c.path === "string" && c.path.trim() ? c.path.trim() : "/";
  if (!name || !domain) return null;
  const out: PlaywrightCookie = { name, value, domain, path };
  if (typeof c.expires === "number") out.expires = c.expires;
  if (typeof c.httpOnly === "boolean") out.httpOnly = c.httpOnly;
  if (typeof c.secure === "boolean") out.secure = c.secure;
  const sameSite = normalizeSameSite(c.sameSite);
  if (sameSite) out.sameSite = sameSite;
  return out;
}

export function parseCookiesPayload(raw: unknown): PlaywrightCookie[] {
  let list: unknown[] | null = null;
  if (Array.isArray(raw)) {
    list = raw;
  } else if (raw && typeof raw === "object") {
    const obj = raw as Record<string, unknown>;
    if (Array.isArray(obj.cookies)) list = obj.cookies;
  }
  if (!list || list.length === 0) {
    throw new Error("cookies payload must be a non-empty JSON array (or { \"cookies\": [...] })");
  }
  const out: PlaywrightCookie[] = [];
  for (const item of list) {
    const cookie = normalizeCookie(item);
    if (cookie) out.push(cookie);
  }
  if (out.length === 0) {
    throw new Error("no valid cookies found (need name, value, domain per cookie)");
  }
  const uberish = out.some(
    (c) => c.domain.includes("uber.com") || c.domain.includes("uber")
  );
  if (!uberish) {
    throw new Error("no uber.com cookies found — export cookies while logged in on riders.uber.com");
  }
  return out;
}

export function loadCookiesImportFile(): PlaywrightCookie[] {
  if (!fs.existsSync(COOKIES_IMPORT_FILE)) {
    throw new Error(`cookie import file not found: ${COOKIES_IMPORT_FILE}`);
  }
  const raw = JSON.parse(fs.readFileSync(COOKIES_IMPORT_FILE, "utf-8")) as unknown;
  return parseCookiesPayload(raw);
}

export function importCookiesPayload(raw: unknown): number {
  const cookies = parseCookiesPayload(raw);
  saveCookies(cookies);
  const existing = loadAuth();
  saveAuth({
    identifier: existing?.identifier ?? "windows-handoff",
    loggedInAt: new Date().toISOString(),
    name: existing?.name,
  });
  if (fs.existsSync(COOKIES_IMPORT_FILE)) {
    fs.unlinkSync(COOKIES_IMPORT_FILE);
  }
  return cookies.length;
}
>>>>>>> 7f76eba (Improve Windows browser auth and m.uber.com ride selectors for real fares.)
