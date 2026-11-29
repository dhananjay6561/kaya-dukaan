// End-to-end checks that the dashboard stays in sync with the server.
// Run against a live app:  KD_URL=http://localhost:3000 npm test
// Add KD_CONTAINER=<app container name> to also restart the server mid-test.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";
import { execSync } from "node:child_process";

const BASE = process.env.KD_URL || "http://localhost:3000";
const CHROME = process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const WAIT = 12000;

let browser;
const errors = [];
let restarting = false;

before(async () => {
  browser = await puppeteer.launch({ executablePath: CHROME, headless: "new" });
});
after(async () => {
  await browser?.close();
});

async function api(path, body) {
  const res = await fetch(BASE + path, body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const text = await res.text();
  return text ? JSON.parse(text) : null;
}

async function demoId() {
  return (await api("/api/shops")).find((s) => s.is_demo).id;
}

async function freshDemo() {
  await api(`/api/shops/${await demoId()}/reset`, {});
  return demoId();
}

async function say(shopId, text, source = "whatsapp") {
  return api(`/api/shops/${shopId}/say`, { text, source });
}

async function openPage() {
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 900 });
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => {
    if (m.type() !== "error" || /favicon|fonts\.g/.test(m.text())) return;
    if (restarting && /ERR_INCOMPLETE_CHUNKED_ENCODING|ERR_CONNECTION_REFUSED|ERR_EMPTY_RESPONSE|ERR_CONNECTION_RESET/.test(m.text())) return;
    errors.push(m.text());
  });
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await ready(page);
  return page;
}

async function ready(page) {
  await page.waitForFunction(() => !document.body.classList.contains("booting") && document.querySelector("#shopName").textContent.length > 0, { timeout: WAIT });
  await page.waitForFunction(() => typeof opened !== "undefined" && opened > 0, { timeout: WAIT });
}

const chatHas = (page, text) =>
  page.waitForFunction((t) => [...document.querySelectorAll("#chat .bubble")].some((b) => b.textContent.includes(t)), { timeout: WAIT }, text);

const balanceOf = (page, name) =>
  page.evaluate((n) => {
    const row = [...document.querySelectorAll(".cust")].find((b) => b.querySelector(".name")?.textContent === n);
    return row ? row.querySelector(".bal").textContent : null;
  }, name);

test("a message from another source shows up live, without a reload", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await say(id, "Ramesh bhaiya ne 260 udhaar liya");
  await chatHas(page, "Ramesh bhaiya ke khaate mein ₹260 likh diya");
  await page.waitForFunction(() => {
    const row = [...document.querySelectorAll(".cust")].find((b) => b.querySelector(".name")?.textContent === "Ramesh Yadav");
    return row && row.querySelector(".bal").textContent === "₹1,140";
  }, { timeout: WAIT });
  await page.close();
});

test("two open tabs stay in step", async () => {
  const id = await freshDemo();
  const a = await openPage();
  const b = await openPage();
  await a.evaluate(() => sendText("Sharma ji ne 500 de diye", "tap"));
  await chatHas(b, "Sharma ji ke ₹500 jama kar liye");
  assert.equal(await balanceOf(b, "Suresh Sharma"), "₹1,250");
  await a.close();
  await b.close();
});

test("a refresh keeps the chosen shop, language and the full chat", async () => {
  const id = await freshDemo();
  await say(id, "Sharma ji ka kitna baaki hai?");
  const page = await openPage();
  await page.click('#langs [data-lang="en-IN"]');
  await page.reload({ waitUntil: "domcontentloaded" });
  await ready(page);
  assert.equal(await page.$eval('#langs [aria-checked="true"]', (b) => b.dataset.lang), "en-IN");
  assert.equal(await page.$eval("#shopSelect", (s) => Number(s.value)), id);
  await chatHas(page, "Sharma ji ka ₹1,750 baaki hai");
  await page.click('#langs [data-lang="hi-IN"]');
  await page.close();
});

test("after the live connection drops, the page catches up on what it missed", async () => {
  const id = await freshDemo();
  const page = await openPage();
  const before = await page.evaluate(() => opened);
  await page.evaluate(() => es.close());
  await say(id, "Pintu ne 120 udhaar liya");
  await page.evaluate(() => listen());
  await page.waitForFunction((n) => opened > n, { timeout: WAIT }, before);
  await chatHas(page, "Pintu Singh ke khaate mein ₹120 likh diya");
  await page.close();
});

test("when the server restarts, the page reconnects on its own and keeps syncing", { skip: !process.env.KD_CONTAINER && "set KD_CONTAINER to the app container name" }, async () => {
  const id = await freshDemo();
  const page = await openPage();
  const before = await page.evaluate(() => opened);
  restarting = true;
  execSync(`docker restart ${process.env.KD_CONTAINER}`, { stdio: "ignore" });
  await page.waitForFunction((n) => opened > n, { timeout: 30000 }, before);
  restarting = false;
  await say(id, "Lakshmi akka ne 100 diye");
  await chatHas(page, "Lakshmi akka ke ₹100 jama kar liye");
  await page.close();
});

test("coming back to the tab resyncs even if no event arrived", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await page.evaluate(() => es.close());
  await say(id, "Meena aunty ne 200 diye");
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await chatHas(page, "Meena aunty ke ₹200 jama kar liye");
  await page.close();
});

test("a reset in another tab moves this tab to the new demo shop", async () => {
  await freshDemo();
  const page = await openPage();
  const oldId = await page.$eval("#shopSelect", (s) => Number(s.value));
  const newId = await freshDemo();
  assert.notEqual(newId, oldId);
  await page.waitForFunction((n) => Number(document.querySelector("#shopSelect").value) === n && S.data && S.data.shop.id === n, { timeout: WAIT }, newId);
  await say(newId, "Raju ne 50 udhaar liya");
  await chatHas(page, "Raju Naik ke khaate mein ₹50 likh diya");
  await page.close();
});

test("a stale shop remembered from an old visit falls back to the demo shop", async () => {
  const id = await freshDemo();
  const page = await browser.newPage();
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await page.evaluate(() => localStorage.setItem("kd.shop", "999999"));
  await page.reload({ waitUntil: "domcontentloaded" });
  await ready(page);
  assert.equal(await page.$eval("#shopSelect", (s) => Number(s.value)), id);
  await page.close();
});

test("the WhatsApp tab matches the server's link status", async () => {
  const cfg = await api("/api/config");
  const page = await openPage();
  await page.click('[data-tab="whatsapp"]');
  const st = cfg.whatsapp.status?.state;
  if (!cfg.whatsapp.enabled) {
    await page.waitForFunction(() => document.querySelector("#waCard").textContent.includes("WhatsApp is off"), { timeout: WAIT });
    assert.equal(await page.$eval("#waBanner", (b) => b.hidden), true);
  } else if (st === "connected") {
    await page.waitForFunction(() => document.querySelector("#waCard").textContent.includes("Linked to"), { timeout: WAIT });
    assert.equal(await page.$eval("#waBanner", (b) => b.hidden), true);
  } else {
    await page.waitForFunction(() => document.querySelector("#waCard img[alt*='QR'], #waRepair"), { timeout: WAIT });
    assert.equal(await page.$eval("#waBanner", (b) => b.hidden), false);
  }
  await page.close();
});

test("nothing errored in any page", () => {
  assert.deepEqual(errors, []);
});
