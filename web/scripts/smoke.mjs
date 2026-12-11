// Playwright smoke test against a running server in mock mode.
//   npm run build && npm start &   then   npm run smoke
// Env: BASE_URL (default http://localhost:3000), SHOT_DIR (optional, saves a screenshot per page).
import { createRequire } from "node:module";
import { mkdirSync } from "node:fs";
import { join } from "node:path";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const BASE = process.env.BASE_URL ?? "http://localhost:3000";
const SHOTS = process.env.SHOT_DIR;
if (SHOTS) mkdirSync(SHOTS, { recursive: true });

const errors = [];
let step = "";
const check = (cond, msg) => {
  if (!cond) throw new Error(`${step}: ${msg}`);
};

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1440, height: 1000 }, acceptDownloads: true });
const page = await ctx.newPage();
const preLogin = () => step === "redirect to login" || step === "wrong password";
page.on("console", (m) => {
  if (m.type() !== "error") return;
  // Before login, /auth/me and the failed sign-in answer 401 by design.
  if (preLogin() && m.text().includes("status of 401")) return;
  // The budget step provokes a 409 on purpose.
  if (step === "fleet budget" && m.text().includes("status of 409")) return;
  errors.push(`[${step}] console: ${m.text()}`);
});
page.on("pageerror", (e) => errors.push(`[${step}] pageerror: ${e.message}`));

