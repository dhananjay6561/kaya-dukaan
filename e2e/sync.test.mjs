// End-to-end checks that the dashboard stays in sync with the server.
// Run against a live app:  KD_URL=http://localhost:3000 npm test
// Add KD_CONTAINER=<app container name> to also restart the server mid-test.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";
import { execSync } from "node:child_process";
import { mkdirSync } from "node:fs";

const BASE = process.env.KD_URL || "http://localhost:3000";
const CHROME = process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const WAIT = 12000;

let browser;
const errors = [];
let restarting = false;

before(async () => {
  mkdirSync(new URL("../.claude", import.meta.url), { recursive: true });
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
    await page.waitForFunction(() => document.querySelector("#waCard").textContent.includes("अभी WhatsApp बंद है"), { timeout: WAIT });
    assert.equal(await page.$eval("#waBanner", (b) => b.hidden), true);
  } else if (st === "connected") {
    await page.waitForFunction(() => document.querySelector("#waCard").textContent.includes("जुड़ा है: +"), { timeout: WAIT });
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

for (const lang of ["ta-IN", "kn-IN"]) {
  for (const w of [360, 390, 1081, 1280, 1359, 1360, 1440]) {
    test(`panels and totals fit in ${lang} at ${w}px`, async () => {
      const id = await freshDemo();
      await say(id, "रमेश भैया ने 13750000 उधार लिया", "typed");
      await say(id, "शर्मा जी ने 13750000 जमा किए", "typed");
      const page = await browser.newPage();
      await page.setViewport({ width: w, height: 900 });
      page.on("pageerror", (e) => errors.push(e.message));
      await page.evaluateOnNewDocument((l) => localStorage.setItem("kd.lang", l), lang);
      await page.goto(BASE, { waitUntil: "domcontentloaded" });
      await ready(page);
      try {
        for (const tab of ["khata", "ledger", "stock", "whatsapp"]) {
          await page.click(`#tabs [data-tab="${tab}"]`);
          const over = await page.$eval(`#panel-${tab}`, (p) => p.scrollWidth - p.clientWidth);
          assert.ok(over <= 0, `the ${tab} panel scrolls sideways by ${over}px`);
        }
        const spill = await page.evaluate(() =>
          [...document.querySelectorAll(".stat > *")]
            .filter((el) => {
              const cell = el.parentElement.getBoundingClientRect().right - parseFloat(getComputedStyle(el.parentElement).paddingRight);
              const r = document.createRange();
              r.selectNodeContents(el);
              return [...r.getClientRects()].some((b) => b.right > cell + 0.5);
            })
            .map((el) => el.textContent),
        );
        assert.deepEqual(spill, [], "totals spill out of their cells");
      } finally {
        await page.evaluate(() => localStorage.setItem("kd.lang", "hi-IN"));
        await page.close();
      }
    });
  }
}

test("the selected language keeps a focus ring", async () => {
  await freshDemo();
  const page = await openPage();
  await page.focus("#shopSelect");
  let ring = null;
  for (let i = 0; i < 40 && !ring; i++) {
    await page.keyboard.press("Tab");
    ring = await page.evaluate(() => {
      const el = document.activeElement;
      if (!el.matches('#langs [aria-checked="true"]')) return null;
      const s = getComputedStyle(el);
      return { visible: el.matches(":focus-visible"), style: s.outlineStyle, width: s.outlineWidth };
    });
  }
  assert.ok(ring, "the selected language button is reachable with Tab");
  assert.deepEqual(ring, { visible: true, style: "solid", width: "2px" });
  await page.close();
});

test("the ideas button is named in the chosen language", async () => {
  await freshDemo();
  const page = await openPage();
  assert.equal(await page.$eval("#ideasBtn", (b) => b.getAttribute("aria-label")), "क्या बोल सकते हैं?");
  await page.click('#langs [data-lang="en-IN"]');
  await page.waitForFunction(() => document.querySelector("#ideasBtn").getAttribute("aria-label") === "What can I say?", { timeout: WAIT });
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
  await page.close();
});

test("every interface language has the same lines as English", async () => {
  const page = await openPage();
  const missing = await page.evaluate(() => {
    const en = Object.keys(T["en-IN"]);
    const only = { langNote: ["kn-IN", "ta-IN"] };
    const out = {};
    for (const [lang, lines] of Object.entries(T)) {
      const want = en.concat(Object.keys(only).filter((k) => only[k].includes(lang)));
      const keys = Object.keys(lines);
      const gaps = want.filter((k) => !keys.includes(k)).concat(keys.filter((k) => !want.includes(k)).map((k) => "extra " + k));
      if (gaps.length) out[lang] = gaps;
    }
    return out;
  });
  assert.deepEqual(missing, {});
  await page.close();
});

test("an older devices list that answers last does not replace the newer one", async () => {
  const id = await freshDemo();
  const page = await browser.newPage();
  page.on("pageerror", (e) => errors.push(e.message));
  const list = (device) => JSON.stringify([{ id: 1, client: "app", device, role: "owner", current: true, last_seen: new Date().toISOString() }]);
  let calls = 0;
  await page.setRequestInterception(true);
  page.on("request", async (r) => {
    const path = new URL(r.url()).pathname;
    if (path === "/api/me") return r.respond({ status: 200, contentType: "application/json", body: JSON.stringify({ shop_id: id, member_id: 1, role: "owner", session_id: 1 }) });
    if (path !== "/api/auth/sessions") return r.continue();
    const n = ++calls;
    if (n === 1) await new Promise((res) => setTimeout(res, 1500));
    r.respond({ status: 200, contentType: "application/json", body: list(n === 1 ? "Old Test Phone" : "New Test Phone") });
  });
  await page.evaluateOnNewDocument(() => localStorage.setItem("kd.signedIn", "1"));
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await ready(page);
  try {
    await page.evaluate(() => { showDevices(); return showDevices(); });
    await new Promise((res) => setTimeout(res, 2000));
    const shown = await page.$eval("#devicesPop", (p) => p.textContent);
    assert.match(shown, /New Test Phone/);
    assert.doesNotMatch(shown, /Old Test Phone/);
  } finally {
    await page.evaluate(() => localStorage.removeItem("kd.signedIn"));
    await page.close();
  }
});

test("closing the devices box while its list is loading keeps it closed", async () => {
  const id = await freshDemo();
  const page = await browser.newPage();
  page.on("pageerror", (e) => errors.push(e.message));
  const list = JSON.stringify([{ id: 1, client: "app", device: "Slow Test Phone", role: "owner", current: true, last_seen: new Date().toISOString() }]);
  let calls = 0;
  await page.setRequestInterception(true);
  page.on("request", async (r) => {
    const path = new URL(r.url()).pathname;
    if (path === "/api/me") return r.respond({ status: 200, contentType: "application/json", body: JSON.stringify({ shop_id: id, member_id: 1, role: "owner", session_id: 1 }) });
    if (path !== "/api/auth/sessions") return r.continue();
    if (++calls === 2) await new Promise((res) => setTimeout(res, 1000));
    r.respond({ status: 200, contentType: "application/json", body: list });
  });
  await page.evaluateOnNewDocument(() => localStorage.setItem("kd.signedIn", "1"));
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await ready(page);
  try {
    await page.evaluate(() => showDevices());
    await page.evaluate(() => { showDevices(); document.querySelector("#devicesPop [data-close]").click(); });
    await new Promise((res) => setTimeout(res, 1500));
    assert.equal(await page.$eval("#devicesPop", (p) => p.hidden), true);
  } finally {
    await page.evaluate(() => localStorage.removeItem("kd.signedIn"));
    await page.close();
  }
});

test("a browser without relative time formatting still shows the khata", async () => {
  await freshDemo();
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 900 });
  page.on("pageerror", (e) => errors.push(e.message));
  await page.evaluateOnNewDocument(() => delete Intl.RelativeTimeFormat);
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await ready(page);
  const when = await page.$$eval(".cust .when", (els) => els.map((e) => e.textContent).filter(Boolean));
  assert.ok(when.length > 0, "no customer rows");
  for (const w of when) assert.match(w, /^(\d+ (मिनट|घंटे|दिन) पहले|कल|अभी)$/);
  await page.close();
});

