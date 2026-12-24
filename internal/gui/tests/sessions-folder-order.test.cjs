// Run with Node's test runner and Playwright on the module path; see README.md.
// AMangelooo's #11175: merging c: and C: grouped A,C before B, although
// the API returned A,B,C newest first. Keep that order, including equal
// timestamps, after filtering and redrawing. Slash variants merge too;
// POSIX paths differing in case remain separate. No real sessions or API.
// Extends the coverage of Batianxieshen1's existing fix (93e4716).
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(process.env.MAGPIE_ASSETS || path.join(__dirname, "../assets"));
const cases = [
  { name: "drive case", cwds: ["c:\\work\\demo", "C:\\work\\demo"] },
  { name: "reversed drive case", cwds: ["C:\\work\\demo", "c:\\work\\demo"] },
  { name: "Windows slashes", cwds: ["C:\\work\\demo", "C:/work/demo/"] },
  { name: "UNC spelling", cwds: ["\\\\server\\share\\demo", "//SERVER/share/demo/"] },
  { name: "POSIX trailing slash", cwds: ["/home/me/work/demo", "/home/me/work/demo/"] },
  { name: "one spelling", cwds: ["/home/me/work/demo", "/home/me/work/demo"] },
  { name: "POSIX case", cwds: ["/home/me/work/Demo", "/home/me/work/demo"], separate: true },
  { name: "other folders", agent: "claude", other: true, cwds: ["C:\\Users\\me\\.cache\\demo", "c:\\Users\\me\\.cache\\demo"] },
];
function sessionsOf(c, tied) {
  return ["a", "b", "c"].map((id, i) => ({
    agent: c.agent || "codex", id, cwd: c.cwds[i % 2], title: `order ${id}`,
    start: "2026-12-22T08:00:00Z",
    last: tied ? "2026-12-22T09:55:00Z" : ["2026-12-22T10:00:00Z", "2026-12-22T09:55:00Z", "2026-12-22T09:50:00Z"][i],
    models: [], messages: 4, files: 1, size: 1024, deletable: true,
    resume: `codex resume ${id}`,
  }));
}
function serve(lang, sessions) {
  const agent = sessions[0].agent;
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/sessions/manage") return json({
      agents: [{ agent, count: sessions.length, deletable: true, name: agent, icon: "openai" }],
      agent, home: "C:\\Users\\me", sessions, trash: [],
    });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const list = (v, fallback) => v ? v.split(",") : fallback;
for (const engine of list(process.env.BROWSER, ["chromium", "webkit"])) {
  for (const lang of list(process.env.LANGS, ["en", "zh", "zh-TW", "ja", "de", "ko"])) {
    for (const width of list(process.env.WIDTHS, ["1000", "420"]).map(Number)) {
      test(`${engine} ${lang} ${width}px: merged folders keep the API session order`, async (t) => {
        const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
        t.after(() => browser.close());
        for (const c of cases) for (const tied of [false, true]) {
          await t.test(`${c.name}, ${tied ? "equal" : "different"} last times`, async () => {
            const context = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" });
            try {
              const page = await context.newPage();
              page.setDefaultTimeout(5000);
              page.setDefaultNavigationTimeout(60000);
              const errors = [];
              page.on("pageerror", (e) => errors.push(e.message));
              await page.route("**/*", serve(lang, sessionsOf(c, tied)));
              await page.goto("http://magpie.test/?view=providers");
              await page.evaluate(() => show("sessions"));
              const view = page.locator("#view-sessions");
              if (c.other) await view.locator(".sm-others-fold").click();
              const folders = view.locator(`${c.other ? ".sm-others" : ".sm-folders"} > .sm-group`);
              await folders.first().waitFor();
              const fold = folders.first().locator(":scope > .row.sm-folder .fold");
              if (await fold.getAttribute("aria-expanded") !== "true") await fold.click();
              assert.equal(await folders.count(), c.separate ? 2 : 1, "only equivalent paths merge");
              const ids = () => folders.first().locator(":scope > .sm-item > .row.sm-sess").evaluateAll((rows) => rows.map((r) => r.dataset.id));
              const expected = c.separate ? ["a", "c"] : ["a", "b", "c"];
              if (process.env.ARTIFACT_DIR && c.name === "drive case" && !tied) {
                await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
                await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `${engine}-${lang}-${width}-session-order.png`), fullPage: true });
              }
              assert.deepEqual(await ids(), expected, "folder sessions keep the server's order");
              const filter = view.locator(".sm-filter");
              await filter.fill("order");
              await filter.press("Enter");
              assert.deepEqual(await ids(), expected, "filtering keeps the order");
              await filter.fill("");
              await filter.press("Enter");
              assert.deepEqual(await ids(), expected, "clearing the filter keeps the order");
              await folders.first().locator(":scope > .row.sm-folder .fold").click();
              assert.deepEqual(await ids(), [], "folder closes");
              await folders.first().locator(":scope > .row.sm-folder .fold").click();
              assert.deepEqual(await ids(), expected, "opening the folder keeps the order");
              assert.deepEqual(errors, []);
            } finally {
              await context.close();
            }
          });
        }
      });
    }
  }
}
