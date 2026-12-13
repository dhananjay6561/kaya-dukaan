// End-to-end checks for the dashboard under strain: many tabs, a flaky network, rapid clicks,
// hidden controls, other languages and narrow phones.
// Run against a live app:  KD_URL=http://localhost:3000 npm test
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";

const BASE = process.env.KD_URL || "http://localhost:3000";

// numberShops is /api/auth/shops for a faked sign-in: the number is in the one shop, with role.
const numberShops = (id, role) => ({ shops: [{ id, name: "Demo", is_demo: true, role, whatsapp_active: false, billing: { status: "trial" } }], owned: role === "owner" ? 1 : 0, max_owned: 5 });
const CHROME = process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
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

async function ready(page, timeout = WAIT) {
  await page.waitForFunction(() => !document.body.classList.contains("booting") && document.querySelector("#shopName").textContent.length > 0, { timeout, polling: 100 });
  await page.waitForFunction(() => typeof opened !== "undefined" && opened > 0, { timeout, polling: 100 });
}

// Each page gets its own browser context unless one is passed, so tabs share nothing by accident.
async function openPage({ ctx, init, lang, routes, width = 1440, height = 900, wait = true } = {}) {
  ctx = ctx || (await browser.createBrowserContext());
  const page = await ctx.newPage();
  await page.setViewport({ width, height });
  page.on("pageerror", (e) => errors.push(e.message));
  for (const f of [].concat(init || [])) await page.evaluateOnNewDocument(f);
  if (lang) await page.evaluateOnNewDocument((l) => localStorage.setItem("kd.lang", l), lang);
  if (routes) {
    await page.setRequestInterception(true);
    page.on("request", async (r) => {
      if (r.isInterceptResolutionHandled()) return;
      if (await routes(r, new URL(r.url()))) return;
      r.continue();
    });
  }
  await page.goto(BASE + "/app", { waitUntil: "domcontentloaded" });
  if (wait) await ready(page);
  return page;
}

const close = (page) => page.browserContext().close();

// Polled, not per animation frame: a hidden tab draws no frames.
const chatHas = (page, text, timeout = WAIT) =>
  page.waitForFunction((t) => [...document.querySelectorAll("#chat .bubble")].some((b) => b.textContent.includes(t)), { timeout, polling: 100 }, text);

const json = (r, body, status = 200) => r.respond({ status, contentType: "application/json", body: JSON.stringify(body) });

/* ---------- many tabs ---------- */

test("eight tabs in one browser all load and all show a change made in one of them", async () => {
  await freshDemo();
  const ctx = await browser.createBrowserContext();
  const pages = [];
  for (let i = 0; i < 8; i++) pages.push(await openPage({ ctx, width: 1024, height: 768, wait: false }));
  const loaded = await Promise.all(pages.map((p) => ready(p, 15000).then(() => true, () => false)));
  let shown = [];
  if (loaded[7]) {
    await pages[7].evaluate(() => sendText("Sharma ji ne 500 de diye", "tap"));
    shown = await Promise.all(pages.map((p) => chatHas(p, "Sharma ji के ₹500 जमा कर लिए", 15000).then(() => true, () => false)));
  }
  await ctx.close();
  assert.deepEqual(loaded, Array(8).fill(true), "tabs that finished loading");
  assert.deepEqual(shown, Array(8).fill(true), "tabs that showed the change");
});

test("closing the tab that holds the live stream hands it to another tab", async () => {
  const id = await freshDemo();
  const ctx = await browser.createBrowserContext();
  const first = await openPage({ ctx });
  const second = await openPage({ ctx });
  await first.close();
  await say(id, "Pintu ne 120 udhaar liya");
  await chatHas(second, "Pintu Singh के खाते में ₹120 लिख दिए");
  await say(id, "Meena aunty ne 200 diye");
  await chatHas(second, "Meena aunty के ₹200 जमा कर लिए");
  await ctx.close();
});