test("the menu and the signed-in devices box switch to Hindi", async () => {
  const id = await freshDemo();
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 900 });
  page.on("pageerror", (e) => errors.push(e.message));
  const ago = (s) => new Date(Date.now() - s * 1000).toISOString();
  const me = { shop_id: id, member_id: 1, role: "owner", session_id: 1, shop_name: "Apna Kirana Store", lang: "hi", onboarded: true };
  const sessions = [
    { id: 1, client: "web", device: "", role: "owner", current: true, last_seen: ago(20) },
    { id: 2, client: "app", device: "Test Phone", role: "helper", current: false, last_seen: ago(3 * 3600 + 60) },
  ];
  await page.setRequestInterception(true);
  page.on("request", (r) => {
    const path = new URL(r.url()).pathname;
    const body = path === "/api/me" ? me : path === "/api/auth/sessions" ? sessions : null;
    if (body) return r.respond({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
    r.continue();
  });
  await page.evaluateOnNewDocument(() => {
    localStorage.setItem("kd.signedIn", "1");
    localStorage.setItem("kd.lang", "en-IN");
  });
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await ready(page);
  await page.waitForFunction(() => [".top-right", "#panel-khata"].every((q) => getComputedStyle(document.querySelector(q)).opacity === "1"), { timeout: WAIT });
  // With a mail server (MAIL_DEV_LOG in CI) the owner also sees "Add email".
  const emailOn = await page.evaluate(() => !!S.cfg.email);
  const english = ["Play today's summary", "New shop (try onboarding)", "Reset demo shop", "Sign in with WhatsApp", "Signed-in devices", "Add email", "Log out"];
  const menu = () => page.$$eval("#menuPop button", (bs) => bs.filter((b) => !b.hidden).map((b) => b.textContent));
  try {
    assert.deepEqual(await menu(), ["Play today's summary", "New shop (try onboarding)", "Reset demo shop", "Signed-in devices", ...(emailOn ? ["Add email"] : []), "Log out"]);
    await page.click('#langs [data-lang="hi-IN"]');
    await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
    await page.click("#menuBtn");
    const hindi = await menu();
    assert.equal(hindi.length, emailOn ? 6 : 5);
    assert.ok(hindi.includes("आज का हिसाब सुनिए") && hindi.includes("लॉगिन वाले डिवाइस"), hindi.join(" | "));
    assert.equal(hindi.includes("ईमेल जोड़ें"), emailOn, hindi.join(" | "));
    for (const label of hindi) assert.match(label, /[ऀ-ॿ]/, `"${label}" is not in Hindi`);
    assert.deepEqual(hindi.filter((l) => english.includes(l)), []);
    assert.equal(await page.$eval("#menuBtn", (b) => b.getAttribute("aria-label")), "और");

    await page.click("#devicesItem");
    await page.waitForSelector("#devicesPop:not([hidden]) .device", { timeout: WAIT });
    const box = await page.$eval("#devicesPop", (p) => ({
      title: p.querySelector("h2").textContent,
      text: p.textContent.replace(/\s+/g, " "),
      buttons: [...p.querySelectorAll("button")].map((b) => b.textContent),
      tags: [...p.querySelectorAll(".device .chip")].map((c) => c.textContent),
    }));
    assert.equal(box.title, "लॉगिन वाले डिवाइस");
    assert.match(box.text, /ब्राउज़र यही वाला/);
    assert.match(box.text, /वेबसाइट · आखिरी बार अभी/);
    assert.match(box.text, /Test Phone हेल्पर · ऐप · आखिरी बार 3 घंटे पहले/);
    assert.deepEqual(box.buttons, ["इसे लॉग आउट करें", "बंद करें"]);
    assert.deepEqual(box.tags, ["यही वाला"], "only the current device is tagged");
    assert.doesNotMatch(box.text, /Signed-in|this one|Helper|Website|last used|Sign out|Close|ago/);

    await page.click('#langs [data-lang="en-IN"]');
    await page.waitForFunction(() => document.querySelector("#devicesPop h2")?.textContent === "Signed-in devices", { timeout: WAIT });
    const en = await page.$eval("#devicesPop", (p) => p.textContent.replace(/\s+/g, " "));
    assert.match(en, /Helper · App · last used 3 hours ago/);
    assert.match(en, /Sign out this device/);
    assert.equal(await page.$eval("#logoutItem", (b) => b.textContent), "Log out");
  } finally {
    await page.click('#langs [data-lang="hi-IN"]');
    await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
    await page.evaluate(() => localStorage.removeItem("kd.signedIn"));
    await page.close();
  }
});

