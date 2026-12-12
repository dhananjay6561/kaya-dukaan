// End-to-end checks for the page state in the browser: requests that answer out of order, the
// live stream after an error, the mic, playback and the admin page's session.
// Run against a live app:  KD_URL=http://localhost:3000 KD_ADMIN_PASSWORD=... npm test
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";

const BASE = process.env.KD_URL || "http://localhost:3000";
const CHROME = process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const PASSWORD = process.env.KD_ADMIN_PASSWORD || "";
const WAIT = 12000;

let browser;
const errors = [];
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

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

const say = (shopId, text) => api(`/api/shops/${shopId}/say`, { text, source: "whatsapp" });

async function route(page, handle) {
  await page.setRequestInterception(true);
  page.on("request", async (r) => {
    if (r.isInterceptResolutionHandled()) return;
    if (await handle(r, new URL(r.url()))) return;
    r.continue();
  });
}

async function openPage({ init, routes } = {}) {
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 900 });
  page.on("pageerror", (e) => errors.push(e.message));
  await page.evaluateOnNewDocument(() => localStorage.removeItem("kd.shop"));
  if (init) await page.evaluateOnNewDocument(init);
  if (routes) await route(page, routes);
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await page.waitForFunction(() => !document.body.classList.contains("booting") && document.querySelector("#shopName").textContent.length > 0, { timeout: WAIT });
  await page.waitForFunction(() => typeof opened !== "undefined" && opened > 0, { timeout: WAIT });
  return page;
}

const chatHas = (page, text) =>
  page.waitForFunction((t) => [...document.querySelectorAll("#chat .bubble")].some((b) => b.textContent.includes(t)), { timeout: WAIT }, text);

const holdOnce = (match, ms) => {
  let armed = false;
  const handle = async (r, url) => {
    if (!armed || !match(r, url)) return false;
    armed = false;
    await sleep(ms);
    r.continue();
    return true;
  };
  handle.arm = () => (armed = true);
  return handle;
};

function silentWav(samples) {
  const b = Buffer.alloc(44 + samples * 2);
  b.write("RIFF", 0);
  b.writeUInt32LE(36 + samples * 2, 4);
  b.write("WAVEfmt ", 8);
  b.writeUInt32LE(16, 16);
  b.writeUInt16LE(1, 20);
  b.writeUInt16LE(1, 22);
  b.writeUInt32LE(8000, 24);
  b.writeUInt32LE(16000, 28);
  b.writeUInt16LE(2, 32);
  b.writeUInt16LE(16, 34);
  b.write("data", 36);
  b.writeUInt32LE(samples * 2, 40);
  return b;
}

test("an older khata load that answers last never replaces the shop on screen", async () => {
  const demo = await freshDemo();
  const other = (await api("/api/shops", {})).id;
  const stale = JSON.stringify(await api(`/api/shops/${demo}/state`));
  let hold = false;
  const page = await openPage({
    routes: async (r, url) => {
      if (!hold || url.pathname !== `/api/shops/${demo}/state`) return false;
      hold = false;
      await sleep(1500);
      r.respond({ status: 200, contentType: "application/json", body: stale });
      return true;
    },
  });
  hold = true;
  await page.evaluate(() => { loadState(false); });
  await page.evaluate((id) => switchShop(id), other);
  await sleep(2000);
  assert.equal(await page.evaluate(() => S.data.shop.id), other);
  assert.equal(await page.$eval("#shopName", (e) => e.textContent), "New shop");
  await page.close();
});

test("a failed catch-up does not stop the next one", async () => {
  const id = await freshDemo();
  let gone = false;
  let failShops = 0;
  let shopLists = 0;
  const page = await openPage({
    routes: (r, url) => {
      if (!gone) return false;
      if (url.pathname === `/api/shops/${id}/state`) {
        r.respond({ status: 404, contentType: "application/json", body: JSON.stringify({ error: "not_found", message: "no such shop" }) });
        return true;
      }
      if (url.pathname === "/api/shops" && r.method() === "GET") {
        shopLists++;
        if (failShops-- > 0) {
          r.respond({ status: 500, contentType: "application/json", body: JSON.stringify({ error: "internal", message: "database is down" }) });
          return true;
        }
      }
      return false;
    },
  });
  gone = true;
  failShops = 1;
  const load = () => page.evaluate(() => loadState(false).then(() => "ok", (e) => "threw: " + e.message));
  assert.equal(await load(), "ok");
  const lists = shopLists;
  assert.equal(await load(), "ok");
  assert.ok(shopLists > lists, "the second missing shop did not catch up");
  gone = false;
  await page.close();
});

test("the live stream comes back after the server answers it with an error", async () => {
  const id = await freshDemo();
  let refused = 0;
  const page = await openPage({
    routes: (r, url) => {
      if (url.pathname !== "/api/events" || refused > 0) return false;
      refused++;
      r.respond({ status: 503, contentType: "text/plain", body: "deploying" });
      return true;
    },
  });
  assert.equal(refused, 1);
  await say(id, "Pintu ne 120 udhaar liya");
  await chatHas(page, "Pintu Singh के खाते में ₹120 लिख दिए");
  await page.close();
});

test("the phone link code goes away when its QR session ends", async () => {
  const page = await openPage();
  const seen = await page.evaluate(() => {
    const shown = () => document.querySelector("#waCard").textContent.includes("KDTEST12");
    S.cfg.whatsapp = { enabled: true, status: { state: "qr_expired" } };
    onWhatsApp({ state: "connecting" });
    onWhatsApp({ state: "qr", qr: "" });
    S.pairCode = "KDTEST12";
    renderWhatsApp();
    const fresh = shown();
    onWhatsApp({ state: "qr", qr: "" });
    const rotated = shown();
    onWhatsApp({ state: "qr_expired" });
    return { fresh, rotated, expired: shown() };
  });
  assert.deepEqual(seen, { fresh: true, rotated: true, expired: false });
  await page.close();
});

test("nothing errored in any page", () => {
  assert.deepEqual(errors, []);
});
