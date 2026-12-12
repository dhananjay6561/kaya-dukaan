// End-to-end checks for the super admin page. Needs the app started with ADMIN_PASSWORD.
// Run against a live app:  KD_URL=http://localhost:3000 KD_ADMIN_PASSWORD=... npm test
// Add KD_DB_EXEC=<a psql command that reads SQL on stdin> to also seed a shop name with markup.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";
import { execSync } from "node:child_process";

const BASE = process.env.KD_URL || "http://localhost:3000";
const CHROME = process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const PASSWORD = process.env.KD_ADMIN_PASSWORD || "";
const DB_EXEC = process.env.KD_DB_EXEC || "";
const WAIT = 12000;

let browser;
const errors = [];

before(async () => {
  browser = await puppeteer.launch({ executablePath: CHROME, headless: "new" });
});
after(async () => {
  await browser?.close();
});

async function openAdmin(width = 1440) {
  const context = await browser.createBrowserContext();
  const page = await context.newPage();
  await page.setViewport({ width, height: 900 });
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => {
    if (m.type() !== "error" || /favicon|fonts\.g|status of 401/.test(m.text())) return;
    errors.push(m.text());
  });
  await page.goto(BASE + "/admin", { waitUntil: "domcontentloaded" });
  await page.waitForFunction(() => !document.body.classList.contains("booting"), { timeout: WAIT });
  return page;
}

async function logIn(page) {
  await page.waitForSelector("#login:not([hidden])", { timeout: WAIT });
  await page.type("#password", PASSWORD);
  await page.click("#loginForm button");
  await page.waitForSelector("#rows tr", { timeout: WAIT });
  await page.waitForFunction(() => document.querySelector("#live").classList.contains("on"), { timeout: WAIT });
}

const rowFor = (page, id) => page.waitForSelector(`#rows tr[data-id="${id}"]`, { timeout: WAIT });

test("the admin page needs the password", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await page.waitForSelector("#login:not([hidden])", { timeout: WAIT });
  await page.type("#password", "not the password");
  await page.click("#loginForm button");
  await page.waitForFunction(() => document.querySelector("#loginError").textContent.toLowerCase().includes("wrong password"), { timeout: WAIT });
  assert.equal(await page.$("#app:not([hidden])"), null);
  const res = await fetch(BASE + "/api/admin/shops");
  assert.equal(res.status, 401);
  await page.browserContext().close();
});

test("a new shop shows up live, and marking it paid is confirmed, shown and audited", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  const shop = await (await fetch(BASE + "/api/shops", { method: "POST" })).json();
  await rowFor(page, shop.id);
  for (const text of ["namaste", "Verma Stores"]) {
    await fetch(`${BASE}/api/shops/${shop.id}/say`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ text, source: "whatsapp" }),
    });
  }
  await page.waitForFunction((id) => document.querySelector(`#rows tr[data-id="${id}"] .shop-name`).textContent === "Verma Stores", { timeout: WAIT }, shop.id);

  await page.click(`#rows tr[data-id="${shop.id}"] [data-action="paid"]`);
  await page.waitForSelector(`#rows tr[data-id="${shop.id}"] .confirm`, { timeout: WAIT });
  await page.click(`#rows tr[data-id="${shop.id}"] [data-confirm]`);
  await page.waitForSelector(`#rows tr[data-id="${shop.id}"] .result.ok`, { timeout: WAIT });
  const status = await page.$eval(`#rows tr[data-id="${shop.id}"] .billing .tag`, (e) => e.textContent);
  assert.equal(status, "active");
  await page.waitForFunction(() => document.querySelector("#audit li")?.textContent.includes("Marked paid"), { timeout: WAIT });
  assert.match(await page.$eval("#audit li", (e) => e.textContent), /Verma Stores/);

  await page.click(`#rows tr[data-id="${shop.id}"] [data-action="suspend"]`);
  await page.click(`#rows tr[data-id="${shop.id}"] [data-confirm]`);
  await page.waitForFunction((id) => document.querySelector(`#rows tr[data-id="${id}"] .billing .tag`).textContent === "suspended", { timeout: WAIT }, shop.id);

  const demoButtons = await page.$$eval("#rows tr", (rows) => {
    const demo = rows.find((r) => r.querySelector(".tag")?.textContent === "demo");
    return [...demo.querySelectorAll("[data-action]")].map((b) => b.disabled);
  });
  assert.ok(demoButtons.length > 0 && demoButtons.every(Boolean), "the demo shop's actions are disabled");

  await page.click("#logout");
  await page.waitForSelector("#login:not([hidden])", { timeout: WAIT });
  await page.browserContext().close();
  assert.deepEqual(errors, []);
});