test("without a shared stream, a hidden tab lets go of its stream and catches up when shown", async () => {
  const id = await freshDemo();
  const ctx = await browser.createBrowserContext();
  const noLocks = () => Object.defineProperty(Navigator.prototype, "locks", { get: () => undefined });
  const pages = [];
  for (let i = 0; i < 8; i++) pages.push(await openPage({ ctx, init: noLocks, width: 1024, height: 768 }));
  assert.deepEqual(await Promise.all(pages.slice(0, 7).map((p) => p.evaluate(() => es))), Array(7).fill(null), "a hidden tab still holds a stream");
  await pages[7].evaluate(() => sendText("Sharma ji ne 500 de diye", "tap"));
  await chatHas(pages[7], "Sharma ji के ₹500 जमा कर लिए");
  await say(id, "Pintu ne 120 udhaar liya");
  await pages[0].bringToFront();
  await chatHas(pages[0], "Pintu Singh के खाते में ₹120 लिख दिए");
  await pages[0].waitForFunction(() => es && es.readyState === EventSource.OPEN, { timeout: WAIT });
  await ctx.close();
});

// Answers the holder's live stream with a 502 while refuse() is on, as a proxy does during a deploy.
function refusingStream() {
  let on = false;
  const routes = (r, url) => {
    if (!on || url.pathname !== "/api/events") return false;
    r.respond({ status: 502, contentType: "text/plain", body: "deploying" });
    return true;
  };
  return { routes, refuse: (v) => (on = v) };
}

test("a tab opened while the shared stream is down catches up once it is back", async () => {
  const id = await freshDemo();
  const ctx = await browser.createBrowserContext();
  const stream = refusingStream();
  const holder = await openPage({ ctx, routes: stream.routes });
  stream.refuse(true);
  await holder.evaluate(() => listen());
  await holder.waitForFunction(() => es.readyState === EventSource.CLOSED, { timeout: WAIT, polling: 100 });
  const late = await openPage({ ctx, wait: false });
  await late.waitForFunction(() => !document.body.classList.contains("booting") && S.data, { timeout: WAIT, polling: 100 });
  await say(id, "Pintu ne 120 udhaar liya");
  await sleep(300);
  stream.refuse(false);
  await chatHas(late, "Pintu Singh के खाते में ₹120 लिख दिए", 20000);
  await ctx.close();
});

test("a broken shared stream is tried again at once when another tab joins", async () => {
  const id = await freshDemo();
  const ctx = await browser.createBrowserContext();
  const stream = refusingStream();
  const holder = await openPage({ ctx, routes: stream.routes });
  stream.refuse(true);
  await holder.evaluate(() => listen());
  await sleep(7500);
  stream.refuse(false);
  const late = await openPage({ ctx, wait: false });
  const live = await late.waitForFunction(() => typeof opened !== "undefined" && opened > 0, { timeout: 4000, polling: 100 }).then(() => true, () => false);
  assert.ok(live, "the new tab waited for the holder's next scheduled retry");
  await say(id, "Meena aunty ne 200 diye");
  await chatHas(late, "Meena aunty के ₹200 जमा कर लिए");
  await ctx.close();
});

/* ---------- a flaky network ---------- */

test("a khata load that fails while the live stream stays up is tried again", async () => {
  const id = await freshDemo();
  let failed = 0;
  let armed = false;
  const page = await openPage({
    routes: (r, url) => {
      if (!armed || !url.pathname.endsWith("/state") || failed > 0) return false;
      failed++;
      r.respond({ status: 502, contentType: "text/html", body: "Bad Gateway" });
      return true;
    },
  });
  armed = true;
  await say(id, "Pintu ne 120 udhaar liya");
  const shown = await chatHas(page, "Pintu Singh के खाते में ₹120 लिख दिए").then(() => true, () => false);
  await close(page);
  assert.ok(failed === 1 && shown, `one load failed (${failed}); the page still shows the old khata`);
});

