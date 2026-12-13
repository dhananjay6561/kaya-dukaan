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
  for (const f of [].concat(init || [])) await page.evaluateOnNewDocument(f);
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
  assert.equal(await page.$eval("#shopName", (e) => e.textContent), "नई दुकान");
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
    routes: async (r, url) => {
      if (url.pathname !== "/api/events" || refused > 0) return false;
      refused++;
      await say(id, "Meena aunty ne 200 diye");
      r.respond({ status: 503, contentType: "text/plain", body: "deploying" });
      return true;
    },
  });
  assert.equal(refused, 1);
  await chatHas(page, "Meena aunty के ₹200 जमा कर लिए");
  await say(id, "Pintu ne 120 udhaar liya");
  await chatHas(page, "Pintu Singh के खाते में ₹120 लिख दिए");
  await page.close();
});

test("a reply made while the first live connection could not reach the server shows once it is back", async () => {
  const id = await freshDemo();
  let refused = 0;
  const page = await openPage({
    routes: async (r, url) => {
      if (url.pathname !== "/api/events" || refused > 0) return false;
      refused++;
      await say(id, "Meena aunty ne 200 diye");
      r.abort("connectionrefused");
      return true;
    },
  });
  assert.equal(refused, 1);
  await chatHas(page, "Meena aunty के ₹200 जमा कर लिए");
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

test("a pairing number typed into the whatsapp tab stays after switching the language", async () => {
  const page = await openPage();
  const kept = await page.evaluate(() => {
    S.cfg.whatsapp = { enabled: true, status: { state: "qr_expired" } };
    renderWhatsApp();
    document.querySelector("#pairPhone").value = "919000000001";
    document.querySelector("#pairPhone").blur();
    setLang("en-IN");
    const after = document.querySelector("#pairPhone").value;
    const redrawn = document.querySelector("#waRepair").textContent === "Show a new QR code";
    setLang("hi-IN");
    return { after, redrawn };
  });
  assert.deepEqual(kept, { after: "919000000001", redrawn: true });
  await page.close();
});

test("a page that cannot link kaya's whatsapp says who can, with no qr code or code form", async () => {
  const page = await openPage();
  const card = await page.evaluate(() => {
    S.cfg.whatsapp = { enabled: true, can_link: false, status: { state: "qr", qr: "0123456789abcdef" } };
    renderWhatsApp();
    const c = document.querySelector("#waCard");
    const shut = { told: c.textContent.includes(t("waAdminOnlyText")), img: !!c.querySelector("img"), form: !!c.querySelector("#pairForm, #waRepair") };
    S.cfg.whatsapp.can_link = true;
    renderWhatsApp();
    return { shut, open: { img: !!c.querySelector("img"), form: !!c.querySelector("#pairForm") } };
  });
  assert.deepEqual(card.shut, { told: true, img: false, form: false });
  assert.deepEqual(card.open, { img: true, form: true });
  await page.close();
});

test("switching the language while kaya is writing keeps the mic saying so", async () => {
  const id = await freshDemo();
  const hold = holdOnce((r, url) => url.pathname === `/api/shops/${id}/say`, 3000);
  const page = await openPage({ routes: hold });
  hold.arm();
  await page.evaluate(() => { sendText("Sharma ji ka kitna baaki hai?", "tap"); });
  await page.waitForFunction(() => S.busy, { timeout: WAIT });
  await page.click('#langs [data-lang="en-IN"]');
  assert.equal(await page.$eval("#micLabel", (e) => e.textContent), "Kaya is writing…");
  assert.equal(await page.$eval("#micHint", (e) => e.textContent), "one moment");
  await page.waitForFunction(() => !S.busy && document.querySelector("#micLabel").textContent === "Hold to speak", { timeout: WAIT });
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
  await page.close();
});

test("text typed while kaya is still writing stays in the box", async () => {
  const id = await freshDemo();
  const hold = holdOnce((r, url) => url.pathname === `/api/shops/${id}/say`, 3000);
  const page = await openPage({ routes: hold });
  hold.arm();
  await page.evaluate(() => { sendText("Sharma ji ka kitna baaki hai?", "tap"); });
  await page.waitForFunction(() => S.busy, { timeout: WAIT });
  await page.click("#typeBtn");
  await page.type("#typeInput", "Pintu ne 120 udhaar liya");
  await page.keyboard.press("Enter");
  assert.equal(await page.$eval("#typeInput", (e) => e.value), "Pintu ne 120 udhaar liya");
  await page.waitForFunction(() => !S.busy, { timeout: WAIT });
  await page.focus("#typeInput");
  await page.keyboard.press("Enter");
  await chatHas(page, "Pintu Singh के खाते में ₹120 लिख दिए");
  assert.equal(await page.$eval("#typeInput", (e) => e.value), "");
  await page.close();
});

test("a reply that lands after switching shops stays with its own shop", async () => {
  const demo = await freshDemo();
  const other = (await api("/api/shops", {})).id;
  await say(other, "namaste");
  const hold = holdOnce((r, url) => url.pathname === `/api/shops/${demo}/say`, 3000);
  const page = await openPage({ routes: hold });
  hold.arm();
  await page.evaluate(() => { sendText("Helper add karo", "typed"); });
  await page.waitForFunction(() => S.busy, { timeout: WAIT });
  await page.evaluate((id) => switchShop(id), other);
  await page.waitForFunction(() => !S.busy, { timeout: WAIT });
  await sleep(300);
  const seen = await page.evaluate(() => ({
    shop: S.data.shop.id,
    code: [...document.querySelectorAll("#chat .bubble")].some((b) => /\d{6}/.test(b.textContent)),
  }));
  assert.deepEqual(seen, { shop: other, code: false });
  await page.close();
});

test("switching shops while a reply's khata is still loading keeps the reply out of the new shop", async () => {
  const demo = await freshDemo();
  const other = (await api("/api/shops", {})).id;
  await say(other, "namaste");
  let holding = false;
  const page = await openPage({
    routes: async (r, url) => {
      if (!holding || url.pathname !== `/api/shops/${demo}/state`) return false;
      await sleep(1500);
      r.continue();
      return true;
    },
  });
  holding = true;
  const answered = page.waitForResponse((r) => new URL(r.url()).pathname === `/api/shops/${demo}/say`, { timeout: WAIT });
  await page.evaluate(() => { sendText("Helper add karo", "typed"); });
  await answered;
  await page.evaluate((id) => switchShop(id), other);
  await page.waitForFunction(() => !S.busy, { timeout: WAIT });
  holding = false;
  const seen = await page.evaluate(() => ({
    shop: S.data.shop.id,
    code: [...document.querySelectorAll("#chat .bubble")].some((b) => /\d{6}/.test(b.textContent)),
  }));
  assert.deepEqual(seen, { shop: other, code: false });
  await page.close();
});

test("on a slow network a reply still flashes its row and the helper code lands on the reply", async () => {
  const id = await freshDemo();
  const page = await openPage({
    routes: async (r, url) => {
      if (url.pathname !== `/api/shops/${id}/state`) return false;
      await sleep(300);
      r.continue();
      return true;
    },
  });
  await page.evaluate(() => {
    new MutationObserver(() => { if (document.querySelector(".cust.flash")) window.flashed = true; }).observe(document.querySelector("#customers"), { childList: true, subtree: true });
  });
  await page.evaluate(() => sendText("Ramesh bhaiya ne 260 udhaar liya", "tap"));
  assert.equal(await page.evaluate(() => window.flashed), true, "the changed customer never flashed");
  await page.evaluate(() => sendText("Helper add karo", "typed"));
  const last = await page.evaluate(() => {
    const kaya = [...document.querySelectorAll("#chat .msg.kaya:not(.contact) .bubble")];
    return kaya.map((b) => /\d{6}/.test(b.textContent)).join(",");
  });
  assert.equal(last, "false,true");
  await page.close();
});

// A stand-in microphone and speech recogniser: each press "hears" the next line, and the
// recogniser takes a second to finish after it is stopped, like Chrome's does.
function fakeMic() {
  const lines = ["Sharma ji ka kitna baaki hai?", "Pintu ne 120 udhaar liya"];
  let n = 0;
  class FakeSR {
    start() {
      const text = lines[n++ % lines.length];
      setTimeout(() => this.onresult?.({ results: [Object.assign([{ transcript: text, confidence: 0.9 }], { isFinal: true })] }), 50);
    }
    stop() {
      setTimeout(() => this.onend?.(), 1000);
    }
  }
  window.SpeechRecognition = FakeSR;
  window.webkitSpeechRecognition = FakeSR;
  navigator.mediaDevices.getUserMedia = async () => new AudioContext().createMediaStreamDestination().stream;
}

async function micCentre(page) {
  const b = await (await page.$("#micBtn")).boundingBox();
  return [b.x + b.width / 2, b.y + b.height / 2];
}

const ownerLines = async (id) => (await api(`/api/shops/${id}/state`)).messages.filter((m) => m.role === "owner").map((m) => m.text);

test("pressing the mic again while a note is still being sent cannot change or repeat it", async () => {
  const id = await freshDemo();
  const page = await openPage({ init: fakeMic });
  const [x, y] = await micCentre(page);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await sleep(700);
  await page.mouse.up();
  await sleep(150);
  await page.mouse.down();
  await sleep(700);
  await page.mouse.up();
  await chatHas(page, "Sharma ji का ₹1,750 बाकी है");
  await sleep(2500);
  assert.deepEqual(await ownerLines(id), ["Sharma ji ka kitna baaki hai?"]);
  assert.equal(await page.evaluate(() => R.phase), "idle");
  await page.close();
});

test("letting go of the mic outside the button still sends the note", async () => {
  await freshDemo();
  const page = await openPage({ init: fakeMic });
  const [x, y] = await micCentre(page);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await sleep(700);
  await page.mouse.move(5, 5);
  await page.mouse.up();
  await chatHas(page, "Sharma ji का ₹1,750 बाकी है");
  assert.equal(await page.$eval("#micBtn", (b) => b.classList.contains("rec")), false);
  await page.close();
});

test("a quick tap the microphone refused does not leave the next press waiting for a second tap", async () => {
  await freshDemo();
  const refuseOnce = () => {
    const allow = navigator.mediaDevices.getUserMedia;
    let refused = false;
    navigator.mediaDevices.getUserMedia = (c) => (refused ? allow(c) : ((refused = true), new Promise((_, no) => setTimeout(() => no(new Error("denied")), 300))));
  };
  const page = await openPage({ init: [fakeMic, refuseOnce] });
  const [x, y] = await micCentre(page);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await sleep(50);
  await page.mouse.up();
  await sleep(600);
  await page.mouse.down();
  await sleep(700);
  await page.mouse.up();
  await chatHas(page, "Sharma ji का ₹1,750 बाकी है");
  await page.close();
});

test("only the newest reply is spoken, and its audio is freed when the next sound plays", async () => {
  const cfg = await api("/api/config");
  const page = await openPage({
    init: () => {
      const sizes = new Map();
      window.played = [];
      window.revoked = [];
      const create = URL.createObjectURL;
      URL.createObjectURL = (b) => {
        const u = create(b);
        sizes.set(u, b.size);
        return u;
      };
      const revoke = URL.revokeObjectURL;
      URL.revokeObjectURL = (u) => {
        window.revoked.push(sizes.get(u));
        revoke(u);
      };
      HTMLMediaElement.prototype.play = function () {
        window.played.push(sizes.get(this.src) ?? this.src);
        return Promise.resolve();
      };
    },
    routes: async (r, url) => {
      if (url.pathname === "/api/config") {
        r.respond({ status: 200, contentType: "application/json", body: JSON.stringify({ ...cfg, tts: "elevenlabs" }) });
        return true;
      }
      if (url.pathname !== "/api/tts") return false;
      const { text } = JSON.parse(r.postData());
      if (text === "first") await sleep(1500);
      r.respond({ status: 200, contentType: "audio/wav", body: silentWav(text === "first" ? 100 : 200) });
      return true;
    },
  });
  await page.evaluate(() => { speak("first", "hi"); speak("second", "hi"); });
  await sleep(2000);
  assert.deepEqual(await page.evaluate(() => window.played), [444]);
  await page.evaluate(() => playURL("data:audio/wav;base64,"));
  assert.deepEqual(await page.evaluate(() => window.revoked), [444]);
  await page.close();
});

async function openAdmin() {
  const context = await browser.createBrowserContext();
  const page = await context.newPage();
  await page.setViewport({ width: 1440, height: 900 });
  page.on("pageerror", (e) => errors.push(e.message));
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

test("a shop that appears while the admin list reloads stays on the list", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  const cookie = (await page.cookies()).map((c) => `${c.name}=${c.value}`).join("; ");
  const stale = await (await fetch(BASE + "/api/admin/shops", { headers: { cookie } })).text();
  let hold = false;
  await route(page, async (r, url) => {
    if (!hold || url.pathname !== "/api/admin/shops" || r.method() !== "GET") return false;
    hold = false;
    await sleep(1500);
    r.respond({ status: 200, contentType: "application/json", body: stale });
    return true;
  });
  hold = true;
  await page.evaluate(() => { load(); });
  const shop = await api("/api/shops", {});
  await rowFor(page, shop.id);
  await sleep(2000);
  assert.ok(await page.$(`#rows tr[data-id="${shop.id}"]`), "the late list dropped the new shop");
  await page.browserContext().close();
});

test("an older admin list that answers after a newer one is dropped", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  const cookie = (await page.cookies()).map((c) => `${c.name}=${c.value}`).join("; ");
  const stale = await (await fetch(BASE + "/api/admin/shops", { headers: { cookie } })).text();
  let hold = false;
  await route(page, async (r, url) => {
    if (!hold || url.pathname !== "/api/admin/shops" || r.method() !== "GET") return false;
    hold = false;
    await sleep(2000);
    r.respond({ status: 200, contentType: "application/json", body: stale });
    return true;
  });
  hold = true;
  await page.evaluate(() => { load(); });
  const shop = await api("/api/shops", {});
  await rowFor(page, shop.id);
  await page.evaluate(() => load());
  await sleep(2500);
  assert.equal(await page.evaluate((id) => shops.has(id), shop.id), true, "the older list replaced the newer one");
  await page.browserContext().close();
});

test("logging out hides every phone number that was shown", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  await page.evaluate(() => { for (const id of shops.keys()) revealed.add(id); });
  await page.click("#logout");
  await page.waitForSelector("#login:not([hidden])", { timeout: WAIT });
  assert.equal(await page.evaluate(() => revealed.size), 0);
  await page.browserContext().close();
});