async function shot(name) {
  if (SHOTS) await page.screenshot({ path: join(SHOTS, `${name}.png`), fullPage: true });
}
const t0 = Date.now();
try {
  step = "redirect to login";
  await page.goto(`${BASE}/datasets`);
  await page.waitForURL(/\/login\?next=%2Fdatasets/);
  await shot("00-login");

  step = "wrong password";
  await page.getByLabel("Username").fill("admin");
  await page.getByLabel("Password").fill("wrong");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("alert").filter({ hasText: "wrong username or password" }).waitFor();

  step = "login";
  await page.getByLabel("Password").fill("admin");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForURL(`${BASE}/datasets`);

  const pages = [
    ["/", "Dashboard"],
    ["/datasets", "Datasets"],
    ["/campaigns", "Campaigns"],
    ["/results", "Results"],
    ["/wordpress", "WordPress inventory"],
    ["/exports", "Exports"],
    ["/fleet", "Fleet"],
    ["/agents", "Agents"],
    ["/settings", "Settings & opt-out"],
    ["/audit", "Audit log"],
  ];
  for (const [i, [path, title]] of pages.entries()) {
    step = `page ${path}`;
    await page.goto(`${BASE}${path}`);
    await page.getByRole("heading", { level: 1, name: title }).waitFor();
    await page.waitForLoadState("networkidle").catch(() => {});
    await page.waitForTimeout(400);
    check(!(await page.getByText("Loading…").first().isVisible().catch(() => false)), "still loading");
    await shot(`${String(i + 1).padStart(2, "0")}-${path === "/" ? "dashboard" : path.slice(1)}`);
  }

  step = "dataset detail";
  await page.goto(`${BASE}/datasets`);
  await page.getByRole("link", { name: "org-zone-2026-12" }).click();
  await page.getByRole("heading", { level: 1, name: "org-zone-2026-12" }).waitFor();
  await page.getByText("Sample domains").waitFor();
  await shot("11-dataset-detail");

  step = "upload dataset";
  await page.goto(`${BASE}/datasets`);
  await page.getByRole("button", { name: "Add dataset" }).click();
  await page.getByLabel("File").setInputFiles({
    name: "smoke-list.csv",
    mimeType: "text/csv",
    buffer: Buffer.from("rank,domain\n1,smoke-one.org\n2,smoke-two.org\n3,smoke-two.org\n"),
  });
  await page.getByRole("cell", { name: "smoke-one.org" }).waitFor();
  check((await page.getByLabel("Domain column").inputValue()) === "domain", "domain column not suggested");
  await shot("12-upload-preview");
  await page.getByRole("button", { name: "Upload and import" }).click();
  await page.getByText("Importing smoke-list").first().waitFor();
  await page.getByRole("link", { name: "smoke-list" }).first().waitFor();

  step = "create campaign";
  await page.goto(`${BASE}/campaigns`);
  await page.getByRole("button", { name: "New campaign" }).click();
  await page.getByLabel("Name", { exact: true }).fill("smoke campaign");
  await page.getByRole("checkbox", { name: /tranco-top-1m/ }).check();
  await page.getByRole("button", { name: "Start campaign" }).click();
  await page.waitForURL(/\/campaigns\/cp_/);
  await page.getByRole("heading", { level: 1, name: "smoke campaign" }).waitFor();
  await page.getByText("running", { exact: true }).first().waitFor({ timeout: 10_000 });
  const pctOf = async () => Number((await page.locator("span.text-2xl").first().innerText()).replace("%", ""));
  const p1 = await pctOf();
  await page.waitForTimeout(4500);
  const p2 = await pctOf();
  check(p2 > p1, `progress did not advance (${p1}% → ${p2}%)`);
  await shot("13-campaign-running");

  step = "pause and resume";
  await page.getByRole("button", { name: "Pause" }).click();
  await page.getByRole("button", { name: "Resume" }).waitFor();
  await page.getByText("paused", { exact: true }).first().waitFor();
  await page.getByRole("button", { name: "Resume" }).click();
  await page.getByRole("button", { name: "Pause" }).waitFor();

  step = "results drawer";
  await page.goto(`${BASE}/results`);
  await page.getByLabel("Outcome").selectOption("http_response");
  await page.waitForTimeout(500);
  await page.locator("tbody tr").first().click();
  await page.getByRole("heading", { name: "Response headers" }).waitFor();
  await shot("14-result-drawer");
  await page.keyboard.press("Escape");

  step = "wordpress export";
  await page.goto(`${BASE}/wordpress`);
  await page.getByLabel("Verdict").selectOption("probable");
  const [dl] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: "Export filtered CSV" }).click()]);
  const csv = await (await dl.createReadStream()).toArray().then((c) => Buffer.concat(c).toString());
  const rows = csv.trim().split("\n");
  check(rows[0].startsWith("host,verdict"), "bad CSV header");
  check(rows.length > 10 && rows.slice(1).every((r) => r.split(",")[1] === "probable"), "CSV not filtered");

  step = "fleet budget";
  await page.goto(`${BASE}/fleet`);
  await page.getByRole("button", { name: "Create droplets" }).click();
  await page.getByLabel("Count", { exact: true }).fill("10");
  await page.getByLabel("Size", { exact: true }).selectOption("c-8");
  await page.getByRole("button", { name: "Create 10 droplets" }).click();
  await page.getByRole("alert").filter({ hasText: "budget" }).waitFor();
  await shot("15-fleet-budget");

  step = "manual agent token";
  await page.goto(`${BASE}/agents`);
  await page.getByRole("button", { name: "Add manual agent" }).click();
  await page.getByLabel("Name", { exact: true }).fill(`smoke-${Date.now().toString(36)}`);
  await page.getByRole("button", { name: "Create agent" }).click();
  await page.getByText("It is shown only once.").waitFor();
  check((await page.getByLabel("Agent token").innerText()).startsWith("ema_"), "no token");

  step = "audit";
  await page.goto(`${BASE}/audit`);
  await page.getByText("agent.create").first().waitFor();

  step = "logout";
  await page.goto(`${BASE}/`);
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.waitForURL(`${BASE}/login`);
} catch (e) {
  errors.push(`FAILED at "${step}": ${e.message.split("\n")[0]}`);
  await shot("zz-failure").catch(() => {});
}
await browser.close();

if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}
console.log(`smoke ok in ${((Date.now() - t0) / 1000).toFixed(1)}s`);
