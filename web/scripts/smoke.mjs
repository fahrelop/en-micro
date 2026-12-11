// Playwright smoke test of the admin UI against a REAL controller.
//
//   EM_API_URL=http://127.0.0.1:8080 npm run build && EM_API_URL=… npm start &
//   BASE_URL=http://localhost:3000 EM_ADMIN_USER=admin EM_ADMIN_PASSWORD=… npm run smoke
//
// Env: BASE_URL (default http://localhost:3000), EM_ADMIN_USER, EM_ADMIN_PASSWORD (required),
// SHOT_DIR (optional: a screenshot per page).
//
// Safe on production: it never creates droplets or changes settings. It creates only its own
// records and removes them again: a 3-host dataset of reserved *.invalid names (deleted), a
// campaign on it (stopped; *.invalid never resolves, so nothing is contacted), a manual agent
// (revoked) and an opt-out (deleted). It makes one wrong login (the limit is 5 per minute).
import { createRequire } from "node:module";
import { mkdirSync } from "node:fs";
import { join } from "node:path";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const BASE = (process.env.BASE_URL ?? "http://localhost:3000").replace(/\/+$/, "");
const USER = process.env.EM_ADMIN_USER;
const PASS = process.env.EM_ADMIN_PASSWORD;
if (!USER || !PASS) {
  console.error("EM_ADMIN_USER and EM_ADMIN_PASSWORD are required");
  process.exit(2);
}
const SHOTS = process.env.SHOT_DIR;
if (SHOTS) mkdirSync(SHOTS, { recursive: true });
const RUN = `smoke-${Date.now().toString(36)}`;

const errors = [];
let step = "";
const check = (cond, msg) => {
  if (!cond) throw new Error(`${step}: ${msg}`);
};

const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1440, height: 1000 }, acceptDownloads: true });
const page = await ctx.newPage();
const expected401 = () => step === "redirect to login" || step === "wrong password" || step === "logout";
page.on("console", (m) => {
  if (m.type() !== "error") return;
  if (expected401() && m.text().includes("status of 401")) return;
  // Cleanup retries deleting the dataset until its campaign has finished stopping.
  if (step === "cleanup" && m.text().includes("status of 409")) return;
  errors.push(`[${step}] console: ${m.text()}`);
});
page.on("pageerror", (e) => errors.push(`[${step}] pageerror: ${e.message}`));
page.on("response", (r) => {
  if (r.url().includes("/api/") && r.status() >= 500) errors.push(`[${step}] ${r.status()} ${r.url()}`);
});

async function shot(name) {
  if (SHOTS) await page.screenshot({ path: join(SHOTS, `${name}.png`), fullPage: true });
}
const api = (path, init = {}) =>
  page.evaluate(
    async ([p, i]) => {
      const r = await fetch(`/api/v1${p}`, { credentials: "include", ...i, headers: { "Content-Type": "application/json" } });
      return { status: r.status, body: r.status === 204 ? null : await r.json().catch(() => null) };
    },
    [path, init],
  );