test("an action cut short by a lost session leaves no 'saving' line after logging in again", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  const shop = await api("/api/shops", {});
  await rowFor(page, shop.id);
  await route(page, (r, url) => {
    if (url.pathname !== `/api/admin/shops/${shop.id}/paid`) return false;
    r.respond({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthorized", message: "log in again" }) });
    return true;
  });
  await page.click(`#rows tr[data-id="${shop.id}"] [data-action="paid"]`);
  await page.click(`#rows tr[data-id="${shop.id}"] [data-confirm]`);
  await page.waitForFunction((id) => document.querySelector(`#rows tr[data-id="${id}"] .result`)?.textContent === "Saving…", { timeout: WAIT }, shop.id);
  await logIn(page);
  await page.waitForFunction((id) => {
    const row = document.querySelector(`#rows tr[data-id="${id}"]`);
    return row && !row.querySelector(".result, .confirm");
  }, { timeout: WAIT }, shop.id);
  await page.browserContext().close();
});

test("an answer that arrives after logging out neither shows in nor ends the next session", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  const cookie = (await page.cookies()).map((c) => `${c.name}=${c.value}`).join("; ");
  const done = (await api("/api/shops", {})).id;
  const refused = (await api("/api/shops", {})).id;
  await rowFor(page, done);
  await rowFor(page, refused);
  await sleep(500);
  await route(page, async (r, url) => {
    if (url.pathname === `/api/admin/shops/${done}/paid`) {
      const res = await fetch(BASE + url.pathname, { method: "POST", headers: { cookie, origin: BASE } });
      const body = await res.text();
      await sleep(1500);
      r.respond({ status: res.status, contentType: "application/json", body });
      return true;
    }
    if (url.pathname === `/api/admin/shops/${refused}/paid`) {
      await sleep(1500);
      r.respond({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthorized", message: "log in again" }) });
      return true;
    }
    return false;
  });
  for (const id of [done, refused]) {
    await page.evaluate((id) => document.querySelector(`#rows tr[data-id="${id}"] [data-action="paid"]`).click(), id);
    await page.evaluate((id) => document.querySelector(`#rows tr[data-id="${id}"] [data-confirm]`).click(), id);
  }
  await page.click("#logout");
  await logIn(page);
  await sleep(2500);
  const seen = await page.evaluate((ids) => ({
    app: !document.querySelector("#app").hidden,
    results: ids.map((id) => document.querySelector(`#rows tr[data-id="${id}"] .result`)?.textContent || ""),
  }), [done, refused]);
  assert.deepEqual(seen, { app: true, results: ["", ""] });
  await page.browserContext().close();
});

test("a session check that answers after logging in again does not end the new session", { skip: !PASSWORD && "set KD_ADMIN_PASSWORD" }, async () => {
  const page = await openAdmin();
  await logIn(page);
  let refuseStream = false;
  let holdCheck = false;
  await route(page, async (r, url) => {
    if (refuseStream && url.pathname === "/api/admin/events") {
      refuseStream = false;
      r.respond({ status: 503, contentType: "text/plain", body: "deploying" });
      return true;
    }
    if (holdCheck && url.pathname === "/api/admin/session") {
      holdCheck = false;
      await sleep(1500);
      r.respond({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthorized", message: "log in again" }) });
      return true;
    }
    return false;
  });
  refuseStream = holdCheck = true;
  await page.evaluate(() => listen());
  await sleep(300);
  await page.click("#logout");
  await logIn(page);
  await sleep(2000);
  assert.equal(await page.evaluate(() => !document.querySelector("#app").hidden), true, "a late session check ended the new session");
  await page.browserContext().close();
});

test("nothing errored in any page", () => {
  assert.deepEqual(errors, []);
});