test("going offline for a few seconds while the stream stays open catches up once back", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await page.setOfflineMode(true);
  await sleep(1000);
  await say(id, "Pintu ne 120 udhaar liya");
  await sleep(3000);
  await page.setOfflineMode(false);
  await chatHas(page, "Pintu Singh के खाते में ₹120 लिख दिए");
  await say(id, "Meena aunty ne 200 diye");
  await chatHas(page, "Meena aunty के ₹200 जमा कर लिए");
  await close(page);
});

/* ---------- the hidden WhatsApp tab with WEB_LOGIN=required ---------- */

// Plays WEB_LOGIN=required against an open app: the page is told login is required and who is signed in.
async function signedInPage(whatsapp) {
  const id = await demoId();
  return openPage({
    routes: async (r, url) => {
      if (url.pathname === "/api/config") {
        const cfg = await api("/api/config");
        cfg.login = "required";
        if (whatsapp) cfg.whatsapp = whatsapp;
        json(r, cfg);
        return true;
      }
      if (url.pathname === "/api/me") {
        json(r, { shop_id: id, member_id: 1, role: "owner", session_id: 1, shop_name: "Demo", lang: "hi", onboarded: true });
        return true;
      }
      if (url.pathname === "/api/auth/shops") {
        json(r, numberShops(id, "owner"));
        return true;
      }
      return false;
    },
  });
}

for (const key of ["End", "ArrowUp", "ArrowLeft"]) {
  test(`the hidden WhatsApp tab can't be opened from the keyboard (${key})`, async () => {
    const page = await signedInPage();
    await page.focus('#tabs [data-tab="khata"]');
    await page.keyboard.press(key);
    const r = await page.evaluate(() => ({ tab: S.tab, panel: !document.querySelector("#panel-whatsapp").hidden, focus: document.activeElement.dataset.tab }));
    await close(page);
    assert.notEqual(r.tab, "whatsapp", JSON.stringify(r));
    assert.equal(r.panel, false, JSON.stringify(r));
    assert.notEqual(r.focus, "whatsapp", JSON.stringify(r));
  });
}

test("a signed-in shop never gets the WhatsApp linking controls, even while Kaya waits to link", async () => {
  const page = await signedInPage({ enabled: true, wanted: true, status: { state: "qr" } });
  const r = await page.evaluate(() => {
    showTab("whatsapp");
    renderWhatsApp();
    return {
      tab: S.tab,
      panel: !document.querySelector("#panel-whatsapp").hidden,
      controls: [...document.querySelectorAll("#waCard form, #waCard img, #waCard button, #waCard input")].map((e) => e.id || e.tagName),
    };
  });
  await close(page);
  assert.deepEqual(r, { tab: "khata", panel: false, controls: [] });
});

/* ---------- rapid clicks ---------- */

function linkingRoutes(state, handle) {
  return async (r, url) => {
    if (url.pathname === "/api/config") {
      const cfg = await api("/api/config");
      cfg.whatsapp = { enabled: true, wanted: true, status: state };
      json(r, cfg);
      return true;
    }
    if (url.pathname === "/api/whatsapp/qr.png") {
      r.respond({ status: 200, contentType: "image/png", body: "" });
      return true;
    }
    return handle(r, url);
  };
}

test("clicking Get code five times quickly asks WhatsApp for one code and shows it", async () => {
  let asked = 0;
  const page = await openPage({
    routes: linkingRoutes({ state: "qr", qr: "2@abc" }, async (r, url) => {
      if (url.pathname !== "/api/whatsapp/pair-code") return false;
      const n = ++asked;
      await sleep(n === 1 ? 900 : 100);
      json(r, { code: "CODE-" + n });
      return true;
    }),
  });
  await page.evaluate(() => showTab("whatsapp"));
  await page.type("#pairPhone", "919800000001");
  await page.click("#pairForm button", { count: 5 });
  await sleep(2000);
  const shown = await page.evaluate(() => document.querySelector("#waCard .code")?.textContent);
  await close(page);
  assert.equal(asked, 1, `${asked} pair-code requests`);
  assert.equal(shown, "CODE-1");
});

