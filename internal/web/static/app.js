"use strict";

const $ = (s) => document.querySelector(s);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const inr = new Intl.NumberFormat("en-IN");
const rs = (n) => (n < 0 ? "-₹" : "₹") + inr.format(Math.abs(n || 0));

const store = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch {} },
};

const S = {
  cfg: null,
  shops: [],
  shopId: null,
  data: null,
  lang: store.get("kd.lang") || "hi-IN",
  lastMsgId: 0,
  busy: false,
  openCustomer: null,
  tab: "khata",
  pairCode: null,
  flashCustomer: null,
  flashEntry: null,
  code: null,
};

const ICON = {
  play: '<svg viewBox="0 0 12 12"><path d="M3 1.8v8.4L10 6z"/></svg>',
  speak: '<svg viewBox="0 0 12 12"><path d="M1.5 4.2h2L6.6 1.6v8.8L3.5 7.8h-2zM8.2 3.4a3.6 3.6 0 0 1 0 5.2l-.7-.7a2.6 2.6 0 0 0 0-3.8z"/></svg>',
};

async function api(path, opts = {}) {
  const res = await fetch(path, opts);
  const isJSON = (res.headers.get("content-type") || "").includes("application/json");
  const body = isJSON ? await res.json() : null;
  if (!res.ok) {
    const err = new Error((body && body.message) || res.statusText);
    err.code = body && body.error;
    err.status = res.status;
    throw err;
  }
  return body;
}

function toast(msg, ms = 3800) {
  const t = $("#toast");
  t.textContent = msg;
  t.hidden = false;
  clearTimeout(toast.t);
  toast.t = setTimeout(() => (t.hidden = true), ms);
}

function ago(ts) {
  const d = (Date.now() - new Date(ts).getTime()) / 1000;
  if (d < 60) return "just now";
  if (d < 3600) return Math.floor(d / 60) + " min ago";
  if (d < 86400) return Math.floor(d / 3600) + " h ago";
  const days = Math.floor(d / 86400);
  return days === 1 ? "yesterday" : days + " days ago";
}
const shortDate = (ts) => new Date(ts).toLocaleDateString("en-IN", { day: "numeric", month: "short" });
const clock = (ts) => new Date(ts).toLocaleTimeString("en-IN", { hour: "numeric", minute: "2-digit" });

/* ---------- interface language ---------- */