const t0 = Date.now();
let datasetId, campaignId, agentName;
try {
  step = "redirect to login";
  await page.goto(`${BASE}/datasets`);
  await page.waitForURL(/\/login\?next=%2Fdatasets/);
  await shot("00-login");

  step = "wrong password";
  await page.getByLabel("Username").fill(USER);
  await page.getByLabel("Password").fill(`${PASS}-wrong`);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("alert").filter({ hasText: /username or password/i }).waitFor();

  step = "login";
  await page.getByLabel("Password").fill(PASS);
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
    check(!(await page.getByText("API unreachable").isVisible().catch(() => false)), "health pill says API unreachable");
    await shot(`${String(i + 1).padStart(2, "0")}-${path === "/" ? "dashboard" : path.slice(1)}`);
  }

  step = "upload dataset";
  await page.goto(`${BASE}/datasets`);
  await page.getByRole("button", { name: "Add dataset" }).click();
  await page.getByLabel("File").setInputFiles({
    name: `${RUN}.csv`,
    mimeType: "text/csv",
    buffer: Buffer.from(`rank;domain\n1;a.${RUN}.invalid\n2;b.${RUN}.invalid\n3;b.${RUN}.invalid\n`),
  });
  await page.getByRole("cell", { name: `a.${RUN}.invalid` }).waitFor();
  check((await page.getByLabel("Domain column").inputValue()) === "domain", "domain column not suggested");
  await shot("11-upload-preview");
  await page.getByRole("button", { name: "Upload and import" }).click();
  await page.getByRole("link", { name: RUN }).first().waitFor({ timeout: 30_000 });

  step = "dataset ready";
  for (let i = 0; i < 60; i++) {
    const r = await api(`/datasets?q=${RUN}`);
    const ds = r.body?.items?.find((d) => d.name === RUN);
    if (ds?.status === "ready") {
      datasetId = ds.id;
      check(ds.domains === 2 && ds.duplicates_removed === 1, `counts ${ds.domains}/${ds.duplicates_removed}`);
      break;
    }
    check(ds?.status !== "failed", `import failed: ${ds?.error}`);
    await page.waitForTimeout(500);
  }
  check(datasetId, "dataset never became ready");
  await page.getByRole("link", { name: RUN }).first().click();
  await page.getByRole("heading", { level: 1, name: RUN }).waitFor();
  await page.getByText("Sample domains").waitFor();
  await shot("12-dataset-detail");

  step = "create campaign";
  await page.goto(`${BASE}/campaigns`);
  await page.getByRole("button", { name: "New campaign" }).click();
  await page.getByLabel("Name", { exact: true }).fill(RUN);
  await page.getByRole("checkbox", { name: new RegExp(RUN) }).check();
  await page.getByRole("button", { name: "Start campaign" }).click();
  await page.waitForURL(/\/campaigns\/cp_/);
  campaignId = page.url().split("/campaigns/")[1];
  await page.getByRole("heading", { level: 1, name: RUN }).waitFor();
  await shot("13-campaign");

  step = "stop campaign";
  const status = (await api(`/campaigns/${campaignId}`)).body?.status;
  if (status === "running" || status === "paused" || status === "queued") {
    await page.getByRole("button", { name: "Stop" }).click();
    await page.getByRole("button", { name: "Stop campaign" }).click();
    await page.getByText(/stopping|stopped/).first().waitFor();
  }

  step = "results";
  await page.goto(`${BASE}/results`);
  await page.waitForLoadState("networkidle").catch(() => {});
  if (await page.locator("tbody tr").first().isVisible().catch(() => false)) {
    await page.locator("tbody tr").first().click();
    await page.getByRole("heading", { name: "Timing" }).waitFor();
    await shot("14-result-drawer");
    await page.keyboard.press("Escape");
  }

  step = "wordpress csv";
  await page.goto(`${BASE}/wordpress`);
  const [dl] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: /Export (filtered )?CSV/ }).click()]);
  const csv = await (await dl.createReadStream()).toArray().then((c) => Buffer.concat(c).toString());
  check(csv.startsWith("host,"), "bad CSV header");

  step = "fleet (read only)";
  await page.goto(`${BASE}/fleet`);
  if (await page.getByRole("button", { name: "Create droplets" }).isVisible().catch(() => false)) {
    await page.getByRole("button", { name: "Create droplets" }).click();
    await page.getByRole("dialog").waitFor();
    await shot("15-fleet-create-dialog");
    await page.keyboard.press("Escape"); // never create droplets from the smoke test
  }

  step = "manual agent";
  agentName = RUN;
  await page.goto(`${BASE}/agents`);
  await page.getByRole("button", { name: "Add manual agent" }).click();
  await page.getByLabel("Name", { exact: true }).fill(agentName);
  await page.getByRole("button", { name: "Create agent" }).click();
  await page.getByText("It is shown only once.").waitFor();
  check((await page.getByLabel("Agent token").innerText()).startsWith("ema_"), "no token");

  step = "audit";
  await page.goto(`${BASE}/audit`);
  await page.getByText("agent.create").first().waitFor();
} catch (e) {
  errors.push(`FAILED at "${step}": ${e.message.split("\n")[0]}`);
  await shot("zz-failure").catch(() => {});
}

// Cleanup through the API (session cookie), even after a failure.
step = "cleanup";
try {
  const agents = (await api("/agents")).body?.items ?? [];
  for (const a of agents.filter((a) => a.name === agentName)) await api(`/agents/${a.id}`, { method: "DELETE" });
  if (campaignId) await api(`/campaigns/${campaignId}/stop`, { method: "POST" });
  if (datasetId) {
    for (let i = 0; i < 20; i++) {
      const r = await api(`/datasets/${datasetId}`, { method: "DELETE" });
      if (r.status < 300 || r.status === 404) break;
      await page.waitForTimeout(1000); // campaign still stopping
    }
  }
  step = "logout";
  await page.goto(`${BASE}/`);
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.waitForURL(/\/login/);
} catch (e) {
  errors.push(`FAILED at "${step}": ${e.message.split("\n")[0]}`);
}
await browser.close();

if (errors.length) {
  console.error(errors.join("\n"));
  process.exit(1);
}
console.log(`smoke ok in ${((Date.now() - t0) / 1000).toFixed(1)}s`);