test("a phone code that arrives after its QR session ended is not shown", async () => {
  let release;
  const page = await openPage({
    routes: linkingRoutes({ state: "qr", qr: "2@abc" }, async (r, url) => {
      if (url.pathname !== "/api/whatsapp/pair-code") return false;
      await new Promise((ok) => (release = ok));
      json(r, { code: "STALE-1" });
      return true;
    }),
  });
  await page.evaluate(() => showTab("whatsapp"));
  await page.type("#pairPhone", "919800000001");
  await page.click("#pairForm button");
  while (!release) await sleep(50);
  await page.evaluate(() => onWhatsApp({ state: "timeout" }));
  release();
  await sleep(800);
  const r = await page.evaluate(() => ({ code: S.pairCode, card: document.querySelector("#waCard").textContent.includes("STALE-1") }));
  await close(page);
  assert.deepEqual(r, { code: null, card: false });
});

test("clicking 'Show a new QR code' five times quickly asks once", async () => {
  let asked = 0;
  const page = await openPage({
    routes: linkingRoutes({ state: "timeout" }, async (r, url) => {
      if (url.pathname !== "/api/whatsapp/repair") return false;
      asked++;
      await sleep(500);
      json(r, {});
      return true;
    }),
  });
  await page.evaluate(() => showTab("whatsapp"));
  await page.click("#waRepair", { count: 5 });
  await sleep(1500);
  await page.click("#waRepair");
  await sleep(800);
  await close(page);
  assert.equal(asked, 2, `${asked} repair requests for five quick clicks and one later click`);
});

test("clicking three languages quickly leaves the screen and the saved language the same", async () => {
  const id = await freshDemo();
  let n = 0;
  const page = await openPage({
    routes: async (r, url) => {
      if (!url.pathname.endsWith("/lang")) return false;
      const k = ++n;
      await sleep(k === 2 ? 1200 : 50);
      r.continue();
      return true;
    },
  });
  await page.click('#langs [data-lang="en-IN"]');
  await page.click('#langs [data-lang="kn-IN"]');
  await page.click('#langs [data-lang="ta-IN"]');
  await sleep(3000);
  const ui = await page.evaluate(() => S.lang);
  const saved = (await api("/api/shops")).find((s) => s.id === id).lang;
  await close(page);
  await api(`/api/shops/${id}/lang`, { lang: "hi-IN" });
  assert.equal(ui, "ta-IN");
  assert.equal(saved, "ta", `the screen is in ${ui} but the shop saved ${saved}`);
});

/* ---------- server values in chat cards ---------- */

test("number and kind fields in a chat card are shown as text", async () => {
  const page = await openPage();
  const P = `<img src=x onerror="window.__xss=(window.__xss||0)+1"><svg onload="window.__xss=(window.__xss||0)+1"></svg>`;
  const per = await page.evaluate((p) => {
    const cards = {
      "entry.kind": { type: "entry", data: { kind: p, customer: "A", amount: 5, balance: 5 } },
      "balance.entries[].kind": { type: "balance", data: { customer: "A", balance: 5, entries: [{ kind: p, amount: 5, created_at: new Date().toISOString() }] } },
      "order_confirm[].qty": { type: "order_confirm", data: [{ qty: p, unit: "kg", product: "A", distributor: "B" }] },
      "order_placed[].qty": { type: "order_placed", data: [{ qty: p, unit: "kg", product: "A", distributor: "B" }] },
      "stock.delta": { type: "stock", data: { product: "A", unit: "kg", delta: p, stock: 1, reorder_level: 2 } },
      "stock.stock": { type: "stock", data: { product: "A", unit: "kg", delta: 1, stock: p, reorder_level: 2 } },
    };
    const out = {};
    for (const [k, c] of Object.entries(cards)) {
      const d = document.createElement("div");
      d.innerHTML = cardHTML(c);
      document.body.append(d);
      out[k] = d.querySelectorAll("img, svg, [onerror], [onload]").length;
    }
    return out;
  }, P);
  const ledger = await page.evaluate((p) => {
    renderLedger([{ id: 1, kind: p, amount: 5, customer_name: "A", created_at: new Date().toISOString() }]);
    return document.querySelectorAll("#ledger img, #ledger svg, #ledger [onerror], #ledger [onload]").length;
  }, P);
  await sleep(300);
  const ran = await page.evaluate(() => window.__xss || 0);
  await close(page);
  assert.deepEqual(per, { "entry.kind": 0, "balance.entries[].kind": 0, "order_confirm[].qty": 0, "order_placed[].qty": 0, "stock.delta": 0, "stock.stock": 0 });
  assert.equal(ledger, 0, "a ledger row's kind is put in as HTML");
  assert.equal(ran, 0);
});