const T = {
  "hi-IN": {
    lblCredit: "उधार लिखा", lblPaid: "जमा हुआ", baaki: "बाकी", reorderAt: "दोबारा ऑर्डर: {n} या कम पर", chipCredit: "उधार", chipPaid: "जमा", low: "कम", out: "खत्म", overdue: "14+ दिन", stockNote: "“आटा खत्म हो रहा है” बोलिए, काया ऑर्डर तैयार करेगी। आपके “हाँ” के बाद ही जाएगा।", ledgerNote: "हर एंट्री के साथ उसकी आवाज़ और शब्द सेव हैं। सुनने के लिए ▶ दबाइए।", reminders: "रिमाइंडर", orders: "ऑर्डर", summaryBtn: "आज का हिसाब", orderDraft: "ऑर्डर तैयार · आपके “हाँ” का इंतज़ार", tapCustomer: "ग्राहक पर टैप करें, उनकी एंट्री दिखेंगी", unpaid: "{n} लोगों ने 14+ दिन से नहीं चुकाया", clear: "साफ़", advance: "एडवांस",
    emptyBig: "माइक दबाइए और बोलिए।", emptySetup: "दुकान सेट करने के लिए “नमस्ते” बोलिए।", emptyText: "काया खाता लिखती है, हर रकम पढ़कर सुनाती है, और किसी और को कुछ भेजने से पहले पूछती है।",
    speakIn: "बोलने की भाषा", hold: "बोलने के लिए दबाए रखें", hint: "या स्पेस बार दबाए रखें", ideas: "क्या बोल सकते हैं?",
    writing: "काया लिख रही है…", moment: "एक पल", listening: "सुन रही हूँ…", sub: "वैसे ही बोलिए जैसे काउंटर पर हेल्पर से बोलते हैं।",
    tabKhata: "खाता", tabLedger: "लेजर", tabStock: "स्टॉक", total: "कुल बाकी", owe: "लोगों पर बाकी", today: "आज उधार", paid: "आज जमा",
    entries: "एंट्री", payments: "भुगतान", tapSend: "भेजने के लिए फिर दबाइए", switched: "अब हिंदी में बोलिए।", logoutAsk: "लॉग आउट करें? दोबारा लॉगिन के लिए WhatsApp पर कोड भेजना होगा।",
    micDenied: "काया से बोलने के लिए माइक की अनुमति चाहिए।", noSpeech: "इस ब्राउज़र में आवाज़ पहचानने की सुविधा नहीं है। Chrome या Edge इस्तेमाल कीजिए, GROQ_API_KEY सेट कीजिए, या नीचे लिखिए।", holdLonger: "बोलते समय माइक दबाए रखिए, फिर छोड़िए।", noAudio: "कोई आवाज़ रिकॉर्ड नहीं हुई। माइक जाँचिए।",
  },
  "en-IN": {
    lblCredit: "Credit written", lblPaid: "Payment", baaki: "due", reorderAt: "reorder at {n} or less", chipCredit: "credit", chipPaid: "paid", low: "low", out: "out", overdue: "14+ days", stockNote: "Say “atta is running out” and Kaya drafts the order. It goes out only after your “yes”.", ledgerNote: "Every entry keeps the words and the voice note it came from. Tap ▶ to hear it.", reminders: "Reminders", orders: "Orders", summaryBtn: "Today’s summary", orderDraft: "Order draft · waiting for your “yes”", tapCustomer: "tap a customer for their entries", unpaid: "{n} unpaid for 14+ days", clear: "clear", advance: "advance",
    emptyBig: "Hold the mic and speak.", emptySetup: "Say “namaste” to set up the shop.", emptyText: "Kaya writes the khata, reads every amount back, and asks before anything goes to another person.",
    speakIn: "You speak", hold: "Hold to speak", hint: "or hold the space bar", ideas: "What can I say?",
    writing: "Kaya is writing…", moment: "one moment", listening: "Listening…", sub: "Speak the way you'd tell a helper at the counter.",
    tabKhata: "Khata", tabLedger: "Ledger", tabStock: "Stock", total: "Total due", owe: "customers owe", today: "Credit today", paid: "Paid today",
    entries: "entries", payments: "payments", tapSend: "Tap again to send", switched: "Switched to English.", logoutAsk: "Log out? To sign in again, you'll send a code on WhatsApp.",
    micDenied: "Microphone permission is needed to speak to Kaya.", noSpeech: "This browser has no built-in speech recognition. Use Chrome or Edge, set GROQ_API_KEY, or type below.", holdLonger: "Hold the mic while you speak, then let go.", noAudio: "No audio was recorded. Check the microphone.",
  },
  "kn-IN": {
    lblCredit: "ಸಾಲ ಬರೆಯಲಾಗಿದೆ", lblPaid: "ಜಮಾ", baaki: "ಬಾಕಿ", reorderAt: "{n} ಅಥವಾ ಕಡಿಮೆ ಆದಾಗ ಮರು ಆರ್ಡರ್", chipCredit: "ಸಾಲ", chipPaid: "ಜಮಾ", low: "ಕಡಿಮೆ", out: "ಖಾಲಿ", overdue: "14+ ದಿನ", stockNote: "ಸ್ಟಾಕ್ ಖಾಲಿಯಾಗುತ್ತಿದೆ ಎಂದು ಹೇಳಿ, ಕಾಯಾ ಆರ್ಡರ್ ಸಿದ್ಧಪಡಿಸುತ್ತಾಳೆ. ನಿಮ್ಮ ಒಪ್ಪಿಗೆಯ ನಂತರವೇ ಹೋಗುತ್ತದೆ.", ledgerNote: "ಪ್ರತಿ ನಮೂದು ತನ್ನ ಧ್ವನಿಯನ್ನು ಇಟ್ಟುಕೊಳ್ಳುತ್ತದೆ. ಕೇಳಲು ▶ ಒತ್ತಿ.", reminders: "ನೆನಪಿನ ಸಂದೇಶಗಳು", orders: "ಆರ್ಡರ್\u200cಗಳು", summaryBtn: "ಇಂದಿನ ಲೆಕ್ಕ", orderDraft: "ಆರ್ಡರ್ ಸಿದ್ಧ · ನಿಮ್ಮ ಒಪ್ಪಿಗೆಗಾಗಿ", tapCustomer: "ನಮೂದುಗಳಿಗಾಗಿ ಗ್ರಾಹಕರ ಮೇಲೆ ಒತ್ತಿ", unpaid: "{n} ಜನ 14+ ದಿನಗಳಿಂದ ಪಾವತಿಸಿಲ್ಲ", clear: "ಚುಕ್ತಾ", advance: "ಮುಂಗಡ",
    emptyBig: "ಮೈಕ್ ಒತ್ತಿ ಮಾತನಾಡಿ.", emptySetup: "ಅಂಗಡಿ ಹೊಂದಿಸಲು “ನಮಸ್ತೆ” ಹೇಳಿ.", emptyText: "ಕಾಯಾ ಖಾತೆ ಬರೆಯುತ್ತಾಳೆ, ಪ್ರತಿ ಮೊತ್ತವನ್ನು ಓದಿ ಹೇಳುತ್ತಾಳೆ, ಮತ್ತು ಬೇರೆಯವರಿಗೆ ಏನನ್ನಾದರೂ ಕಳುಹಿಸುವ ಮೊದಲು ಕೇಳುತ್ತಾಳೆ.",
    speakIn: "ಮಾತನಾಡುವ ಭಾಷೆ", hold: "ಮಾತನಾಡಲು ಒತ್ತಿ ಹಿಡಿಯಿರಿ", hint: "ಅಥವಾ ಸ್ಪೇಸ್ ಬಾರ್ ಒತ್ತಿ ಹಿಡಿಯಿರಿ", ideas: "ಏನು ಹೇಳಬಹುದು?",
    writing: "ಕಾಯಾ ಬರೆಯುತ್ತಿದ್ದಾಳೆ…", moment: "ಒಂದು ಕ್ಷಣ", listening: "ಕೇಳುತ್ತಿದ್ದೇನೆ…", sub: "ಅಂಗಡಿ ಸಹಾಯಕನಿಗೆ ಹೇಳುವಂತೆ ಮಾತನಾಡಿ.",
    tabKhata: "ಖಾತೆ", tabLedger: "ಲೆಡ್ಜರ್", tabStock: "ಸ್ಟಾಕ್", total: "ಒಟ್ಟು ಬಾಕಿ", owe: "ಗ್ರಾಹಕರು", today: "ಇಂದಿನ ಸಾಲ", paid: "ಇಂದಿನ ಜಮಾ",
    entries: "ನಮೂದುಗಳು", payments: "ಪಾವತಿಗಳು", tapSend: "ಕಳುಹಿಸಲು ಮತ್ತೆ ಒತ್ತಿ", switched: "ಈಗ ಕನ್ನಡದಲ್ಲಿ ಮಾತನಾಡಿ.", logoutAsk: "ಲಾಗ್ ಔಟ್ ಮಾಡಬೇಕೆ? ಮತ್ತೆ ಲಾಗಿನ್ ಆಗಲು WhatsApp ನಲ್ಲಿ ಕೋಡ್ ಕಳುಹಿಸಬೇಕು.",
    micDenied: "ಕಾಯಾ ಜೊತೆ ಮಾತನಾಡಲು ಮೈಕ್ ಅನುಮತಿ ಬೇಕು.", noSpeech: "ಈ ಬ್ರೌಸರ್\u200cನಲ್ಲಿ ಧ್ವನಿ ಗುರುತಿಸುವಿಕೆ ಇಲ್ಲ. Chrome ಅಥವಾ Edge ಬಳಸಿ, GROQ_API_KEY ಹೊಂದಿಸಿ, ಅಥವಾ ಕೆಳಗೆ ಟೈಪ್ ಮಾಡಿ.", holdLonger: "ಮಾತನಾಡುವಾಗ ಮೈಕ್ ಒತ್ತಿ ಹಿಡಿಯಿರಿ, ನಂತರ ಬಿಡಿ.", noAudio: "ಯಾವುದೇ ಧ್ವನಿ ರೆಕಾರ್ಡ್ ಆಗಿಲ್ಲ. ಮೈಕ್ ಪರಿಶೀಲಿಸಿ.",
  },
  "ta-IN": {
    lblCredit: "கடன் எழுதப்பட்டது", lblPaid: "வரவு", baaki: "பாக்கி", reorderAt: "{n} அல்லது குறைவானால் மீண்டும் ஆர்டர்", chipCredit: "கடன்", chipPaid: "வரவு", low: "குறைவு", out: "காலி", overdue: "14+ நாள்", stockNote: "சரக்கு தீர்கிறது என்று சொல்லுங்கள், காயா ஆர்டர் தயாரிப்பாள். உங்கள் சம்மதத்திற்குப் பிறகே அனுப்பப்படும்.", ledgerNote: "ஒவ்வொரு பதிவும் அதன் குரலைச் சேமிக்கிறது. கேட்க ▶ அழுத்தவும்.", reminders: "நினைவூட்டல்கள்", orders: "ஆர்டர்கள்", summaryBtn: "இன்றைய கணக்கு", orderDraft: "ஆர்டர் தயார் · உங்கள் சம்மதத்திற்காக", tapCustomer: "பதிவுகளுக்கு வாடிக்கையாளரை அழுத்தவும்", unpaid: "{n} பேர் 14+ நாட்களாக செலுத்தவில்லை", clear: "தீர்ந்தது", advance: "முன்பணம்",
    emptyBig: "மைக்கை அழுத்திப் பேசுங்கள்.", emptySetup: "கடையை அமைக்க “நமஸ்தே” என்று சொல்லுங்கள்.", emptyText: "காயா கணக்கு எழுதுவாள், ஒவ்வொரு தொகையையும் படித்துச் சொல்வாள், வேறொருவருக்கு அனுப்பும் முன் கேட்பாள்.",
    speakIn: "பேசும் மொழி", hold: "பேச அழுத்திப் பிடிக்கவும்", hint: "அல்லது ஸ்பேஸ் பாரை அழுத்திப் பிடிக்கவும்", ideas: "என்ன சொல்லலாம்?",
    writing: "காயா எழுதுகிறாள்…", moment: "ஒரு நொடி", listening: "கேட்கிறேன்…", sub: "கடை உதவியாளரிடம் சொல்வது போல் பேசுங்கள்.",
    tabKhata: "கணக்கு", tabLedger: "லெட்ஜர்", tabStock: "சரக்கு", total: "மொத்த பாக்கி", owe: "வாடிக்கையாளர்கள்", today: "இன்றைய கடன்", paid: "இன்றைய வரவு",
    entries: "பதிவுகள்", payments: "வரவுகள்", tapSend: "அனுப்ப மீண்டும் அழுத்தவும்", switched: "இப்போது தமிழில் பேசுங்கள்.", logoutAsk: "வெளியேற வேண்டுமா? மீண்டும் உள்நுழைய WhatsApp-ல் குறியீடு அனுப்ப வேண்டும்.",
    micDenied: "காயாவிடம் பேச மைக் அனுமதி தேவை.", noSpeech: "இந்த உலாவியில் குரல் அறிதல் இல்லை. Chrome அல்லது Edge பயன்படுத்துங்கள், GROQ_API_KEY அமைக்கவும், அல்லது கீழே தட்டச்சு செய்யவும்.", holdLonger: "பேசும்போது மைக்கை அழுத்திப் பிடித்து, பிறகு விடுங்கள்.", noAudio: "எந்த ஒலியும் பதிவாகவில்லை. மைக்கைச் சரிபார்க்கவும்.",
  },
};
const t = (k, n) => String((T[S.lang] || T["hi-IN"])[k] || T["en-IN"][k] || k).replace("{n}", n ?? "");
const kindOf = (kind) => (kind === "credit" ? "credit" : "payment");
const kindChip = (kind) => `<span class="chip ${kindOf(kind)}">${esc(kind === "credit" ? t("chipCredit") : t("chipPaid"))}</span>`;

function applyLang() {
  document.documentElement.lang = S.lang.slice(0, 2);
  document.querySelectorAll("[data-t]").forEach((el) => (el.textContent = t(el.dataset.t)));
  $("#ideasBtn").setAttribute("aria-label", t("ideas"));
  renderMic();
}

/* ---------- boot ---------- */

async function boot() {
  loadLabelFonts();
  S.cfg = await api("/api/config");
  // Only ask who is signed in when someone may be: a signed-out page would log a 401 for nothing.
  S.me = S.cfg.login === "required" || store.get("kd.signedIn") ? await api("/api/me").catch(() => null) : null;
  if (!S.me) store.set("kd.signedIn", "");
  if (S.cfg.login === "required" && !S.me) {
    location.replace("/login.html");
    return;
  }
  applyLogin();
  renderStatus();
  setLang(S.lang);
  await loadShops();
  const remembered = Number(store.get("kd.shop"));
  const demo = S.shops.find((s) => s.is_demo);
  S.shopId = S.me ? S.me.shop_id : S.shops.some((s) => s.id === remembered) ? remembered : demo ? demo.id : S.shops[0]?.id;
  $("#shopSelect").value = String(S.shopId);
  await loadState(true);
  if (needsLink() && S.cfg.login !== "required") showTab("whatsapp");
  live();
  bindMic();
  bindUI();
  await Promise.race([document.fonts ? document.fonts.ready : null, new Promise((r) => setTimeout(r, 1500))]);
  document.body.classList.remove("booting");
  new ResizeObserver(measureMic).observe(document.querySelector(".mic-zone"));
}

