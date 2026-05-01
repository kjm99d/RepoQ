// Capture English-locale, desktop-viewport screenshots of RepoQ for the README guide.
// Usage: node scripts/capture-screenshots.mjs
// Assumes the server is running on http://127.0.0.1:8080 with -dev -insecure-cookie
// (admin/admin bootstrap), and that no provider/codex is configured.

import { chromium } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(__dirname, "..", "..");
const outDir = resolve(repoRoot, "docs", "screenshots");

const BASE = process.env.REPOQ_BASE ?? "http://127.0.0.1:8080";
const USER = process.env.REPOQ_USER ?? "admin";
const PASS = process.env.REPOQ_PASS ?? "admin";

const VIEWPORT = { width: 1440, height: 900 };

async function ensureOutDir() {
  await mkdir(outDir, { recursive: true });
}

async function shot(page, name) {
  const file = resolve(outDir, `${name}.png`);
  await page.screenshot({ path: file, fullPage: false });
  console.log(`captured -> ${file}`);
}

async function settle(page, ms = 600) {
  await page.waitForLoadState("networkidle").catch(() => {});
  await page.waitForTimeout(ms);
}

async function loginIfNeeded(page) {
  if (!page.url().includes("/login")) return;
  await page.fill('input[autocomplete="username"]', USER);
  await page.fill('input[autocomplete="current-password"]', PASS);
  await Promise.all([
    page.waitForURL((u) => !u.toString().includes("/login"), { timeout: 15000 }),
    page.click('button[type="submit"]'),
  ]);
  await settle(page);
}

async function run() {
  await ensureOutDir();
  const browser = await chromium.launch({ headless: true });
  const context = await browser.newContext({
    viewport: VIEWPORT,
    locale: "en-US",
    deviceScaleFactor: 1,
  });

  // Force English UI before any app code runs.
  await context.addInitScript(() => {
    try {
      window.localStorage.setItem("repoq_language", "en");
    } catch {
      // ignore
    }
  });

  const page = await context.newPage();
  page.on("pageerror", (err) => console.warn("pageerror:", err.message));
  page.on("console", (msg) => {
    if (msg.type() === "error") console.warn("console.error:", msg.text());
  });

  // 01 — login screen
  await page.goto(`${BASE}/login`);
  await settle(page);
  await shot(page, "01-login");

  // Sign in with bootstrap admin/admin (-dev mode)
  await loginIfNeeded(page);

  // 02 — Q&A empty state (no provider/branches configured yet)
  await page.goto(`${BASE}/`);
  await settle(page);
  await shot(page, "02-qa-empty");

  // 03 — Dashboard
  await page.goto(`${BASE}/dashboard`);
  await settle(page);
  await shot(page, "03-dashboard");

  // 04..08 — Admin tabs via the ?tab= query alias supported by AdminPage.
  // tab values: settings, sources, access, users, runs.
  const adminTabs = [
    { file: "04-admin-system-settings", tab: "settings" },
    { file: "05-admin-sources", tab: "sources" },
    { file: "06-admin-access", tab: "access" },
    { file: "07-admin-users", tab: "users" },
    { file: "08-admin-runs", tab: "runs" },
  ];
  for (const t of adminTabs) {
    await page.goto(`${BASE}/admin?tab=${t.tab}`);
    await settle(page);
    await shot(page, t.file);
  }

  await context.close();
  await browser.close();
}

run().catch((err) => {
  console.error(err);
  process.exit(1);
});