/* ---------- the mic in other languages ---------- */

const script = { "hi-IN": /[ऀ-ॿ]/, "kn-IN": /[ಀ-೿]/, "ta-IN": /[஀-௿]/ };
for (const lang of Object.keys(script)) {
  test(`a refused microphone is explained in the page's language (${lang})`, async () => {
    const ctx = await browser.createBrowserContext();
    await ctx.overridePermissions(BASE, []);
    const page = await openPage({ ctx, lang, width: 1024, height: 768 });
    const box = await (await page.$("#micBtn")).boundingBox();
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.down();
    await sleep(600);
    await page.mouse.up();
    await page.waitForFunction(() => !document.querySelector("#toast").hidden, { timeout: WAIT });
    const r = await page.evaluate(() => ({ toast: document.querySelector("#toast").textContent, phase: R.phase, rec: document.querySelector("#micBtn").classList.contains("rec") }));
    await ctx.close();
    assert.match(r.toast, script[lang], `"${r.toast}" is not in ${lang}`);
    assert.deepEqual({ phase: r.phase, rec: r.rec }, { phase: "idle", rec: false });
  });
}

/* ---------- narrow phones ---------- */

for (const lang of ["hi-IN", "en-IN", "kn-IN", "ta-IN"]) {
  test(`the status popover stays on screen on narrow phones (${lang})`, async () => {
    const page = await openPage({ lang, width: 360, height: 780 });
    const bad = [];
    for (const w of [320, 360, 375, 414]) {
      await page.setViewport({ width: w, height: 780 });
      await sleep(100);
      const r = await page.evaluate(() => {
        closePops();
        togglePop("#statusPop", "#statusBtn");
        const vw = document.documentElement.clientWidth;
        const b = document.querySelector("#statusPop").getBoundingClientRect();
        const out = [...document.querySelectorAll("#statusPop *")].filter((el) => {
          const e = el.getBoundingClientRect();
          return e.width && (e.left < 0 || e.right > vw);
        }).length;
        return { left: Math.round(b.left), right: Math.round(b.right), vw, out };
      });
      if (r.left < 0 || r.right > r.vw || r.out) bad.push(`${w}px: ${JSON.stringify(r)}`);
    }
    await close(page);
    assert.deepEqual(bad, []);
  });
}