// applyLogin fits the menu to who is signed in. With WEB_LOGIN=required a shop sees only itself:
// no new shops, no demo reset and no linking of Kaya's own WhatsApp.
function applyLogin() {
  const required = S.cfg.login === "required";
  $("#signinItem").hidden = !!S.me;
  $("#devicesItem").hidden = !S.me;
  $("#logoutItem").hidden = !S.me;
  for (const id of ["#newItem", "#resetItem"]) if (required) $(id).hidden = true;
  // A helper's session can't hear the daily summary, as on WhatsApp.
  $('[data-act="summary"]').hidden = !!S.me && S.me.role !== "owner";
  if (required) {
    $("#tab-whatsapp").hidden = true;
    $("#shopSelect").disabled = true;
  }
}

async function showDevices() {
  const list = await api("/api/auth/sessions");
  const pop = $("#devicesPop");
  pop.innerHTML = `<h2>Signed-in devices</h2>` + list.map((d) => `
    <div class="device">
      <div><b>${esc(d.device || (d.client === "app" ? "Kaya app" : "Browser"))}</b>${d.current ? ` <span class="count">this one</span>` : ""}
      <div class="sub">${d.role === "helper" ? "Helper · " : ""}${d.client === "app" ? "App" : "Website"} · last used ${ago(d.last_seen)}</div></div>
      ${d.current ? "" : `<button data-end="${d.id}">Sign out</button>`}
    </div>`).join("") + `<button class="close" data-close>Close</button>`;
  pop.hidden = false;
}

function measureMic() {
  const h = document.querySelector(".mic-zone").offsetHeight;
  document.querySelector(".talk").style.setProperty("--mic-h", h + "px");
}

function needsLink() {
  const wa = S.cfg.whatsapp || {};
  return wa.enabled && wa.status?.state !== "connected";
}

async function loadShops() {
  S.shops = await api("/api/shops");
  $("#shopSelect").innerHTML = S.shops
    .map((s) => `<option value="${s.id}">${esc(s.name || "New shop (not set up)")}${s.is_demo ? " · demo" : s.phone && !s.phone.startsWith("web-") ? " · WhatsApp" : ""}</option>`)
    .join("");
}

let loadTimer = null;
function scheduleLoad() {
  clearTimeout(loadTimer);
  loadTimer = setTimeout(() => loadState(false), 120);
}

// Only the newest request may render: an older one for this or another shop can answer last.
// A caller is let go only once the newest load has landed, so it never goes on with old data.
let loadSeq = 0;
let newestLoad = null;
let loadRetry = null;
let loadWait = 1000;
async function loadState(first) {
  let load = (newestLoad = fetchState(first));
  await load;
  while (load !== newestLoad) await (load = newestLoad);
}

async function fetchState(first) {
  if (!S.shopId) return;
  const seq = ++loadSeq;
  const shopId = S.shopId;
  let data;
  try {
    data = await api(`/api/shops/${shopId}/state`);
  } catch (e) {
    if (seq !== loadSeq) return;
    if (e.status === 404 && !loadState.retried) {
      loadState.retried = true;
      try {
        await resync();
      } finally {
        loadState.retried = false;
      }
      return;
    }
    if (loadWait === 1000) toast("Couldn't load the khata: " + e.message);
    if (!e.status || e.status >= 500 || e.status === 408 || e.status === 429) {
      clearTimeout(loadRetry);
      loadRetry = setTimeout(scheduleLoad, loadWait);
      loadWait = Math.min(loadWait * 2, 30000);
    }
    return;
  }
  if (seq !== loadSeq || shopId !== S.shopId) return;
  clearTimeout(loadRetry);
  loadWait = 1000;
  const otherShop = !S.data || S.data.shop.id !== data.shop.id;
  S.data = data;
  render(first || otherShop);
}

let es = null;
let opened = 0;
let backoff = 1000;
let retryTimer = null;
let streamBroke = false;

// The browser retries a dropped stream by itself, but an HTTP error (a proxy's 502 during a
// deploy) closes it for good, so that case is retried here.
function listen() {
  if (es) es.close();
  clearTimeout(retryTimer);
  const src = (es = new EventSource("/api/events"));
  src.onerror = () => {
    if (src !== es) return;
    streamBroke = true;
    if (src.readyState !== EventSource.CLOSED) return;
    retryTimer = setTimeout(listen, backoff);
    backoff = Math.min(backoff * 2, 30000);
  };
  es.onmessage = (ev) => {
    let m;
    try { m = JSON.parse(ev.data); } catch { return; }
    onEvent(m);
    if (shared) shared.postMessage({ event: m });
  };
}

// Over plain http a browser opens at most six connections to a host, so its tabs share one stream:
// the tab holding the lock passes events on. Without locks, a hidden tab lets go of its stream.
let shared = null;
function live() {
  if (!navigator.locks || !window.BroadcastChannel) {
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        if (es) es.close();
        es = null;
        clearTimeout(retryTimer);
      } else if (!es) listen();
    });
    if (document.visibilityState !== "hidden") listen();
    return;
  }
  const me = Math.random().toString(36).slice(2);
  const channel = new BroadcastChannel("kd.events");
  let leading = false;
  // A tab that joins or comes into view asks the holder: an open stream says so, a broken one is retried at once.
  channel.onmessage = ({ data }) => {
    if (leading) {
      if (!data.join) return;
      if (es && es.readyState === EventSource.OPEN && opened > 0) channel.postMessage({ live: data.join });
      else if (!es || es.readyState === EventSource.CLOSED) {
        backoff = 1000;
        listen();
      }
      return;
    }
    if (data.live === me && !opened) {
      opened = 1;
      streamBroke = false;
    }
    if (data.event) onEvent(data.event);
  };
  document.addEventListener("visibilitychange", () => {
    if (!leading && document.visibilityState === "visible") channel.postMessage({ join: me });
  });
  const lead = () => {
    leading = true;
    shared = channel;
    listen();
    return new Promise(() => {});
  };
  navigator.locks.request("kd.events", { ifAvailable: true }, (lock) => {
    if (lock) return lead();
    streamBroke = true;
    channel.postMessage({ join: me });
    navigator.locks.request("kd.events", () => {
      streamBroke = true;
      return lead();
    });
  });
}

function onEvent(m) {
  if (m.type === "hello") {
    // Every (re)connection resyncs, so nothing that happened while we were away is missed,
    // including when the very first connection had to be retried.
    if (opened++ > 0 || streamBroke) resync();
    streamBroke = false;
    backoff = 1000;
    return;
  }
  if (m.type === "shop") {
    if (m.shop_id === S.shopId) scheduleLoad();
    else if (!S.shops.some((s) => s.id === m.shop_id)) {
      loadShops().then(() => {
        if (!S.shops.some((s) => s.id === S.shopId)) return resync();
        $("#shopSelect").value = String(S.shopId);
      }, () => {});
    }
  }
  if (m.type === "whatsapp") onWhatsApp(m.status);
}

// A phone code asked for under one QR session is dead once that session ends, even if it arrives later.
let pairSeq = 0;
let pairBusy = false;
let repairBusy = false;
function onWhatsApp(status) {
  if (!S.cfg.whatsapp) S.cfg.whatsapp = {};
  const was = S.cfg.whatsapp.status?.state;
  S.cfg.whatsapp.status = status;
  if ((was === "qr" && status.state !== "qr") || status.state === "connected") {
    S.pairCode = null;
    pairSeq++;
  }
  if (status.state === "connected") {
    if (was && was !== "connected") {
      toast("WhatsApp linked. Send a voice note to +" + status.phone);
      showTab("khata");
      loadShops().then(() => ($("#shopSelect").value = String(S.shopId)), () => {});
    }
  }
  renderStatus();
  renderWhatsApp();
}

async function resync() {
  try {
    S.cfg = await api("/api/config");
  } catch { return; }
  renderStatus();
  try {
    await loadShops();
  } catch { return; }
  if (!S.shops.some((s) => s.id === S.shopId)) {
    const demo = S.shops.find((s) => s.is_demo) || S.shops[0];
    if (demo) S.shopId = demo.id;
  }
  $("#shopSelect").value = String(S.shopId);
  await loadState(false);
}

document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible" && S.cfg) resync();
});
window.addEventListener("online", () => S.cfg && resync());

/* ---------- render ---------- */

function layers() {
  const c = S.cfg;
  const wa = c.whatsapp || {};
  const st = wa.status?.state;
  return [
    ["Speech", c.stt === "groq-whisper" ? "Groq Whisper" : "Browser speech", c.stt === "groq-whisper" ? "" : "wait"],
    ["Understanding", c.nlu === "groq-llm" ? "Groq LLM + checks" : "Built-in parser", c.nlu === "groq-llm" ? "" : "wait"],
    ["Khata", "Postgres", ""],
    ["Reply voice", c.tts === "elevenlabs" ? "ElevenLabs" : "Browser voice", c.tts === "elevenlabs" ? "" : "wait"],
    ["WhatsApp", !wa.enabled ? "Off" : st === "connected" ? "Linked" : st === "qr" ? "Waiting to link" : "Connecting", !wa.enabled ? "off" : st === "connected" ? "" : "wait"],
  ];
}

