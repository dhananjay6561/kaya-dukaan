"use strict";

const $ = (sel) => document.querySelector(sel);
const IST = 330 * 60000;
const ACTIONS = {
  paid: { label: "Mark paid", ask: (s) => `Mark ${s} paid for 30 days?` },
  pause: { label: "Pause", ask: (s) => `Pause ${s}? Kaya stops answering until you resume.` },
  resume: { label: "Resume", ask: (s) => `Resume ${s}?` },
  overdue: { label: "Make overdue", ask: (s) => `End ${s}'s paid time now? It turns due and suspends after the grace.` },
  suspend: { label: "Suspend", ask: (s) => `Suspend ${s} now, skipping the grace?` },
};
const AUDIT_LABELS = {
  login: "Logged in", login_failed: "Wrong password", logout: "Logged out",
  mark_paid: "Marked paid", make_overdue: "Made overdue", make_suspended: "Suspended",
  admin_pause: "Paused", admin_resume: "Resumed",
};
const FILTERS = [
  ["all", "All"], ["trial", "Trial"], ["active", "Active"], ["due", "Due"], ["suspended", "Suspended"], ["setup", "In setup"],
];
const STATUS_ORDER = { suspended: 0, due: 1, trial: 2, active: 3 };

const shops = new Map();
let audit = [];
let skew = 0;
let filter = "all";
let sort = { key: "joined", dir: -1 };
const revealed = new Set();
const results = new Map();
let confirming = null;
let fresh = new Set();
let events = null;
let loaded = false;
let session = 0;