test("on a wide screen the menu stays in the window and the tabs are a vertical list", async () => {
  await freshDemo();
  const page = await openPage();
  await page.click("#menuBtn");
  const menu = await page.$eval("#menuPop", (m) => {
    const b = m.getBoundingClientRect();
    return { left: b.left, right: b.right, top: b.top, bottom: b.bottom, vw: innerWidth, vh: innerHeight };
  });
  assert.ok(menu.left >= 0 && menu.right <= menu.vw && menu.top >= 0 && menu.bottom <= menu.vh, `menu out of the window: ${JSON.stringify(menu)}`);
  await page.keyboard.press("Escape");
  assert.equal(await page.$eval("#tabs", (t) => t.getAttribute("aria-orientation")), "vertical");
  await page.focus('#tabs [data-tab="khata"]');
  const selected = () => page.evaluate(() => [document.querySelector('#tabs [aria-selected="true"]').dataset.tab, document.activeElement.dataset.tab]);
  await page.keyboard.press("ArrowDown");
  assert.deepEqual(await selected(), ["ledger", "ledger"]);
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowUp");
  assert.deepEqual(await selected(), ["whatsapp", "whatsapp"]);
  await page.setViewport({ width: 390, height: 844 });
  await page.waitForFunction(() => document.querySelector("#tabs").getAttribute("aria-orientation") === "horizontal", { timeout: WAIT });
  await page.close();
});