test("the admin page fits a 360px phone", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin(360);
  await logIn(page);
  const width = await page.evaluate(() => document.documentElement.scrollWidth);
  assert.ok(width <= 360, `page is ${width}px wide`);
  await page.browserContext().close();
  assert.deepEqual(errors, []);
});

test("a long shop name without spaces stays inside a 360px phone", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const shop = await (await fetch(BASE + "/api/shops", { method: "POST" })).json();
  for (const text of ["namaste", "Shreeganeshkiranaandgeneralstoresmainbazaarroadnearoldbusstand"]) {
    await fetch(`${BASE}/api/shops/${shop.id}/say`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ text, source: "whatsapp" }),
    });
  }
  const page = await openAdmin(360);
  await logIn(page);
  await page.waitForFunction((id) => document.querySelector(`#rows tr[data-id="${id}"] .shop-name`)?.textContent.length >= 40, { timeout: WAIT }, shop.id);
  const r = await page.evaluate((id) => {
    const name = document.querySelector(`#rows tr[data-id="${id}"] .shop-name`);
    return { page: document.documentElement.scrollWidth, right: name.getBoundingClientRect().right, over: name.scrollWidth - name.clientWidth };
  }, shop.id);
  assert.ok(r.page <= 360 && r.right <= 360 && r.over <= 0, `the long name spills: ${JSON.stringify(r)}`);
  await page.click(`#rows tr[data-id="${shop.id}"] [data-action="paid"]`);
  await page.click(`#rows tr[data-id="${shop.id}"] [data-confirm]`);
  await page.waitForFunction(() => document.querySelector("#audit li .shop")?.textContent.length >= 40, { timeout: WAIT });
  const audit = await page.evaluate(() => {
    const s = document.querySelector("#audit li .shop");
    return { page: document.documentElement.scrollWidth, over: s.scrollWidth - s.clientWidth };
  });
  assert.ok(audit.page <= 360 && audit.over <= 0, `the long name spills the audit list: ${JSON.stringify(audit)}`);
  await page.browserContext().close();
  assert.deepEqual(errors, []);
});

test("a shop name with markup is shown as text", { skip: (!PASSWORD || !DB_EXEC) && "set KD_ADMIN_PASSWORD and KD_DB_EXEC" }, async (t) => {
  const name = `<img src=x onerror="window.__xss=1">Markup Kirana`;
  const owner = `<b onmouseover="window.__xss=2">Bold</b> ji`;
  const q = (v) => "'" + v.replaceAll("'", "''") + "'";
  const sql = (input) => execSync(DB_EXEC, { input, stdio: ["pipe", "ignore", "inherit"] });
  sql(`INSERT INTO shops (name, owner_name, phone, onboarded) VALUES (${q(name)}, ${q(owner)}, '919800000999', TRUE)
       ON CONFLICT (phone) DO UPDATE SET name = EXCLUDED.name, owner_name = EXCLUDED.owner_name;`);
  t.after(() => sql(`DELETE FROM shops WHERE phone = '919800000999';`));
  const page = await openAdmin();
  await logIn(page);
  const row = await page.waitForFunction((n) => [...document.querySelectorAll("#rows tr")].find((r) => r.querySelector(".shop-name")?.textContent === n), { timeout: WAIT }, name);
  const seen = await row.evaluate((r) => ({
    owner: r.querySelector(".owner").textContent,
    elements: r.querySelectorAll(".name-cell img, .name-cell b, .name-cell [onerror], .name-cell [onmouseover]").length,
  }));
  assert.equal(seen.owner, owner);
  assert.equal(seen.elements, 0);
  await page.hover(".name-cell");
  assert.equal(await page.evaluate(() => window.__xss), undefined);
  await page.browserContext().close();
  assert.deepEqual(errors, []);
});
