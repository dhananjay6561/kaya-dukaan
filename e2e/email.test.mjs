// End-to-end checks for email sign-in. Needs the app started with MAIL_DEV_LOG=true (or a real
// SMTP_HOST) and KD_DB_EXEC, a psql command that reads SQL on stdin: the code is only in the email,
// so the test swaps its hash for one of a code it knows.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import puppeteer from "puppeteer-core";
import { execSync } from "node:child_process";

const BASE = process.env.KD_URL || "http://localhost:3000";
const CHROME = process.env.CHROME_PATH || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const DB_EXEC = process.env.KD_DB_EXEC || "";
const WAIT = 12000;
const CODE = "135790";

const cfg = await fetch(BASE + "/api/config").then((r) => r.json()).catch(() => ({}));
const skip = (!cfg.email && "start the app with MAIL_DEV_LOG=true") || (!DB_EXEC && "set KD_DB_EXEC");

let browser;
before(async () => {
  if (!skip) browser = await puppeteer.launch({ executablePath: CHROME, headless: "new" });
});
after(async () => {
  await browser?.close();
});

function knownCode(email) {
  const sql = `UPDATE email_codes SET code_hash = encode(sha256(convert_to('kaya-email-code:' || email || ':${CODE}', 'UTF8')), 'hex') WHERE email = '${email}';`;
  execSync(DB_EXEC, { input: sql, stdio: ["pipe", "ignore", "inherit"] });
}

async function signInPage(width) {
  const context = await browser.createBrowserContext();
  const page = await context.newPage();
  await page.setViewport({ width, height: 860 });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.evaluateOnNewDocument(() => {
    localStorage.setItem("kd.signinLang", "en");
    if (!localStorage.getItem("kd.lang")) localStorage.setItem("kd.lang", "en-IN");
  });
  await page.goto(BASE + "/login.html", { waitUntil: "networkidle0" });
  return { page, errors };
}

// The sign-in page has no "booting" class, so wait for the dashboard itself, faded in, before using it.
const dashboardReady = () => location.pathname === "/" && !!document.querySelector("#menuBtn") && !document.body.classList.contains("booting")
  && getComputedStyle(document.querySelector(".top-right")).opacity === "1";

async function askForCode(page, email) {
  await page.waitForSelector("#emailWay:not([hidden])", { timeout: WAIT });
  await page.click("#emailLink");
  await page.type("#email", email);
  await page.click("#emailBtn");
  await page.waitForSelector("#stepCode:not([hidden])", { timeout: WAIT });
  knownCode(email);
}

for (const width of [1280, 390]) {
  test(`a new shop signs up with an email code at ${width}px`, { skip }, async () => {
    const email = `ramesh.${width}.${Date.now()}@example.com`;
    const { page, errors } = await signInPage(width);
    await askForCode(page, email);
    assert.equal(await page.$eval("#emailShown", (e) => e.textContent), email);
    assert.match(await page.$eval(".hint", (e) => e.textContent), /Spam folder/);
    assert.equal(await page.$eval("#resendBtn", (e) => e.disabled), true);
    assert.match(await page.$eval("#resendBtn", (e) => e.textContent), /New code in \d+s/);

    await page.type("#code", "000000");
    await page.waitForSelector("#codeErr:not([hidden])", { timeout: WAIT });
    assert.match(await page.$eval("#codeErr", (e) => e.textContent), /wrong\. 4 tries left/);

    await page.type("#code", CODE);
    await page.waitForSelector("#openShop:not([hidden])", { timeout: WAIT });
    assert.match(await page.$eval("#stepDone h1", (e) => e.textContent), /Your shop is ready/);
    await page.click("#openShop");
    await page.waitForFunction(dashboardReady, { timeout: WAIT });
    await page.waitForFunction(() => document.querySelector("#chat").textContent.includes("What's your shop called?"), { timeout: WAIT });
    const me = await page.evaluate(() => fetch("/api/me").then((r) => r.json()));
    assert.equal(me.email, email);
    assert.equal(me.role, "owner");
    assert.deepEqual(errors, []);
    await page.browserContext().close();
  });
}

test("the owner adds an email from the menu and signs in with it elsewhere", { skip }, async () => {
  const first = `suresh.${Date.now()}@example.com`;
  const added = `kirana.${Date.now()}@example.com`;
  const { page } = await signInPage(1280);
  await askForCode(page, first);
  await page.type("#code", CODE);
  await page.waitForSelector("#openShop:not([hidden])", { timeout: WAIT });
  await page.click("#openShop");
  await page.waitForFunction(dashboardReady, { timeout: WAIT });
  await page.waitForFunction(() => document.querySelector("#chat").textContent.includes("What's your shop called?"), { timeout: WAIT });
  const me = await page.evaluate(() => fetch("/api/me").then((r) => r.json()));

  await page.click("#menuBtn");
  await page.waitForSelector("#emailItem", { visible: true, timeout: WAIT });
  await page.click("#emailItem");
  await page.waitForSelector("#addEmail", { timeout: WAIT });
  await page.type("#addEmail", added);
  await page.click("#emailPop form button");
  await page.waitForSelector("#addEmailCode", { timeout: WAIT });
  knownCode(added);
  await page.type("#addEmailCode", "000000");
  await page.click("#emailPop form button");
  await page.waitForSelector("#emailPop .msg:not([hidden])", { timeout: WAIT });
  assert.match(await page.$eval("#emailPop .msg", (e) => e.textContent), /wrong\. 4 tries left/);
  await page.type("#addEmailCode", CODE);
  await page.click("#emailPop form button");
  await page.waitForFunction(() => document.querySelector("#emailPop").hidden, { timeout: WAIT });
  assert.equal((await page.evaluate(() => fetch("/api/me").then((r) => r.json()))).email, added);
  assert.equal(await page.$eval("#emailItem", (e) => e.textContent), "Change email");
  await page.click('#langs [data-lang="hi-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "hi", { timeout: WAIT });
  assert.equal(await page.$eval("#emailItem", (e) => e.textContent), "ईमेल बदलें");
  await page.click("#menuBtn");
  await page.click("#emailItem");
  await page.waitForSelector("#addEmail", { timeout: WAIT });
  assert.equal(await page.$eval("#emailPop h2", (e) => e.textContent), "ईमेल बदलें");
  assert.equal(await page.$eval("#emailPop .sub b", (e) => e.textContent), added);
  assert.match(await page.$eval("#emailPop form button", (e) => e.textContent), /कोड भेजिए/);
  await page.click("#emailPop [data-close]");
  await page.click('#langs [data-lang="en-IN"]');
  await page.waitForFunction(() => document.documentElement.lang === "en", { timeout: WAIT });
  await page.evaluate(() => { S.me.email = ""; applyLogin(); });
  assert.equal(await page.$eval("#emailItem", (e) => e.textContent), "Add email");
  await page.browserContext().close();

  const other = await signInPage(1280);
  await askForCode(other.page, added);
  await other.page.type("#code", CODE);
  await other.page.waitForFunction(() => location.pathname === "/", { timeout: WAIT });
  const again = await other.page.evaluate(() => fetch("/api/me").then((r) => r.json()));
  assert.equal(again.shop_id, me.shop_id);
  assert.equal(again.member_id, me.member_id);
  await other.page.browserContext().close();
});