function renderStatus() {
  const c = S.cfg;
  const full = c.stt === "groq-whisper" && c.nlu === "groq-llm";
  const wa = c.whatsapp || {};
  const linked = wa.status?.state === "connected";
  const label = (full ? "Full voice" : "No-key mode") + (wa.enabled ? (linked ? " · WhatsApp linked" : " · WhatsApp not linked") : "");
  $("#statusBtn").innerHTML = `<span class="led ${full ? "" : "wait"}"></span><span class="txt">${esc(label)}</span>`;
  $("#statusPop").innerHTML =
    layers().map(([k, v, st]) => `<div class="row"><span class="led ${st}"></span><span class="muted">${k}</span><b>${esc(v)}</b></div>`).join("") +
    `<div class="hint">${full ? "All keys set." : "Everything works without keys. Add GROQ_API_KEY and ELEVENLABS_API_KEY in .env for Whisper, the LLM and a natural voice."}</div>`;
  const led = $("#tabWa");
  led.className = "led " + (!wa.enabled ? "off" : linked ? "" : "wait");
  // With login required only the super admin links Kaya's number, so shops get no QR banner.
  $("#waBanner").hidden = !(wa.enabled && !linked) || S.cfg.login === "required";
}

function render(first) {
  const keep = [...document.querySelectorAll(".panel")].map((p) => [p, p.scrollTop]);
  const d = S.data;
  const shop = d.shop;
  $("#shopName").textContent = shop.name || "New shop";
  $("#shopSub").textContent = !shop.onboarded
    ? "Not set up yet. Say “namaste” to begin."
    : shop.paused ? "Paused. Say “chalu karo” to resume." : t("sub");
  let note = document.querySelector(".lang-note");
  const msg = langNote();
  if (msg && !note) {
    document.querySelector(".talk-head").insertAdjacentHTML("afterend", `<div class="lang-note"></div>`);
    note = document.querySelector(".lang-note");
  }
  if (note) { note.textContent = msg; note.hidden = !msg; }
  $("#resetItem").hidden = !shop.is_demo;
  renderStats(d.today);
  renderCustomers(d.customers, d.today);
  renderLedger(d.entries);
  renderStock(d.products, d.orders);
  renderReminders(d.reminders);
  renderChat(d.messages, first);
  renderIdeas();
  renderWhatsApp();
  keep.forEach(([p, top]) => (p.scrollTop = top));
}

function renderStats(d) {
  $("#stats").innerHTML = `
    <div class="stat"><div class="k">${t("total")}</div><div class="v">${rs(d.outstanding)}</div><div class="n">${d.customers_owing} ${t("owe")}</div></div>
    <div class="stat"><div class="k">${t("today")}</div><div class="v ${d.credit_given > 0 ? "credit" : "zero"}">${rs(d.credit_given)}</div><div class="n">${d.credit_count} ${t("entries")}</div></div>
    <div class="stat"><div class="k">${t("paid")}</div><div class="v ${d.payments_received > 0 ? "payment" : "zero"}">${rs(d.payments_received)}</div><div class="n">${d.payment_count} ${t("payments")}</div></div>`;
}

function renderCustomers(list, today) {
  $("#tabKhata").textContent = list.length || "";
  const overdue = (today && today.overdue) || [];
  $("#overdueNote").innerHTML = overdue.length
    ? `<span class="chip warn">${esc(t("unpaid", overdue.length))}</span>`
    : `<span class="muted" style="font-size:12.5px">${esc(t("tapCustomer"))}</span>`;
  if (!list.length) {
    $("#customers").innerHTML = `<li class="muted" style="padding:14px 2px;font-size:13.5px">No customers yet. Say “Ramesh ne 200 udhaar liya” and Kaya opens the khata.</li>`;
    return;
  }
  $("#customers").innerHTML = list
    .map((c) => {
      const alias = (c.aliases || []).find((a) => /\b(ji|bhaiya|didi|akka|uncle|aunty)\b/i.test(a)) || "";
      const open = S.openCustomer === c.id;
      return `<li>
        <button class="cust ${S.flashCustomer === c.id ? "flash" : ""}" data-cust="${c.id}" aria-expanded="${open}">
          <span><span class="name">${esc(c.name)}</span> ${c.overdue ? `<span class="chip warn">${esc(t("overdue"))}</span>` : ""}${c.reminders_off ? ` <span class="chip grey">reminders off</span>` : ""}<br><span class="alias">${esc(alias)}</span></span>
          <span><div class="bal ${c.balance <= 0 ? "zero" : ""}">${c.balance > 0 ? rs(c.balance) : c.balance < 0 ? rs(-c.balance) + " " + t("advance") : t("clear")}</div>
          <div class="when">${c.last_entry ? ago(c.last_entry) : ""}</div></span>
        </button>
        ${open ? `<div class="cust-more">${customerEntries(c.id)}</div>` : ""}
      </li>`;
    })
    .join("");
}

function customerEntries(id) {
  const es = S.data.entries.filter((e) => e.customer_id === id && !e.undone_at).slice(0, 5);
  if (!es.length) return `<span class="muted">No recent entries.</span>`;
  return `<ul>${es.map((e) => `<li><span>${shortDate(e.created_at)} · ${kindChip(e.kind)} ${esc(e.items || "")}</span><b>${rs(e.amount)}</b></li>`).join("")}</ul>`;
}

function renderLedger(list) {
  if (!list.length) {
    $("#ledger").innerHTML = `<li class="muted" style="padding:14px 2px;font-size:13.5px">Nothing written yet.</li>`;
    return;
  }
  $("#ledger").innerHTML = list
    .map(
      (e) => `<li class="${e.undone_at ? "undone" : ""} ${S.flashEntry === e.id ? "flash" : ""}">
      <span class="who"><span class="nm">${esc(e.customer_name)}</span> ${kindChip(e.kind)} <span class="ts">${ago(e.created_at)}${e.source === "whatsapp" ? " · WhatsApp" : ""}${e.undone_at ? " · undone" : ""}</span></span>
      <span class="amt ${kindOf(e.kind)}">${rs(e.amount)}</span>
      ${e.transcript ? `<span class="said">${e.audio_id ? `<button class="iconbtn" data-audio="${e.audio_id}" title="Play the original voice note">${ICON.play}</button>` : ""}“${esc(e.transcript)}”</span>` : ""}
    </li>`
    )
    .join("");
}

function renderStock(products, orders) {
  const low = products.filter((p) => p.stock <= p.reorder_level).length;
  $("#tabStock").textContent = low ? `${low} ${t("low")}` : "";
  $("#stock").innerHTML = products
    .map((p) => {
      const isLow = p.stock <= p.reorder_level;
      const pct = Math.min(100, Math.round((p.stock / Math.max(1, p.reorder_level * 2)) * 100));
      const chip = p.stock === 0 ? `<span class="chip credit">${esc(t("out"))}</span>` : isLow ? `<span class="chip warn">${esc(t("low"))}</span>` : "";
      return `<li><span>${esc(p.name)} ${chip}<br><span class="sm">${esc(p.distributor_name)}</span></span>
        <span class="right"><span class="bar"><i class="${isLow ? "low" : ""}" style="width:${pct}%"></i></span><span>${p.stock} ${esc(p.unit)}</span></span></li>`;
    })
    .join("");
  $("#ordersWrap").hidden = !orders.length;
  $("#orders").innerHTML = orders
    .map(
      (o) => `<li><span>${o.qty} ${esc(o.unit)} ${esc(o.product_name)} → ${esc(o.distributor_name)}<br><span class="sm">${ago(o.created_at)}</span></span>
      <span class="chip ${o.status === "sent" ? "ok" : o.status === "cancelled" ? "grey" : "warn"}">${o.status === "sent" ? "sent on WhatsApp" : o.status}</span></li>`
    )
    .join("");
}

function renderReminders(list) {
  $("#remindersWrap").hidden = !list.length;
  $("#reminders").innerHTML = list
    .map((r) => `<li><span>${esc(r.customer_name)} · ${rs(r.amount)}<br><span class="sm">${ago(r.created_at)}</span></span><span class="chip ${r.status === "sent" ? "ok" : r.status === "expired" || r.status === "opted_out" ? "grey" : "warn"}">${r.status === "sent" ? "sent on WhatsApp" : r.status === "expired" ? "expired" : r.status === "opted_out" ? "reminders off" : "ready to send"}</span></li>`)
    .join("");
}