test("the kannada font loads only after kannada is picked", async () => {
  await freshDemo();
  const page = await openPage();
  const fonts = () => page.$$eval('link[rel="stylesheet"][href*="fonts.googleapis"]', (ls) => ls.map((l) => decodeURIComponent(l.href)));
  const before = await fonts();
  assert.ok(before.every((h) => !/Anek\+Kannada/.test(h) || /&text=/.test(h)), `full kannada font loaded up front: ${before}`);
  await page.click('#langs [data-lang="kn-IN"]');
  await page.waitForFunction(() => document.querySelector('link[data-font="kn-IN"]'), { timeout: WAIT });
  assert.ok((await fonts()).every((h) => !/Anek\+Tamil:wght@400;500;600/.test(h)), "tamil loaded with kannada");
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
  await page.close();
});

test("no kannada or tamil face is registered before that language is picked", async () => {
  await freshDemo();
  const page = await openPage();
  await page.evaluate(() => document.fonts.ready);
  const families = () => page.evaluate(() => [...new Set([...document.fonts].map((f) => f.family.replace(/"/g, "")))]);
  const before = await families();
  assert.ok(!before.some((f) => /^Anek (Kannada|Tamil)$/.test(f)), `registered up front: ${before}`);
  await page.click('#langs [data-lang="ta-IN"]');
  await page.waitForFunction(() => [...document.fonts].some((f) => f.family.replace(/"/g, "") === "Anek Tamil"), { timeout: WAIT });
  assert.ok(!(await families()).includes("Anek Kannada"), "kannada registered with tamil");
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
  await page.close();
});

for (const lang of ["ta-IN", "kn-IN"]) {
  for (const blocked of [false, true]) {
    test(`${lang} words use one typeface${blocked ? " even when the full font fails" : ""}`, async () => {
      await freshDemo();
      const ctx = await browser.createBrowserContext();
      const page = await ctx.newPage();
      await page.setViewport({ width: 1440, height: 900 });
      if (blocked) {
        await page.setRequestInterception(true);
        page.on("request", (r) => (/Anek\+(Tamil|Kannada):wght@400;500;600/.test(decodeURIComponent(r.url())) ? r.abort() : r.continue()));
      }
      await page.evaluateOnNewDocument((l) => localStorage.setItem("kd.lang", l), lang);
      await page.goto(BASE, { waitUntil: "load" });
      await ready(page);
      await page.evaluate(() => document.fonts.ready);
      await new Promise((r) => setTimeout(r, 500));
      const cdp = await page.createCDPSession();
      await cdp.send("DOM.enable");
      await cdp.send("CSS.enable");
      const { root } = await cdp.send("DOM.getDocument");
      const faces = async (sel) => {
        const { nodeId } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector: sel });
        const { fonts } = await cdp.send("CSS.getPlatformFontsForNode", { nodeId });
        return [...new Set(fonts.map((f) => f.familyName.replace(/ (Regular|Medium|SemiBold)$/, "")))].filter((f) => f !== "Anek Latin");
      };
      const label = await faces("#micLabel");
      assert.equal(label.length, 1, `the mic label uses ${label.length} typefaces: ${label}`);
      if (!blocked) assert.match(label[0], /^Anek (Tamil|Kannada)$/);
      for (const b of ["kn-IN", "ta-IN"]) {
        const f = await faces(`#langs [data-lang="${b}"]`);
        assert.equal(f.length, 1, `the ${b} button uses ${f.length} typefaces: ${f}`);
      }
      await ctx.close();
    });
  }
}

test("the tabs are linked to their panels and only the selected one is in the tab order", async () => {
  await freshDemo();
  const page = await openPage();
  const state = () =>
    page.evaluate(() =>
      [...document.querySelectorAll("#tabs [role=tab]")].map((t) => {
        const p = document.getElementById(t.getAttribute("aria-controls"));
        return { tab: t.dataset.tab, selected: t.getAttribute("aria-selected") === "true", tabbable: t.tabIndex === 0, linked: !!p && p.getAttribute("aria-labelledby") === t.id, focused: document.activeElement === t };
      }),
    );
  const only = (s, tab) => s.every((t) => t.linked && t.selected === (t.tab === tab) && t.tabbable === (t.tab === tab));
  assert.ok(only(await state(), "khata"), JSON.stringify(await state()));
  await page.evaluate(() => window.addEventListener("keydown", (e) => (window.lastKeyPrevented = e.defaultPrevented)));
  await page.focus('#tabs [data-tab="khata"]');
  await page.keyboard.press("End");
  assert.ok(only(await state(), "whatsapp"));
  await page.keyboard.press("Home");
  assert.ok(only(await state(), "khata"));
  await page.keyboard.press("ArrowDown");
  assert.ok(only(await state(), "ledger"));
  await page.keyboard.down("Alt");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.up("Alt");
  assert.ok(only(await state(), "ledger"), "alt+arrow changed the tab");
  assert.equal(await page.evaluate(() => window.lastKeyPrevented), false, "alt+arrow was swallowed");
  await page.close();
});

for (const [w, h] of [[390, 844], [1440, 900]]) {
  test(`the ideas sheet stays above the type box at ${w}px`, async () => {
    await freshDemo();
    const page = await openPage();
    await page.setViewport({ width: w, height: h });
    await page.click("#typeBtn");
    await page.waitForFunction(() => !document.querySelector("#typeForm").hidden, { timeout: WAIT });
    await page.click("#ideasBtn");
    await page.waitForFunction(() => !document.querySelector("#sheet").hidden, { timeout: WAIT });
    const gap = await page.evaluate(() => document.querySelector(".mic-zone").getBoundingClientRect().top - document.querySelector("#sheet").getBoundingClientRect().bottom);
    assert.ok(gap >= 0, `the ideas sheet covers the mic bar by ${-gap}px`);
    await page.close();
  });
}

test("a long shop name without spaces wraps instead of spilling", async () => {
  await freshDemo();
  const page = await openPage();
  const name = "Shreeganeshkiranaandgeneralstoresmainbazaarroadnearoldbusstand";
  try {
    for (const [w, h] of [[360, 740], [768, 1024], [1440, 900]]) {
      await page.setViewport({ width: w, height: h });
      const r = await page.evaluate((name) => {
        const h1 = document.querySelector("#shopName");
        h1.textContent = name;
        for (const who of ["owner", "kaya"]) {
          const m = document.createElement("div");
          m.className = `msg ${who} still`;
          m.innerHTML = '<div class="bubble"></div>';
          m.firstChild.textContent = name;
          document.querySelector("#chat").append(m);
        }
        const box = document.querySelector(".talk").getBoundingClientRect();
        const chat = document.querySelector("#chat").getBoundingClientRect();
        const bubbles = [...document.querySelectorAll("#chat .bubble")].filter((b) => {
          const r = b.getBoundingClientRect();
          return r.left < chat.left - 1 || r.right > chat.right + 1 || b.scrollWidth > b.clientWidth;
        }).length;
        return { right: h1.getBoundingClientRect().right, edge: box.right, over: h1.scrollWidth - h1.clientWidth, page: document.documentElement.scrollWidth - document.documentElement.clientWidth, bubbles };
      }, name);
      assert.ok(r.right <= r.edge && r.over <= 0 && r.page <= 0, `the name spills at ${w}px: ${JSON.stringify(r)}`);
      assert.equal(r.bubbles, 0, `chat bubbles spill at ${w}px`);
    }
    const customer = "Ramakrishnanvenkatasubramanianiyerkrishnamoorthyraja";
    for (const w of [360, 390, 1081]) {
      await page.setViewport({ width: w, height: 900 });
      for (const tab of ["khata", "ledger"]) {
        const r = await page.evaluate(
          (customer, tab) => {
            S.data.customers[0].name = customer;
            S.data.entries.forEach((e) => (e.customer_name = customer));
            render(false);
            showTab(tab);
            const panel = document.querySelector(`#panel-${tab}`);
            const edge = panel.getBoundingClientRect().right - parseFloat(getComputedStyle(panel).paddingRight);
            const rows = [...panel.querySelectorAll(".name, .nm, .bal, .amt")].filter((el) => el.getBoundingClientRect().right > edge + 1).length;
            return { over: panel.scrollWidth - panel.clientWidth, rows };
          },
          customer,
          tab,
        );
        assert.deepEqual(r, { over: 0, rows: 0 }, `a long customer name spills the ${tab} at ${w}px`);
      }
    }
  } finally {
    await page.close();
  }
});

test("at 1920 the totals and the WhatsApp banner line up with the khata list", async () => {
  await freshDemo();
  const page = await openPage();
  await page.setViewport({ width: 1920, height: 1080 });
  await page.evaluate(() => (document.querySelector("#waBanner").hidden = false));
  const r = await page.evaluate(() => {
    const inner = (el) => el.getBoundingClientRect().right - parseFloat(getComputedStyle(el).paddingRight);
    const stats = [...document.querySelectorAll(".stat")];
    return { list: document.querySelector("#customers").getBoundingClientRect().right, stats: inner(stats[stats.length - 1]), banner: inner(document.querySelector("#waBanner")) };
  });
  assert.ok(Math.abs(r.stats - r.list) <= 1 && Math.abs(r.banner - r.list) <= 1, JSON.stringify(r));
  await page.close();
});

test("the language button fonts swap in instead of hiding the labels", async () => {
  await freshDemo();
  const page = await openPage();
  await page.waitForFunction(() => [...document.fonts].some((f) => f.family.includes("Label")), { timeout: WAIT });
  const faces = await page.evaluate(() => [...document.fonts].filter((f) => f.family.includes("Label")).map((f) => `${f.family} ${f.weight} ${f.display}`));
  assert.ok(faces.length >= 2 && faces.every((f) => f.endsWith(" swap")), faces.join(", "));
  await page.close();
});

test("a start-up error is shown on a wide screen", async () => {
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 900 });
  await page.setRequestInterception(true);
  page.on("request", (r) =>
    new URL(r.url()).pathname === "/api/shops"
      ? r.respond({ status: 500, contentType: "application/json", body: JSON.stringify({ error: "internal", message: "database is down" }) })
      : r.continue(),
  );
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await page.waitForFunction(() => !document.querySelector("#toast").hidden, { timeout: WAIT });
  const seen = await page.evaluate(() => {
    const t = document.querySelector("#toast");
    const b = t.getBoundingClientRect();
    let op = 1;
    for (let el = t; el; el = el.parentElement) op *= Number(getComputedStyle(el).opacity);
    return { text: t.textContent, op, top: t.contains(document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2)) };
  });
  assert.match(seen.text, /database is down/);
  assert.equal(seen.op, 1, "the toast or a parent is transparent");
  assert.ok(seen.top, "something covers the toast");
  await page.close();
});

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

function silentWav(samples = 800) {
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

test("a voice note plays back from its own shop's audio route", async () => {
  const id = await freshDemo();
  const page = await openPage();
  const form = new FormData();
  form.append("text", "Sharma ji ka kitna baaki hai?");
  form.append("audio", new Blob([silentWav()], { type: "audio/wav" }), "note.wav");
  await fetch(`${BASE}/api/shops/${id}/say`, { method: "POST", body: form });
  const { messages } = await api(`/api/shops/${id}/state`);
  const audio = messages.findLast((m) => m.audio_id).audio_id;
  const play = `#chat [data-audio="${audio}"]`;
  await page.waitForSelector(play, { timeout: WAIT });
  const [res] = await Promise.all([
    page.waitForResponse((r) => r.url() === `${BASE}/api/shops/${id}/audio/${audio}`, { timeout: WAIT }),
    page.click(play),
  ]);
  assert.equal(res.status(), 200);
  assert.equal(res.headers()["content-type"], "audio/wav");
  await page.close();
});

test("the owner sees the helper code on the dashboard, and the saved chat never keeps it", async () => {
  const id = await freshDemo();
  const page = await openPage();
  await page.evaluate(() => sendText("Helper add karo", "typed"));
  const codeShown = () =>
    page.waitForFunction(() => {
      const bubbles = [...document.querySelectorAll("#chat .msg.kaya .bubble")];
      const m = bubbles.length && bubbles[bubbles.length - 1].textContent.match(/कोड भेजिए: (\d{6})/);
      return m && m[1];
    }, { timeout: WAIT });
  const code = await (await codeShown()).jsonValue();
  assert.match(code, /^\d{6}$/);
  await page.evaluate(() => loadState(false));
  assert.equal(await (await codeShown()).jsonValue(), code);
  const state = await api(`/api/shops/${id}/state`);
  assert.ok(!state.messages.some((m) => (m.text + m.speak + JSON.stringify(m.meta)).includes(code)), "the code was saved in the chat");
  assert.ok(state.messages.some((m) => m.text.includes("••••••")));
  await page.close();
});

for (const [w, h] of [[390, 844], [1440, 900]]) {
  test(`a customer's reply shows in the chat as theirs at ${w}px`, { skip: !process.env.KD_DB_EXEC && "set KD_DB_EXEC" }, async () => {
    await freshDemo();
    const text = "Bhaiya kal shaam tak de dunga, abhi bahar hoon aur paise ghar par rakhe hain";
    execSync(process.env.KD_DB_EXEC, {
      input: `INSERT INTO messages (shop_id, role, text, source, meta)
              SELECT id, 'contact', '${text}', 'whatsapp', '{"contact": {"kind": "customer", "id": 1, "name": "Ramesh Yadav"}}' FROM shops WHERE is_demo;`,
      stdio: ["pipe", "ignore", "inherit"],
    });
    const page = await openPage();
    await page.setViewport({ width: w, height: h });
    await chatHas(page, text);
    const seen = await page.evaluate(() => {
      const msg = document.querySelector("#chat .msg.contact");
      const bubble = msg.querySelector(".bubble");
      const chat = document.querySelector("#chat").getBoundingClientRect();
      const b = bubble.getBoundingClientRect();
      const style = getComputedStyle(bubble);
      const token = (name) => {
        const probe = document.createElement("div");
        probe.style.color = `var(${name})`;
        document.body.append(probe);
        const c = getComputedStyle(probe).color;
        probe.remove();
        return c;
      };
      const kaya = document.querySelector("#chat .msg.kaya:not(.contact) .bubble");
      return {
        left: b.left - chat.left,
        right: chat.right - b.right,
        inside: b.left >= chat.left && b.right <= chat.right,
        pageWidth: document.documentElement.scrollWidth,
        background: style.backgroundColor,
        border: style.borderTopStyle,
        borderColor: style.borderTopColor,
        color: style.color,
        surface: token("--surface"),
        control: token("--control"),
        ink: token("--ink-2"),
        kayaBackground: kaya && getComputedStyle(kaya).backgroundColor,
        meta: msg.querySelector(".meta").textContent,
        speak: msg.querySelectorAll("[data-speak]").length,
      };
    });
    assert.ok(seen.inside && seen.pageWidth <= w, `the contact's bubble spills: ${JSON.stringify(seen)}`);
    assert.ok(seen.left < seen.right, `the contact's bubble should sit on the left, not the owner's side: ${JSON.stringify(seen)}`);
    assert.equal(seen.background, seen.surface);
    assert.equal(seen.border, "dashed");
    assert.equal(seen.borderColor, seen.control);
    assert.equal(seen.color, seen.ink);
    assert.notEqual(seen.background, seen.kayaBackground, "the contact's bubble looks like Kaya's");
    assert.match(seen.meta, /Ramesh Yadav \(ग्राहक\)/);
    assert.equal(seen.speak, 0, "a contact's message has no 'hear it again' button");
    await page.close();
  });
}

test("nothing errored in any page", () => {
  assert.deepEqual(errors, []);
});