function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const kid of kids.flat()) {
    if (kid === null || kid === undefined || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
}

async function api(path, method = "GET") {
  const asked = session;
  const res = await fetch(path, { method, credentials: "same-origin", headers: method === "GET" ? {} : { "Content-Type": "application/json" } });
  const body = await res.json().catch(() => ({}));
  if (res.status === 401 && asked === session) showLogin();
  if (!res.ok) throw Object.assign(new Error(body.message || res.statusText), { status: res.status, code: body.error });
  return body;
}

const now = () => Date.now() + skew;

function ago(iso) {
  if (!iso) return "never";
  const s = Math.max(0, (now() - Date.parse(iso)) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  const d = Math.floor(s / 86400);
  return d === 1 ? "yesterday" : `${d} days ago`;
}

function day(iso) {
  return new Date(iso).toLocaleDateString("en-IN", { day: "numeric", month: "short", timeZone: "Asia/Kolkata" });
}

function stamp(iso) {
  return new Date(iso).toLocaleString("en-IN", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit", timeZone: "Asia/Kolkata" });
}

function istMidnight() {
  const t = now() + IST;
  return t - (t % 86400000) - IST;
}

function phoneDigits(p) {
  const d = (p || "").replace(/\D/g, "");
  return p && !p.startsWith("web-") && d.length >= 10 ? d : "";
}

function masked(p) {
  const d = phoneDigits(p).slice(-10);
  return d.slice(0, 2) + "xxxx" + d.slice(-2);
}

function full(p) {
  const d = phoneDigits(p);
  const cc = d.slice(0, -10);
  const n = d.slice(-10);
  return (cc ? "+" + cc + " " : "") + n.slice(0, 5) + " " + n.slice(5);
}

function plural(n, word) {
  return `${n} ${word}${n === 1 ? "" : "s"}`;
}

function billingText(s) {
  const b = s.billing;
  const plan = `${b.plan} plan`;
  if (s.is_demo) return ["active", "ok", "demo shop, never billed"];
  if (b.admin_paused) return ["paused", "bad", `${plan} · paused by admin`];
  switch (b.status) {
    case "trial":
      return ["trial", "", b.paid_until ? `${plural(b.days_left, "day")} left · till ${day(b.paid_until)}` : "starts after setup"];
    case "active":
      return ["active", "ok", `paid · ${plural(b.days_left, "day")} left · till ${day(b.paid_until)}`];
    case "due":
      return ["due", "warn", `${plan} ended · suspends ${day(b.suspends_at)} · ${plural(b.days_left, "day")} left`];
    default:
      return ["suspended", "bad", `${plan}` + (b.suspends_at ? ` · since ${day(b.suspends_at)}` : "")];
  }
}

function counts() {
  const c = { shops: 0, trial: 0, active: 0, due: 0, suspended: 0, setup: 0, today: 0, demo: 0 };
  const midnight = istMidnight();
  for (const s of shops.values()) {
    if (s.is_demo) { c.demo++; continue; }
    c.shops++;
    c[s.billing.status]++;
    if (!s.onboarded) c.setup++;
    if (s.last_active && Date.parse(s.last_active) >= midnight) c.today++;
  }
  return c;
}

function matches(s) {
  if (filter === "all") return true;
  if (filter === "setup") return !s.onboarded;
  return s.billing.status === filter;
}

function sortValue(s) {
  switch (sort.key) {
    case "name": return (s.name || "~").toLowerCase();
    case "active": return s.last_active ? Date.parse(s.last_active) : 0;
    case "entries": return s.entries_week;
    case "status": return STATUS_ORDER[s.billing.status] * 1e6 + (s.billing.days_left || 0);
    default: return Date.parse(s.created_at);
  }
}

function sorted() {
  return [...shops.values()].filter(matches).sort((a, b) => {
    const x = sortValue(a), y = sortValue(b);
    return (x < y ? -1 : x > y ? 1 : 0) * sort.dir || b.id - a.id;
  });
}

function renderCounts() {
  const c = counts();
  $("#kShops").textContent = c.shops;
  $("#kShopsSub").textContent = c.demo ? "demo shop not counted" : "";
  $("#kTrial").textContent = c.trial;
  $("#kSetup").textContent = `${c.setup} still in setup`;
  $("#kDue").textContent = c.due;
  $("#kSuspended").textContent = c.suspended;
  $("#kToday").textContent = c.today;
  const f = $("#filters");
  f.replaceChildren(...FILTERS.map(([key, label]) => {
    const n = key === "all" ? shops.size : c[key];
    return h("button", { type: "button", "aria-pressed": String(filter === key), onclick: () => { filter = key; render(); } }, label, h("span", { class: "n" }, n));
  }));
}

function nameCell(s) {
  const tags = [];
  if (s.is_demo) tags.push(h("span", { class: "tag" }, "demo"));
  if (!s.onboarded) tags.push(h("span", { class: "tag warn" }, "in setup"));
  if (s.paused) tags.push(h("span", { class: "tag" }, "owner paused Kaya"));
  return h("td", { class: "name-cell" },
    h("div", { class: "shop-name" + (s.name ? "" : " unnamed") }, s.name || "No name yet"),
    h("div", { class: "owner" }, s.owner_name ? s.owner_name : `shop #${s.id}`),
    tags.length ? h("div", { class: "tags" }, tags) : null);
}

function phoneCell(s) {
  if (!phoneDigits(s.phone)) return h("td", { "data-label": "Phone" }, h("span", { class: "phone none" }, s.phone ? "web" : "none"));
  const open = revealed.has(s.id);
  return h("td", { "data-label": "Phone" }, h("button", {
    type: "button", class: "phone", title: open ? "Hide" : "Show the full number", "aria-label": open ? "Hide number" : "Show full number",
    onclick: () => { open ? revealed.delete(s.id) : revealed.add(s.id); render(); },
  }, open ? full(s.phone) : masked(s.phone)));
}

function actionsCell(s) {
  const label = s.name || `shop #${s.id}`;
  const names = s.billing.admin_paused ? ["paid", "resume", "overdue", "suspend"] : ["paid", "pause", "overdue", "suspend"];
  const buttons = names.map((a) => h("button", {
    type: "button", class: "btn small " + (a === "paid" ? "primary" : a === "overdue" || a === "suspend" ? "quiet" : ""),
    "data-action": a, disabled: s.is_demo, title: s.is_demo ? "The demo shop is never billed" : null,
    onclick: () => { confirming = { id: s.id, action: a }; results.delete(s.id); render(); },
  }, ACTIONS[a].label));
  const cell = h("td", { class: "actions-cell" }, h("div", { class: "actions" }, buttons));
  if (confirming && confirming.id === s.id) {
    cell.append(h("div", { class: "confirm", role: "group" },
      h("span", {}, ACTIONS[confirming.action].ask(label)),
      h("button", { type: "button", class: "btn small primary", "data-confirm": "yes", onclick: () => run(s.id, confirming.action) }, "Confirm"),
      h("button", { type: "button", class: "btn small", onclick: () => { confirming = null; render(); } }, "Cancel")));
  }
  const r = results.get(s.id);
  if (r) cell.append(h("div", { class: "result " + r.kind, role: "status" }, r.text));
  return cell;
}

function row(s) {
  const [status, tone, sub] = billingText(s);
  return h("tr", { "data-id": s.id, class: fresh.has(s.id) ? "fresh" : null },
    nameCell(s),
    phoneCell(s),
    h("td", { class: "when", "data-label": "Joined" }, day(s.created_at), h("div", { class: "sub" }, ago(s.created_at))),
    h("td", { class: "when", "data-label": "Last active" }, ago(s.last_active)),
    h("td", { class: "num", "data-label": "Entries 7d" }, h("span", { class: "entries" + (s.entries_week ? "" : " zero") }, s.entries_week)),
    h("td", { class: "billing", "data-label": "Billing" },
      h("span", { class: "tag " + tone }, status),
      h("div", { class: "sub" }, sub)),
    actionsCell(s));
}

function renderTable() {
  for (const b of document.querySelectorAll("[data-sort]")) {
    if (b.dataset.sort === sort.key) b.dataset.dir = sort.dir > 0 ? "asc" : "desc";
    else delete b.dataset.dir;
  }
  const list = sorted();
  $("#rows").replaceChildren(...list.map(row));
  $("#empty").hidden = list.length > 0;
  fresh = new Set();
}

function renderAudit() {
  const items = audit.map((e) => {
    const d = e.detail || {};
    const refused = typeof d.result === "string" && d.result !== "ok";
    let what = AUDIT_LABELS[e.action] || e.action;
    if (d.before && d.after && d.before !== d.after) what += ` · ${d.before} → ${d.after}`;
    return h("li", {},
      h("span", { class: "at" }, stamp(e.at)),
      h("span", { class: "what" + (refused || e.action === "login_failed" ? " refused" : "") }, what),
      h("span", { class: "shop" }, e.shop_id ? (e.shop_name || `shop #${e.shop_id}`) : "", refused ? h("span", { class: "refused" }, ` (${d.result})`) : null),
      h("span", { class: "who" }, e.actor));
  });
  $("#audit").replaceChildren(...(items.length ? items : [h("li", { class: "none" }, "Nothing yet.")]));
}

function render() {
  if (!loaded) return;
  renderCounts();
  renderTable();
  renderAudit();
}

async function run(id, action) {
  confirming = null;
  results.set(id, { kind: "", text: "Saving…" });
  render();
  const asked = session;
  try {
    const out = await api(`/api/admin/shops/${id}/${action}`, "POST");
    if (asked !== session) return;
    shops.set(out.shop.id, out.shop);
    const [status, , sub] = billingText(out.shop);
    const done = `Done: ${status}${sub ? ", " + sub : ""}`;
    results.set(id, out.audited ? { kind: "ok", text: done } : { kind: "bad", text: `${done}. Not written to the audit log.` });
  } catch (err) {
    if (err.status === 401 || asked !== session) return;
    results.set(id, { kind: "bad", text: err.code === "demo_shop" ? "The demo shop is never billed." : `Not done: ${err.message}` });
  }
  render();
}

// A snapshot can be older than the live events that arrive while it loads, so those events are
// kept and applied again on top of it. Only the newest load is used.
let loadSeq = 0;
let missed = null;

async function load() {
  const seq = ++loadSeq;
  missed = [];
  let overview, log;
  try {
    [overview, log] = await Promise.all([api("/api/admin/shops"), api("/api/admin/audit")]);
  } catch (err) {
    if (seq === loadSeq) missed = null;
    throw err;
  }
  if (seq !== loadSeq) return;
  skew = Date.parse(overview.now) - Date.now();
  shops.clear();
  for (const s of overview.shops) shops.set(s.id, s);
  audit = log;
  const again = missed;
  missed = null;
  for (const m of again) apply(m);
  loaded = true;
  render();
}

function apply(m) {
  if (m.type === "admin_shop") {
    if (!shops.has(m.shop.id)) fresh.add(m.shop.id);
    if (m.shop.is_demo) for (const s of shops.values()) if (s.is_demo && s.id !== m.shop.id) shops.delete(s.id);
    shops.set(m.shop.id, m.shop);
  } else if (m.type === "admin_shop_gone") {
    shops.delete(m.shop_id);
  } else if (m.type === "admin_audit") {
    if (!audit.some((a) => a.id === m.entry.id)) audit = [m.entry, ...audit].slice(0, 50);
  } else return;
  if (missed) missed.push(m);
  render();
}

function setLive(on) {
  $("#live").classList.toggle("on", on);
  $("#liveText").textContent = on ? "Live" : "Reconnecting";
}

let backoff = 1000;
let retryTimer = null;

function retry() {
  const wait = backoff;
  backoff = Math.min(backoff * 2, 30000);
  $("#liveText").textContent = `Reconnecting in ${Math.round(wait / 1000)}s`;
  retryTimer = setTimeout(() => { retryTimer = null; if (loaded || !$("#app").hidden) listen(); }, wait);
}

function listen() {
  if (events) events.close();
  let first = true;
  events = new EventSource("/api/admin/events");
  events.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.type === "hello") {
      setLive(true);
      backoff = 1000;
      if (!first) load().catch(() => {});
      first = false;
    } else apply(m);
  };
  events.onerror = async () => {
    setLive(false);
    if (events.readyState !== EventSource.CLOSED) return;
    const asked = session;
    const res = await fetch("/api/admin/session", { credentials: "same-origin" }).catch(() => null);
    if (asked !== session) return;
    if (res && res.status === 401) showLogin();
    else retry();
  };
}

function showLogin() {
  if (events) { events.close(); events = null; }
  if (retryTimer) { clearTimeout(retryTimer); retryTimer = null; }
  loaded = false;
  session++;
  loadSeq++;
  missed = null;
  confirming = null;
  results.clear();
  revealed.clear();
  $("#app").hidden = true;
  $("#login").hidden = false;
  document.body.classList.remove("booting");
  $("#password").focus();
}

function showApp() {
  $("#login").hidden = true;
  $("#app").hidden = false;
  document.body.classList.remove("booting");
  load().catch(() => {});
  listen();
}

$("#loginForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const err = $("#loginError");
  err.textContent = "";
  const res = await fetch("/api/admin/login", {
    method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ password: $("#password").value }),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const msg = body.message || "Could not log in.";
    err.textContent = msg.charAt(0).toUpperCase() + msg.slice(1) + ".";
    $("#password").select();
    return;
  }
  $("#password").value = "";
  showApp();
});

$("#logout").addEventListener("click", async () => {
  let note = "";
  await api("/api/admin/logout", "POST").catch((err) => {
    if (err.code === "logout_not_saved") note = "Logout not saved: sessions end now but may come back after a restart.";
  });
  showLogin();
  $("#loginError").textContent = note;
});

for (const b of document.querySelectorAll("[data-sort]")) {
  b.addEventListener("click", () => {
    const key = b.dataset.sort;
    sort = sort.key === key ? { key, dir: -sort.dir } : { key, dir: key === "name" || key === "status" ? 1 : -1 };
    render();
  });
}

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && confirming) { confirming = null; render(); }
});

setInterval(() => { if (loaded && !confirming) render(); }, 30000);
setInterval(() => { if (loaded) load().catch(() => {}); }, 120000);

fetch("/api/admin/session", { credentials: "same-origin" }).then((r) => (r.ok ? showApp() : showLogin())).catch(showLogin);