function ideaGroups() {
  const shop = S.data.shop;
  if (!shop.onboarded)
    return S.lang === "en-IN"
      ? [["Set up the shop", ["Namaste", "Shree Ganesh Kirana", "Sharma ji"]]]
      : [["दुकान सेट करें", ["नमस्ते", "श्री गणेश किराना", "शर्मा जी"]]];
  if (S.lang === "kn-IN" && S.cfg.keys.groq)
    return [
      ["ಖಾತೆ", ["ರಮೇಶ್ ಭಯ್ಯ 260 ರೂಪಾಯಿ ಸಾಲ ತಗೊಂಡ್ರು", "ಶರ್ಮಾ ಜೀ 500 ರೂಪಾಯಿ ಕೊಟ್ರು", "ಶರ್ಮಾ ಜೀ ಎಷ್ಟು ಬಾಕಿ ಇದೆ?"]],
      ["ಸ್ಟಾಕ್", ["ಹಿಟ್ಟು ಎಷ್ಟು ಚೀಲ ಉಳಿದಿದೆ?", "ಹಿಟ್ಟಿನ 10 ಚೀಲ ಬಂತು"]],
      ["ದಿನ", ["ಇವತ್ತಿನ ಲೆಕ್ಕ ಹೇಳು", "ತಪ್ಪಾಯ್ತು, ತೆಗೆದುಹಾಕು"]],
    ];
  if (S.lang === "ta-IN" && S.cfg.keys.groq)
    return [
      ["கணக்கு", ["ரமேஷ் பையா 260 ரூபாய் கடன் வாங்கினார்", "ஷர்மா ஜி 500 ரூபாய் கொடுத்தார்", "ஷர்மா ஜிக்கு எவ்வளவு பாக்கி?"]],
      ["சரக்கு", ["அரிசி எத்தனை மூட்டை இருக்கு?", "மாவு 10 மூட்டை வந்தது"]],
      ["நாள்", ["இன்றைய கணக்கு சொல்லு", "தவறு, நீக்கு"]],
    ];
  if (S.lang === "en-IN")
    return [
      ["Khata", ["Ramesh bhaiya took 260 on credit", "Sharma paid 500", "How much does Sharma owe?"]],
      ["Stock", ["How much atta is left?", "10 bags of atta arrived", "2 bags of sugar sold", "What is running low?"]],
      ["Day and control", ["Today's summary", "That's wrong, remove it", "Status", "Pause"]],
    ];
  return [
    ["खाता", ["रमेश भैया ने दो किलो चावल और एक तेल लिया, 260 उधार लिख दो", "शर्मा जी ने 500 दे दिए", "शर्मा जी का कितना बाकी है?", "किस किस का बाकी है?"]],
    ["स्टॉक", ["आटे की कितनी बोरी बची है?", "आटे की 10 बोरी आ गई", "2 बोरी चीनी बिक गई", "क्या क्या खत्म हो रहा है?"]],
    ["दिन का हिसाब", ["आज का हिसाब सुनाओ", "गलत है, हटा दो", "अब तक क्या किया?", "रुक जाओ"]],
  ];
}

function ideasHTML(groups, titled) {
  return groups.map(([t, lines]) => `${titled ? `<h4>${esc(t)}</h4>` : ""}<div class="ideas">${lines.map((l) => `<button class="say" data-say="${esc(l)}">“${esc(l)}”</button>`).join("")}</div>`).join("");
}

function renderIdeas() {
  $("#sheet").innerHTML = ideasHTML(ideaGroups(), true) + `<p class="muted" style="font-size:12px;margin:12px 0 0">Tap a line to send it, or hold the mic and say it in your own words.</p>`;
}

function renderChat(messages, first) {
  const chat = $("#chat");
  if (!messages.length) {
    const groups = ideaGroups();
    chat.innerHTML = `<div class="empty"><div class="big">${esc(S.data.shop.onboarded ? t("emptyBig") : t("emptySetup"))}</div>
      <p>${esc(t("emptyText"))}</p>${ideasHTML(groups, true)}</div>`;
    S.lastMsgId = 0;
    return;
  }
  const lastSeen = S.lastMsgId;
  chat.innerHTML = messages.map((m) => messageHTML(m, !first && m.id > lastSeen)).join("");
  S.lastMsgId = messages[messages.length - 1].id;
  chat.scrollTop = chat.scrollHeight;
}

function messageHTML(m, isNew) {
  const meta = m.meta || {};
  const via = m.source === "whatsapp" ? '<span class="via wa">WhatsApp</span>' : m.source === "scheduled" ? '<span class="via">9 pm summary</span>' : "";
  if (m.role === "owner") {
    return `<div class="msg owner ${isNew ? "" : "still"}">
      <div class="bubble">${esc(m.text)}</div>
      <div class="meta">${via}${m.audio_id ? `<button class="iconbtn" data-audio="${m.audio_id}" title="Play what was said">${ICON.play}</button>` : ""}<span>${clock(m.created_at)}</span></div>
    </div>`;
  }
  if (m.role === "contact") {
    const c = meta.contact || {};
    const note = meta.reminders ? ` · reminders ${meta.reminders}` : "";
    return `<div class="msg kaya contact ${isNew ? "" : "still"}">
      <div class="bubble">${esc(m.text)}</div>
      <div class="meta">${via}${m.audio_id ? `<button class="iconbtn" data-audio="${m.audio_id}" title="Play what was said">${ICON.play}</button>` : ""}<span><span class="who">${esc(c.name || "")}</span> (${esc(c.kind || "")})${esc(note)} · ${clock(m.created_at)}</span></div>
    </div>`;
  }
  const card = meta.card ? cardHTML(meta.card) : "";
  const opts = isLatest(m) && meta.options && meta.options.length ? `<div class="opts">${meta.options.map((o) => `<button class="opt" data-say="${esc(o)}">${esc(o)}</button>`).join("")}</div>` : "";
  return `<div class="msg kaya ${isNew ? "" : "still"}">
    <div class="bubble">${esc(S.code && S.code.id === m.id ? S.code.text : m.text)}</div>
    ${card}
    ${opts}
    <div class="meta">${via}<button class="iconbtn" data-speak="${m.id}" title="Hear it again">${ICON.speak}</button><span>Kaya · ${clock(m.created_at)}</span></div>
  </div>`;
}

function isLatest(m) {
  const msgs = S.data.messages.filter((x) => x.role !== "contact");
  return msgs.length && msgs[msgs.length - 1].id === m.id;
}

function cardHTML(card) {
  const d = card.data;
  switch (card.type) {
    case "entry":
      return `<div class="rc"><div class="rc-row"><span class="lbl">${esc(d.kind === "credit" ? t("lblCredit") : t("lblPaid"))} · ${esc(d.customer)}</span>${kindChip(d.kind)}</div>
        <div class="rc-row"><span class="amt ${kindOf(d.kind)}">${rs(d.amount)}</span><span>${esc(t("baaki"))} <b>${rs(d.balance)}</b></span></div>
        ${d.items ? `<div class="said">${esc(d.items)}</div>` : ""}</div>`;
    case "balance":
      return `<div class="rc"><div class="rc-row"><span class="lbl">${esc(d.customer)}</span><span class="amt">${rs(d.balance)}</span></div>
        <ul>${(d.entries || []).map((e) => `<li><span>${shortDate(e.created_at)} ${kindChip(e.kind)}</span><b>${rs(e.amount)}</b></li>`).join("")}</ul></div>`;
    case "summary":
      return `<div class="rc"><div class="rc-row"><span class="lbl">Aaj ka hisaab</span></div>
        <ul><li><span>Udhaar diya</span><b class="credit">${rs(d.credit_given)}</b></li><li><span>Wapas aaye</span><b class="payment">${rs(d.payments_received)}</b></li><li><span>Kul baaki</span><b>${rs(d.outstanding)}</b></li>
        ${(d.overdue || []).map((c) => `<li><span>${esc(c.name)} <span class="chip warn">${esc(t("overdue"))}</span></span><b>${rs(c.balance)}</b></li>`).join("")}</ul></div>`;
    case "dues":
      return d && d.length ? `<div class="rc"><ul>${d.slice(0, 6).map((c) => `<li><span>${esc(c.name)}</span><b>${rs(c.balance)}</b></li>`).join("")}</ul></div>` : "";
    case "order_confirm":
      return `<div class="rc"><div class="lbl">${esc(t("orderDraft"))}</div><ul>${d.map((o) => `<li><span>${esc(o.qty)} ${esc(o.unit)} ${esc(o.product)}</span><span class="muted">${esc(o.distributor)}</span></li>`).join("")}</ul></div>`;
    case "order_placed":
      return `<div class="rc"><ul>${d.map((o) => `<li><span>${esc(o.qty)} ${esc(o.unit)} ${esc(o.product)} → ${esc(o.distributor)}</span><span class="chip ${o.sent ? "ok" : "warn"}">${o.sent ? "sent" : "confirmed"}</span></li>`).join("")}</ul></div>`;
    case "reminders":
      return d && d.length ? `<div class="rc"><ul>${d.map((r) => `<li><span>${esc(r.customer)} · ${rs(r.amount)}</span><span class="chip ${r.status === "sent" ? "ok" : "warn"}">${r.status === "sent" ? "sent" : "ready"}</span></li>`).join("")}</ul></div>` : "";
    case "undo":
      return d ? `<div class="rc"><span class="lbl">Undone</span><div style="text-decoration:line-through">${esc(d.summary)}</div></div>` : "";
    case "status":
      return d && d.length ? `<div class="rc"><ul>${d.map((a) => `<li><span style="${a.undone_at ? "text-decoration:line-through" : ""}">${esc(a.summary)}</span><span class="muted">${ago(a.created_at)}</span></li>`).join("")}</ul></div>` : "";
    case "stock":
      return d && d.product ? `<div class="rc"><div class="rc-row"><span class="lbl">${esc(d.product)}${d.delta ? ` · ${d.delta > 0 ? "+" : ""}${esc(d.delta)} ${esc(d.unit)}` : ""}</span><span class="amt ${d.stock <= d.reorder_level ? "credit" : ""}">${esc(d.stock)} ${esc(d.unit)}</span></div><div class="said">${esc(t("reorderAt", d.reorder_level + " " + d.unit))}</div></div>` : "";
    case "unclear":
      return d && d.heard ? `<div class="rc"><span class="lbl">Heard (not saved)</span><div class="said">“${esc(d.heard)}”</div></div>` : "";
  }
  return "";
}

