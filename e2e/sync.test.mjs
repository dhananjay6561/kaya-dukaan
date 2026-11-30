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
  await chatHas(page, "Ramesh bhaiya के खाते में ₹260 लिख दिए");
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
  await chatHas(b, "Sharma ji के ₹500 जमा कर लिए");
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
  await chatHas(page, "Sharma ji का ₹1,750 बाकी है");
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
  await chatHas(page, "Pintu Singh के खाते में ₹120 लिख दिए");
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
  await chatHas(page, "Lakshmi akka के ₹100 जमा कर लिए");
  await page.close();
});

test("coming back to the tab resyncs even if no event arrived", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await page.evaluate(() => es.close());
  await say(id, "Meena aunty ne 200 diye");
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await chatHas(page, "Meena aunty के ₹200 जमा कर लिए");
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
  await chatHas(page, "Raju Naik के खाते में ₹50 लिख दिए");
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

test("the language buttons change the interface and save the shop's language", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await page.click('#langs [data-lang="en-IN"]');
  await page.waitForFunction(() => document.querySelector("#micLabel").textContent === "Hold to speak", { timeout: WAIT });
  await page.waitForFunction(() => document.querySelector(".empty .big")?.textContent === "Hold the mic and speak.", { timeout: WAIT });
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.querySelector("#micLabel").textContent.includes("दबाए"), { timeout: WAIT });
  await page.waitForFunction(() => document.querySelector(".empty .big")?.textContent === "माइक दबाइए और बोलिए।", { timeout: WAIT });
  assert.equal(await page.$eval('[data-tab="khata"] [data-t]', (e) => e.textContent), "खाता");
  await page.click('#langs [data-lang="kn-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "kn" && /[\u0C80-\u0CFF]/.test(document.querySelector("#micLabel").textContent), { timeout: WAIT });
  const shops = await api("/api/shops");
  assert.equal(shops.find((s) => s.id === id).lang, "kn");
  const cfg = await api("/api/config");
  const note = await page.$eval(".lang-note", (n) => (n.hidden ? "" : n.textContent)).catch(() => "");
  if (!cfg.keys.groq) assert.match(note, /GROQ_API_KEY/);
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
  await page.close();
});

for (const [w, h] of [[360, 740], [390, 844], [430, 932], [768, 1024], [1024, 768], [1440, 900], [1920, 1080]]) {
  test(`layout fits a ${w}x${h} screen`, async () => {
    await freshDemo();
    const page = await browser.newPage();
    await page.setViewport({ width: w, height: h });
    page.on("pageerror", (e) => errors.push(e.message));
    await page.goto(BASE, { waitUntil: "domcontentloaded" });
    await ready(page);
    await page.waitForFunction(() => getComputedStyle(document.querySelector(".layout")).opacity === "1", { timeout: WAIT });
    const r = await page.evaluate(() => {
      const vw = document.documentElement.clientWidth;
      const label = document.querySelector("#micLabel");
      const lines = Math.round(label.getBoundingClientRect().height / parseFloat(getComputedStyle(label).lineHeight));
      const over = [...document.querySelectorAll("body *")]
        .filter((el) => {
          const b = el.getBoundingClientRect();
          if (!b.width || getComputedStyle(el).position === "fixed") return false;
          let p = el.parentElement;
          while (p) {
            const ov = getComputedStyle(p).overflowX;
            if (ov === "auto" || ov === "scroll" || ov === "hidden") return false;
            p = p.parentElement;
          }
          return b.right > vw + 1 || b.left < -1;
        })
        .map((el) => el.id || el.className || el.tagName)
        .slice(0, 5);
      const mic = document.querySelector("#micBtn").getBoundingClientRect();
      const boxes = ["#shopSelect", "#statusBtn", "#menuBtn"].map((q) => document.querySelector(q).getBoundingClientRect());
      const overlap = boxes.some((a, i) => boxes.some((b, j) => i < j && a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1));
      return { scroll: document.documentElement.scrollWidth, vw, over, micW: mic.width, micInside: mic.left >= 0 && mic.right <= vw, lines, overlap };
    });
    assert.ok(r.scroll <= r.vw, `page scrolls sideways at ${w}px: ${r.scroll} > ${r.vw}`);
    assert.deepEqual(r.over, [], `elements spill past the edge at ${w}px`);
    assert.ok(r.micInside && r.micW >= 56, `mic button must be fully visible and big enough to press at ${w}px`);
    assert.ok(r.lines <= 2, `mic label wraps onto ${r.lines} lines at ${w}px`);
    assert.ok(!r.overlap, `top bar controls overlap at ${w}px`);
    await page.screenshot({ path: new URL(`../.claude/layout-${w}.png`, import.meta.url).pathname, fullPage: false });
    await page.close();
  });
}

test("hindi replies and buttons are in Devanagari, and out of stock is said plainly", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await page.evaluate(() => sendText("2 बोरी चीनी बिक गई", "tap"));
  await chatHas(page, "Cheeni का स्टॉक खत्म हो गया");
  await page.waitForFunction(() => [...document.querySelectorAll(".opt")].some((b) => b.textContent === "हाँ, भेज दो"), { timeout: WAIT });
  await page.evaluate(() => sendText("नहीं", "tap"));
  await chatHas(page, "ठीक है, कैंसल कर दिया");
  await page.evaluate(() => sendText("आटे की कितनी बोरी बची है?", "tap"));
  await chatHas(page, "Aata का स्टॉक कम है");
  await page.evaluate(() => sendText("aur cheeni?", "tap"));
  await chatHas(page, "Cheeni का स्टॉक खत्म हो गया है");
  await page.close();
});

test("nothing errored in any page", () => {
  assert.deepEqual(errors, []);
});