test("reset demo shop asks in Kaya's own popup, never the browser's; Cancel keeps the khata", async () => {
  await freshDemo();
  const resets = [];
  const page = await openPage({
    lang: "en-IN",
    routes: (r, url) => {
      if (url.pathname.endsWith("/reset")) resets.push(r.method());
      return false;
    },
  });
  const native = [];
  page.on("dialog", (d) => (native.push(d.message()), d.dismiss()));
  const askReset = async () => {
    await page.click("#menuBtn");
    await page.$eval("#resetItem", (b) => b.click());
    await page.waitForSelector("#askBack:not([hidden])", { timeout: WAIT });
  };
  await askReset();
  assert.equal(await page.$eval("#askTitle", (e) => e.textContent), "Reset the demo shop?");
  assert.equal(await page.$eval("#askYes", (e) => e.textContent), "Reset");
  await page.click("#askNo");
  await page.waitForFunction(() => document.querySelector("#askBack").hidden, { timeout: WAIT });
  await askReset();
  await page.keyboard.press("Escape");
  await page.waitForFunction(() => document.querySelector("#askBack").hidden, { timeout: WAIT });
  assert.deepEqual(resets, [], "reset without a yes");
  await askReset();
  // Wait for the reset to finish, so the next test finds the new demo shop.
  const done = page.waitForResponse((r) => r.url().endsWith("/reset"), { timeout: WAIT });
  await page.click("#askYes");
  assert.equal((await done).status(), 200);
  assert.deepEqual(resets, ["POST"]);
  assert.deepEqual(native, [], "the browser's own dialog showed");
  await close(page);
});

test("the stock tab adds awaited goods once and stops waiting for goods not coming", async () => {
  const id = await freshDemo();
  for (const text of ["aata ka order bhej do", "haan, bhej do", "pending rakho", "cheeni ka order bhej do", "haan, bhej do"]) await say(id, text);
  const stockOf = async (name) => (await api(`/api/shops/${id}/state`)).products.find((p) => p.name === name).stock;
  const aata = await stockOf("Aata");
  const cheeni = await stockOf("Cheeni");
  const page = await openPage();
  await page.click("#tab-stock");
  await page.waitForFunction(() => document.querySelectorAll("#awaited [data-goods]").length === 4, { timeout: WAIT, polling: 100 });
  const first = await page.$eval("#awaited li", (li) => li.textContent);
  assert.ok(first.includes("Aata") && first.includes("Gupta Traders"), first);
  assert.deepEqual(await page.$$eval("#awaited li:first-child button", (bs) => bs.map((b) => b.textContent)), ["आ गया", "हटाओ"]);
  await page.evaluate(() => {
    const b = document.querySelector('#awaited li:first-child [data-goods="came"]');
    b.click();
    b.click();
  });
  await page.waitForFunction(() => document.querySelectorAll("#awaited li").length === 1, { timeout: WAIT, polling: 100 });
  assert.equal(await stockOf("Aata"), aata + 500);
  await page.click('#awaited [data-goods="drop"]');
  await page.waitForFunction(() => document.querySelector("#awaitedWrap").hidden, { timeout: WAIT, polling: 100 });
  assert.equal(await stockOf("Cheeni"), cheeni);
  assert.equal(await stockOf("Aata"), aata + 500);
  await close(page);
});

test("an order's status in the stock tab reads as text, not as a button", async () => {
  const id = await freshDemo();
  for (const text of ["aata ka order bhej do", "haan, bhej do"]) await say(id, text);
  const page = await openPage();
  await page.click("#tab-stock");
  await page.waitForFunction(() => document.querySelectorAll("#orders li .status").length > 0, { timeout: WAIT, polling: 100 });
  const looks = await page.$$eval("#orders li .status", (ss) =>
    ss.map((s) => {
      const st = getComputedStyle(s);
      return {
        text: s.textContent.trim(),
        button: !!s.closest("button, a, [role=button]") || s.querySelector("button, a, [role=button]") !== null,
        boxed: st.backgroundColor !== "rgba(0, 0, 0, 0)" || st.borderStyle !== "none" && parseFloat(st.borderWidth) > 0,
        pointer: st.cursor === "pointer",
      };
    })
  );
  for (const l of looks) {
    assert.ok(/^[✓✕•] /.test(l.text), l.text);
    assert.equal(l.button, false, l.text);
    assert.equal(l.boxed, false, l.text);
    assert.equal(l.pointer, false, l.text);
  }
  assert.equal(await page.$$eval("#orders button, #orders [role=button]", (bs) => bs.length), 0);
  await close(page);
});

test("nothing errored in any page", () => {
  assert.deepEqual(errors, []);
});