function renderWhatsApp() {
  const wa = S.cfg.whatsapp || {};
  const st = wa.status || {};
  let html;
  if (!wa.enabled) {
    html = `<div class="wa-text"><p><b>WhatsApp is off in this run.</b></p><p>Owners don't need this page at all: they send voice notes to Kaya's WhatsApp number and get a voice note back. The khata here updates live.</p><p class="muted">To turn it on, set <code>WHATSAPP_ENABLED=true</code> in <code>.env</code>, restart, and link a number from this tab.</p></div>`;
  } else if (st.state === "connected") {
    html = `<div class="wa-text"><p><span class="led"></span> <b>Linked to +${esc(st.phone)}</b></p><p>Send a voice note to this number and watch the khata update here. Kaya answers with the transcript and a spoken reply.</p></div>`;
  } else if (S.cfg.login === "required") {
    html = `<div class="wa-text"><p><b>Kaya's WhatsApp is not linked right now.</b></p><p class="muted">The Kaya admin links it. The khata here keeps working.</p></div>`;
  } else if (st.state === "qr" && st.qr) {
    html = `<div class="wa"><img alt="WhatsApp link QR code" src="/api/whatsapp/qr.png?t=${encodeURIComponent(st.qr.slice(-12))}"><div><p><b>Link Kaya to a WhatsApp number</b></p><p class="muted">On that phone: WhatsApp → Settings → Linked devices → Link a device, then scan.</p>
      <form id="pairForm" class="pair"><input id="pairPhone" inputmode="numeric" placeholder="Or link by number: 91XXXXXXXXXX"><button class="small" type="submit">Get code</button></form>
      ${S.pairCode ? `<p class="code">${esc(S.pairCode)}</p><p class="muted">Linked devices → Link a device → Link with phone number instead, then enter this code.</p>` : ""}</div></div>`;
  } else {
    html = `<div class="wa-text"><p><b>The link code expired.</b> Start a fresh one when the phone is ready.</p><button class="small" id="waRepair">Show a new QR code</button>
      <form id="pairForm" class="pair"><input id="pairPhone" inputmode="numeric" placeholder="Or link by number: 91XXXXXXXXXX"><button class="small" type="submit">Get code</button></form>
      ${S.pairCode ? `<p class="code">${esc(S.pairCode)}</p><p class="muted">Linked devices → Link a device → Link with phone number instead, then enter this code.</p>` : ""}</div>`;
  }
  if ($("#waCard").dataset.html !== html) {
    const focused = document.activeElement && document.activeElement.id === "pairPhone" ? $("#pairPhone").value : null;
    $("#waCard").innerHTML = html;
    $("#waCard").dataset.html = html;
    if (focused !== null && $("#pairPhone")) { $("#pairPhone").value = focused; $("#pairPhone").focus(); }
  }
}

/* ---------- speaking ---------- */

// One voice at a time: every new sound stops the last one, and a reply whose audio arrives after
// a newer sound started (voiceTurn moved on) is dropped.
let audioEl = null;
let voiceTurn = 0;
function stopVoice() {
  voiceTurn++;
  if (audioEl) {
    audioEl.pause();
    if (audioEl.src.startsWith("blob:")) URL.revokeObjectURL(audioEl.src);
    audioEl = null;
  }
  if ("speechSynthesis" in window) speechSynthesis.cancel();
}

function playURL(url) {
  stopVoice();
  audioEl = new Audio(url);
  audioEl.play().catch(() => {});
}

const voiceLang = { hi: "hi-IN", en: "en-IN", kn: "kn-IN", ta: "ta-IN", te: "te-IN", mr: "mr-IN", bn: "bn-IN", gu: "gu-IN", pa: "pa-IN", ml: "ml-IN" };

function pickVoice(lang) {
  const voices = speechSynthesis.getVoices();
  const want = voiceLang[lang] || "hi-IN";
  const base = want.slice(0, 2);
  return (
    voices.find((v) => v.lang === want && /google/i.test(v.name)) ||
    voices.find((v) => v.lang === want) ||
    voices.find((v) => v.lang.replace("_", "-").startsWith(base)) ||
    (base === "en" ? voices.find((v) => v.lang.startsWith("en")) : null)
  );
}

async function speak(text, lang) {
  if (!text) return;
  const turn = ++voiceTurn;
  if (S.cfg.tts === "elevenlabs") {
    try {
      const res = await fetch("/api/tts", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ text }) });
      if (res.status === 200) {
        const blob = await res.blob();
        if (turn === voiceTurn) playURL(URL.createObjectURL(blob));
        return;
      }
    } catch {}
    if (turn !== voiceTurn) return;
  }
  if (!("speechSynthesis" in window)) return;
  stopVoice();
  const u = new SpeechSynthesisUtterance(text);
  const v = pickVoice(lang);
  if (v) u.voice = v;
  u.lang = v ? v.lang : voiceLang[lang] || "hi-IN";
  u.rate = 1.02;
  speechSynthesis.speak(u);
}
if ("speechSynthesis" in window) speechSynthesis.getVoices();

/* ---------- sending ---------- */

function showTab(tab) {
  const btn = document.querySelector(`#tabs [data-tab="${tab}"]`);
  if (!btn || btn.hidden) return;
  S.tab = tab;
  document.querySelectorAll("#tabs [role=tab]").forEach((b) => {
    b.setAttribute("aria-selected", String(b.dataset.tab === tab));
    b.tabIndex = b.dataset.tab === tab ? 0 : -1;
  });
  document.querySelectorAll(".panel").forEach((p) => (p.hidden = p.id !== "panel-" + tab));
}

const tabFor = { stock: "stock", entry: "khata", balance: "khata", undo: "ledger", order_confirm: "stock", order_placed: "stock", stock: "stock", reminders: "khata", summary: "khata", dues: "khata" };

async function handleResult(res, shopId) {
  const r = res.reply;
  if (shopId !== S.shopId) {
    if (r) speak(r.speak, r.lang);
    return;
  }
  S.flashEntry = S.flashCustomer = null;
  if (r && r.card) {
    if (r.card.type === "entry") {
      S.flashEntry = r.card.data.entry_id;
      const c = S.data.customers.find((x) => x.name === r.card.data.customer);
      if (c) S.flashCustomer = c.id;
    }
    if (r.card.type === "balance" && r.card.data) {
      const c = S.data.customers.find((x) => x.name === r.card.data.customer);
      if (c) S.flashCustomer = c.id;
    }
    if (tabFor[r.card.type]) showTab(tabFor[r.card.type]);
  }
  await loadState(false);
  S.flashEntry = S.flashCustomer = null;
  if (shopId !== S.shopId || S.data.shop.id !== shopId) {
    if (r) speak(r.speak, r.lang);
    return;
  }
  if (r && r.card && r.card.type === "helper_code") showCode(r.text);
  if (r) speak(r.speak, r.lang);
}

// The helper code is never saved, so the chat has it hidden: show the reply as sent until a reload.
function showCode(text) {
  const kaya = ((S.data && S.data.messages) || []).filter((m) => m.role === "kaya");
  if (!kaya.length) return;
  S.code = { id: kaya[kaya.length - 1].id, text };
  renderChat(S.data.messages, false);
}

function pending(text) {
  const chat = $("#chat");
  if (chat.querySelector(".empty")) chat.innerHTML = "";
  chat.insertAdjacentHTML("beforeend", `${text ? `<div class="msg owner pend"><div class="bubble">${esc(text)}</div></div>` : ""}<div class="msg kaya pend"><div class="bubble typing"><i></i><i></i><i></i></div></div>`);
  chat.scrollTop = chat.scrollHeight;
}

