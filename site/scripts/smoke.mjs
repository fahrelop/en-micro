// Playwright smoke test of the public site against a REAL controller.
//   BASE_URL=http://localhost:3001 npm run smoke
// Creates one throwaway account (smoke-<time>@example.org). Fails on any page
// error or console error, except the 4xx answers the test provokes on purpose.
import { createRequire } from "node:module";
import { mkdirSync } from "node:fs";
import { join } from "node:path";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const BASE = (process.env.BASE_URL ?? "http://localhost:3001").replace(/\/+$/, "");
const SHOTS = process.env.SHOT_DIR;
if (SHOTS) mkdirSync(SHOTS, { recursive: true });
const t0 = Date.now();
const problems = [];
let expect4xx = false;

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 } });
const page = await ctx.newPage();
page.on("pageerror", (e) => problems.push(`page error on ${page.url()}: ${e.message}`));
page.on("console", (m) => {
  if (m.type() !== "error") return;
  if (expect4xx && /status of 4\d\d/.test(m.text())) return;
  problems.push(`console error on ${page.url()}: ${m.text()}`);
});
const shot = async (name) => SHOTS && page.screenshot({ path: join(SHOTS, `${name}.png`) });
const step = async (name, fn) => {
  try {
    await fn();
  } catch (e) {
    await shot(`FAIL-${name}`).catch(() => {});
    throw new Error(`${name}: ${e.message}`);
  }
};

await step("home", async () => {
  await page.goto(`${BASE}/`);
  await page.getByText("sites indexed").waitFor();
  await page.waitForFunction(() => !document.body.innerText.includes("…\nsites indexed"));
  await shot("home");
});

await step("example query", async () => {
  await page.locator("button", { hasText: 'app="wordpress" && wp.plugin="woocommerce"' }).click();
  await page.waitForURL(/\/search\?q=/);
  await page.locator("article").first().waitFor();
  await page.getByText(/results/).first().waitFor();
  await shot("search");
});

await step("facet adds a condition", async () => {
  await page.getByRole("button", { name: /^nginx/ }).first().click();
  await page.waitForURL((u) => decodeURIComponent(u.toString()).includes('server="nginx"'));
  await page.locator("article").first().waitFor();
});

await step("host page", async () => {
  const host = (await page.locator("article a").first().textContent()).trim();
  await page.locator("article a").first().click();
  await page.waitForURL(/\/host\//);
  await page.getByRole("heading", { name: host }).waitFor();
  await page.getByText("Certificate").first().waitFor();
  await shot("host");
});

await step("bad query shows the error position", async () => {
  expect4xx = true;
  await page.goto(`${BASE}/search?q=${encodeURIComponent('app="joomla" && nope="x"')}`);
  await page.getByRole("alert").getByText(/unknown field/).waitFor();
  expect4xx = false;
});

await step("anonymous page limit offers sign-up", async () => {
  expect4xx = true;
  await page.goto(`${BASE}/search?q=${encodeURIComponent('app="wordpress"')}&page=2`);
  await page.getByRole("alert").getByRole("link", { name: /free account/i }).waitFor();
  expect4xx = false;
});

await step("docs and scanner", async () => {
  await page.goto(`${BASE}/docs`);
  await page.getByRole("cell", { name: "wp.plugin", exact: true }).waitFor();
  await page.goto(`${BASE}/scanner`);
  await page.getByRole("heading", { name: "Opt out" }).waitFor();
  await page.goto(`${BASE}/privacy`);
  await page.getByRole("heading", { name: "Privacy policy" }).waitFor();
  await page.goto(`${BASE}/terms`);
  await page.getByRole("heading", { name: "Terms of use" }).waitFor();
});

await step("sign up, API key, log out", async () => {
  // Sign-in error codes from the Google/GitHub callback are explained.
  await page.goto(`${BASE}/login?error=state`);
  await page.getByRole("alert").getByText(/expired or was opened in another browser/).waitFor();
  await page.goto(`${BASE}/signup`);
  await page.getByLabel("Email").fill(`smoke-${Date.now()}@example.org`);
  await page.getByLabel("Password").fill("smoke-password-1");
  await page.getByRole("button", { name: "Sign up" }).click();
  await page.waitForURL(/\/account/);
  await page.getByRole("button", { name: "Create API key" }).click();
  const key = (await page.getByTestId("api-key").textContent()).trim();
  if (!key.startsWith("eml_")) throw new Error(`bad key ${key}`);
  await shot("account");
  const r = await fetch(`${BASE}/api/lens/v1/search?q=${encodeURIComponent('app="wordpress"')}&size=50`, { headers: { authorization: `Bearer ${key}` } });
  if (r.status !== 200) throw new Error(`API key search: ${r.status}`);
  await page.getByRole("button", { name: "Log out" }).click();
  await page.waitForURL(`${BASE}/`);
  await page.getByRole("link", { name: "Sign up free" }).first().waitFor();
});

await step("theme toggle persists", async () => {
  const dark = () => page.evaluate(() => document.documentElement.classList.contains("dark"));
  const before = await dark();
  await page.getByRole("button", { name: /Switch to (light|dark) theme/ }).click();
  if ((await dark()) === before) throw new Error("toggle did nothing");
  await page.reload();
  if ((await dark()) === before) throw new Error("theme not remembered");
});

await step("phone layout", async () => {
  await page.setViewportSize({ width: 390, height: 844 });
  // Check with wide fonts, whatever this machine has installed: CI falls back to DejaVu, where
  // the header overflowed by 7 px, while narrower local fonts hid it.
  const wideFonts =
    '* { font-family: "DejaVu Sans", Verdana, sans-serif !important; } .font-mono, .font-mono *, code, pre, input { font-family: "DejaVu Sans Mono", "Courier New", monospace !important; }';
  const search = `/search?q=${encodeURIComponent('app="joomla"')}`;
  for (const path of ["/", search, "/docs", "/scanner", "/signup", "/privacy"]) {
    await page.goto(`${BASE}${path}`);
    if (path === search) await page.locator("article").first().waitFor();
    await page.addStyleTag({ content: wideFonts });
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    if (wide > 1) throw new Error(`${path} scrolls sideways on a phone by ${wide}px`);
  }
  await page.goto(`${BASE}${search}`);
  await page.locator("article").first().waitFor();
  await page.getByRole("link", { name: "Docs" }).waitFor();
  await shot("phone-search");
});

await browser.close();
if (problems.length) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log(`smoke ok in ${((Date.now() - t0) / 1000).toFixed(1)}s`);