const canSend = () => !S.busy && R.phase === "idle";

async function sendText(text, source = "typed") {
  if (!text || !canSend()) return;
  closePops();
  setBusy(true);
  pending(text);
  const shopId = S.shopId;
  try {
    const res = await api(`/api/shops/${shopId}/say`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text, lang: S.lang, source }),
    });
    await handleResult(res, shopId);
  } catch (e) {
    toast(e.message);
    document.querySelectorAll(".msg.pend").forEach((n) => n.remove());
  } finally {
    setBusy(false);
  }
}

async function sendVoice(blob, text, confidence) {
  setBusy(true);
  pending(text || "…");
  const shopId = S.shopId;
  try {
    const fd = new FormData();
    fd.append("audio", blob, "note" + (blob.type.includes("mp4") ? ".m4a" : blob.type.includes("ogg") ? ".ogg" : ".webm"));
    fd.append("lang", S.lang);
    let res;
    if (S.cfg.keys.groq) {
      res = await api(`/api/shops/${shopId}/voice`, { method: "POST", body: fd });
    } else {
      fd.append("text", text || "");
      fd.append("confidence", String(confidence ?? ""));
      fd.append("source", "web");
      res = await api(`/api/shops/${shopId}/say`, { method: "POST", body: fd });
    }
    await handleResult(res, shopId);
  } catch (e) {
    toast(e.message);
    document.querySelectorAll(".msg.pend").forEach((n) => n.remove());
  } finally {
    setBusy(false);
  }
}

function setBusy(b) {
  S.busy = b;
  renderMic();
}

function renderMic() {
  const working = S.busy || R.phase === "stopping";
  const rec = R.phase === "recording";
  $("#micBtn").classList.toggle("busy", working);
  $("#micBtn").classList.toggle("rec", rec);
  $("#micLabel").textContent = working ? t("writing") : rec ? (R.toggle ? t("tapSend") : "Bol rahe hain…") : t("hold");
  $("#micHint").textContent = working ? t("moment") : t("hint");
}

/* ---------- recording ---------- */

const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
// phase: idle -> recording -> stopping (until the note is sent) -> idle. take tells a late
// getUserMedia from an earlier press apart from the current one.
const R = { phase: "idle", take: 0, stream: null, rec: null, chunks: [], sr: null, final: "", interim: "", conf: 0, started: 0, toggle: false, raf: 0, ctx: null, srDone: null };

function pickMime() {
  if (!window.MediaRecorder) return "";
  for (const t of ["audio/webm;codecs=opus", "audio/webm", "audio/mp4", "audio/ogg;codecs=opus"]) if (MediaRecorder.isTypeSupported(t)) return t;
  return "";
}

async function startRec() {
  if (R.phase !== "idle" || S.busy) return;
  if (!S.cfg.keys.groq && !SR) {
    toast(t("noSpeech"), 6000);
    $("#typeForm").hidden = false;
    return;
  }
  R.phase = "recording";
  R.toggle = false;
  const take = ++R.take;
  R.stream = R.rec = null;
  R.final = R.interim = "";
  R.conf = 0;
  R.chunks = [];
  R.started = performance.now();
  renderMic();
  $("#live").hidden = false;
  $("#liveText").textContent = t("listening");
  let stream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
  } catch {
    if (take !== R.take) return;
    R.phase = "idle";
    stopUI();
    toast(t("micDenied"));
    return;
  }
  if (take !== R.take || R.phase !== "recording") { stream.getTracks().forEach((t) => t.stop()); return; }
  R.stream = stream;
  const mime = pickMime();
  try {
    R.rec = new MediaRecorder(R.stream, mime ? { mimeType: mime } : undefined);
    R.rec.ondataavailable = (e) => e.data.size && R.chunks.push(e.data);
    R.rec.start(250);
  } catch {
    R.rec = null;
  }
  wave(R.stream);
  if (!S.cfg.keys.groq && SR) {
    const sr = new SR();
    sr.lang = S.lang;
    sr.interimResults = true;
    sr.continuous = true;
    sr.maxAlternatives = 1;
    sr.onresult = (ev) => {
      let fin = "", int = "";
      for (let i = 0; i < ev.results.length; i++) {
        const res = ev.results[i];
        if (res.isFinal) { fin += res[0].transcript + " "; R.conf = Math.max(R.conf, res[0].confidence || 0); }
        else int += res[0].transcript;
      }
      R.final = fin.trim();
      R.interim = int;
      $("#liveText").textContent = (R.final + " " + R.interim).trim() || t("listening");
    };
    R.srDone = new Promise((resolve) => { sr.onend = resolve; sr.onerror = resolve; });
    try { sr.start(); } catch {}
    R.sr = sr;
  } else {
    $("#liveText").textContent = "Boliye… chhodte hi bhej dungi.";
  }
}

async function stopRec() {
  if (R.phase !== "recording") return;
  R.toggle = false;
  if (!R.stream) {
    R.phase = "idle";
    stopUI();
    return;
  }
  R.phase = "stopping";
  try {
    await finishRec();
  } finally {
    R.phase = "idle";
    renderMic();
  }
}

async function finishRec() {
  const held = performance.now() - R.started;
  const recStopped = R.rec && R.rec.state !== "inactive" ? new Promise((r) => { R.rec.onstop = r; R.rec.stop(); }) : Promise.resolve();
  if (R.sr) { try { R.sr.stop(); } catch {} }
  await recStopped;
  if (R.sr) await Promise.race([R.srDone, new Promise((r) => setTimeout(r, 2500))]);
  const text = (R.final + " " + R.interim).trim();
  const blob = new Blob(R.chunks, { type: (R.rec && R.rec.mimeType) || "audio/webm" });
  R.stream && R.stream.getTracks().forEach((t) => t.stop());
  R.sr = null;
  stopUI();
  if (held < 450 && !text) {
    toast(t("holdLonger"));
    return;
  }
  if (S.cfg.keys.groq) {
    if (!blob.size) return toast(t("noAudio"));
    $("#liveText").textContent = "";
    await sendVoice(blob);
  } else {
    if (!text) {
      await sendVoice(blob, "", 0);
      return;
    }
    await sendVoice(blob, text, R.conf);
  }
}

function stopUI() {
  renderMic();
  $("#live").hidden = true;
  cancelAnimationFrame(R.raf);
  if (R.ctx) { R.ctx.close().catch(() => {}); R.ctx = null; }
}

function wave(stream) {
  const canvas = $("#wave");
  const g = canvas.getContext("2d");
  try {
    R.ctx = new (window.AudioContext || window.webkitAudioContext)();
  } catch { return; }
  const src = R.ctx.createMediaStreamSource(stream);
  const an = R.ctx.createAnalyser();
  an.fftSize = 512;
  src.connect(an);
  const buf = new Uint8Array(an.frequencyBinCount);
  const bars = 48;
  const css = getComputedStyle(document.documentElement);
  const tone = [css.getPropertyValue("--brand").trim(), css.getPropertyValue("--text").trim()];
  const draw = () => {
    an.getByteTimeDomainData(buf);
    g.clearRect(0, 0, canvas.width, canvas.height);
    const step = Math.floor(buf.length / bars);
    const w = canvas.width / bars;
    for (let i = 0; i < bars; i++) {
      let peak = 0;
      for (let j = 0; j < step; j++) peak = Math.max(peak, Math.abs(buf[i * step + j] - 128));
      const h = Math.max(4, (peak / 128) * canvas.height * 1.6);
      g.fillStyle = tone[i % 2];
      g.beginPath();
      g.roundRect(i * w + w * 0.25, (canvas.height - Math.min(h, canvas.height)) / 2, w * 0.5, Math.min(h, canvas.height), 3);
      g.fill();
    }
    R.raf = requestAnimationFrame(draw);
  };
  draw();
}

function bindMic() {
  const btn = $("#micBtn");
  btn.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    try { btn.setPointerCapture(e.pointerId); } catch {}
    if (R.phase === "recording" && R.toggle) { stopRec(); return; }
    startRec();
  });
  const up = () => {
    if (R.phase !== "recording") return;
    if (performance.now() - R.started < 300) {
      R.toggle = true;
      renderMic();
      return;
    }
    if (!R.toggle) stopRec();
  };
  btn.addEventListener("pointerup", up);
  btn.addEventListener("pointercancel", up);
  btn.addEventListener("contextmenu", (e) => e.preventDefault());
  let spaceDown = false;
  window.addEventListener("keydown", (e) => {
    if (e.code !== "Space" || e.repeat || /INPUT|TEXTAREA|SELECT|BUTTON/.test(document.activeElement.tagName)) return;
    e.preventDefault();
    spaceDown = true;
    startRec();
  });
  window.addEventListener("keyup", (e) => {
    if (e.code !== "Space" || !spaceDown) return;
    spaceDown = false;
    R.toggle = false;
    stopRec();
  });
}

/* ---------- UI ---------- */

const FONT = { "kn-IN": "Anek+Kannada", "ta-IN": "Anek+Tamil" };

async function loadLabelFonts() {
  try {
    const url = "https://fonts.googleapis.com/css2?family=Anek+Kannada:wght@400;500&family=Anek+Tamil:wght@400;500&text=" + encodeURIComponent("ಕನ್ನಡதமிழ்");
    const css = await (await fetch(url)).text();
    for (const [, family, weight, src] of css.matchAll(/font-family: '([^']+)';[^}]*?font-weight: (\d+);[^}]*?src: (url\([^)]+\))/g))
      document.fonts.add(new FontFace(family + " Label", src, { weight, display: "swap" }));
  } catch {}
}

function loadFont(lang) {
  if (!FONT[lang] || document.querySelector(`link[data-font="${lang}"]`)) return;
  const l = document.createElement("link");
  l.rel = "stylesheet";
  l.dataset.font = lang;
  l.href = `https://fonts.googleapis.com/css2?family=${FONT[lang]}:wght@400;500;600&display=swap`;
  document.head.append(l);
}

function setLang(lang, save) {
  if (!T[lang]) lang = "hi-IN";
  S.lang = lang;
  store.set("kd.lang", lang);
  loadFont(lang);
  document.querySelectorAll("#langs button").forEach((b) => b.setAttribute("aria-checked", String(b.dataset.lang === lang)));
  applyLang();
  if (S.data) {
    render(false);
  }
  if (save && S.shopId) saveLang({ shopId: S.shopId, lang });
}

// One save at a time, and the newest pick goes last, so the shop ends on the language on screen.
let langWant = null;
let langSaving = false;
async function saveLang(want) {
  langWant = want;
  if (langSaving) return;
  langSaving = true;
  let sent = null;
  let err = null;
  while (sent !== langWant) {
    sent = langWant;
    try {
      await api(`/api/shops/${sent.shopId}/lang`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ lang: sent.lang }) });
      err = null;
    } catch (e) {
      err = e;
    }
  }
  langSaving = false;
  toast(err ? err.message : t("switched"));
}

function langNote() {
  const two = S.lang.slice(0, 2);
  if (S.cfg.keys.groq || two === "hi" || two === "en") return "";
  return two === "kn"
    ? "Kannada speech works in Chrome. Replies in Kannada need GROQ_API_KEY; without it Kaya replies in Hindi."
    : "Tamil speech works in Chrome. Replies in Tamil need GROQ_API_KEY; without it Kaya replies in Hindi.";
}

function closePops(except) {
  [["#statusPop", "#statusBtn"], ["#menuPop", "#menuBtn"]].forEach(([pop, btn]) => {
    if (pop === except) return;
    $(pop).hidden = true;
    $(btn).setAttribute("aria-expanded", "false");
  });
  if (except !== "#sheet") { $("#sheet").hidden = true; $("#ideasBtn").setAttribute("aria-expanded", "false"); }
}

function togglePop(pop, btn) {
  const open = $(pop).hidden;
  closePops(pop);
  $(pop).hidden = !open;
  $(btn).setAttribute("aria-expanded", String(open));
}

async function switchShop(id) {
  S.shopId = id;
  store.set("kd.shop", String(id));
  $("#shopSelect").value = String(id);
  S.openCustomer = null;
  await loadState(true);
}

function bindUI() {
  $("#langs").addEventListener("click", (e) => {
    const b = e.target.closest("button[data-lang]");
    if (b) setLang(b.dataset.lang, true);
  });
  $("#tabs").addEventListener("click", (e) => {
    const b = e.target.closest("[data-tab]");
    if (b) showTab(b.dataset.tab);
  });
  const wide = matchMedia("(min-width: 1081px)");
  const orient = () => $("#tabs").setAttribute("aria-orientation", wide.matches ? "vertical" : "horizontal");
  orient();
  wide.addEventListener("change", orient);
  $("#tabs").addEventListener("keydown", (e) => {
    const tabs = [...document.querySelectorAll("#tabs [role=tab]:not([hidden])")];
    const i = tabs.indexOf(document.activeElement);
    const to = { ArrowDown: i + 1, ArrowRight: i + 1, ArrowUp: i - 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
    if (to === undefined || i < 0 || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    const next = tabs[(to + tabs.length) % tabs.length];
    next.focus();
    showTab(next.dataset.tab);
  });
  $("#shopSelect").addEventListener("change", (e) => switchShop(Number(e.target.value)));
  $("#statusBtn").addEventListener("click", (e) => { e.stopPropagation(); togglePop("#statusPop", "#statusBtn"); });
  $("#waBanner").addEventListener("click", () => showTab("whatsapp"));
  $("#menuBtn").addEventListener("click", (e) => { e.stopPropagation(); togglePop("#menuPop", "#menuBtn"); });
  $("#ideasBtn").addEventListener("click", (e) => { e.stopPropagation(); togglePop("#sheet", "#ideasBtn"); });
  $("#typeBtn").addEventListener("click", () => {
    const f = $("#typeForm");
    f.hidden = !f.hidden;
    if (!f.hidden) $("#typeInput").focus();
  });
  $("#menuPop").addEventListener("click", async (e) => {
    const act = e.target.closest("[data-act]")?.dataset.act;
    if (!act) return;
    closePops();
    try {
      if (act === "summary") {
        const res = await api(`/api/shops/${S.shopId}/summary`, { method: "POST" });
        showTab("khata");
        await loadState(false);
        speak(res.reply.speak, res.reply.lang);
      } else if (act === "new") {
        const shop = await api("/api/shops", { method: "POST" });
        await loadShops();
        await switchShop(shop.id);
        toast("New shop created. Say “namaste” to set it up.");
      } else if (act === "signin") {
        location.href = "/login.html";
      } else if (act === "devices") {
        await showDevices();
      } else if (act === "logout") {
        if (!confirm(t("logoutAsk"))) return;
        await api("/api/auth/logout", { method: "POST" });
        store.set("kd.signedIn", "");
        location.replace(S.cfg.login === "required" ? "/login.html" : "/");
      } else if (act === "reset") {
        if (!confirm("Reset the demo shop to its starting khata?")) return;
        const demo = await api(`/api/shops/${S.shopId}/reset`, { method: "POST" });
        await loadShops();
        await switchShop(demo.id);
      }
    } catch (err) { toast(err.message); }
  });
  document.addEventListener("submit", async (e) => {
    if (e.target.id === "typeForm") {
      e.preventDefault();
      const v = $("#typeInput").value.trim();
      if (!v || !canSend()) return;
      $("#typeInput").value = "";
      sendText(v, "typed");
      return;
    }
    if (e.target.id !== "pairForm") return;
    e.preventDefault();
    if (pairBusy) return;
    pairBusy = true;
    const seq = ++pairSeq;
    try {
      const res = await api("/api/whatsapp/pair-code", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ phone: $("#pairPhone").value.replace(/\D/g, "") }) });
      if (seq !== pairSeq) return;
      S.pairCode = res.code;
      renderWhatsApp();
    } catch (err) {
      if (seq === pairSeq) toast(err.message);
    } finally {
      pairBusy = false;
    }
  });
  $("#devicesPop").addEventListener("click", async (e) => {
    if (e.target.closest("[data-close]")) {
      $("#devicesPop").hidden = true;
      return;
    }
    const end = e.target.closest("[data-end]");
    if (!end) return;
    try {
      await api(`/api/auth/sessions/${end.dataset.end}`, { method: "DELETE" });
      await showDevices();
      toast("Signed out of that device.");
    } catch (err) { toast(err.message); }
  });
  document.addEventListener("click", async (e) => {
    if (!e.target.closest(".pop, .sheet")) closePops();
    const say = e.target.closest("[data-say]");
    if (say) return sendText(say.dataset.say, "tap");
    const au = e.target.closest("[data-audio]");
    if (au) return playURL(`/api/shops/${S.shopId}/audio/${au.dataset.audio}`);
    const sp = e.target.closest("[data-speak]");
    if (sp) {
      const m = S.data.messages.find((x) => String(x.id) === sp.dataset.speak);
      if (m) speak(m.speak || m.text, m.lang);
      return;
    }
    const cu = e.target.closest("[data-cust]");
    if (cu) {
      const id = Number(cu.dataset.cust);
      S.openCustomer = S.openCustomer === id ? null : id;
      renderCustomers(S.data.customers, S.data.today);
      return;
    }
    if (e.target.id === "waRepair" && !repairBusy) {
      repairBusy = true;
      try { await api("/api/whatsapp/repair", { method: "POST" }); } catch (err) { toast(err.message); } finally { repairBusy = false; }
    }
  });
  window.addEventListener("keydown", (e) => { if (e.key === "Escape") closePops(); });
}

boot().catch((e) => {
  console.error(e);
  toast("Kaya couldn't start: " + e.message, 8000);
});
