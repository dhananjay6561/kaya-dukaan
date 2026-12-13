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
    if (err.code === "not_your_shop" && S.me) lostShop();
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

// Older browsers (iOS before 14) have no Intl.RelativeTimeFormat, so those get plain lines from T.
const relFmt = {};
function ago(ts) {
  const d = (Date.now() - new Date(ts).getTime()) / 1000;
  if (d < 60) return t("justNow");
  const [n, unit] = d < 3600 ? [Math.floor(d / 60), "minute"] : d < 86400 ? [Math.floor(d / 3600), "hour"] : [Math.floor(d / 86400), "day"];
  if (!window.Intl || !Intl.RelativeTimeFormat) return unit === "day" && n === 1 ? t("yesterday") : t({ minute: "minAgo", hour: "hoursAgo", day: "daysAgo" }[unit], n);
  if (!relFmt[S.lang]) relFmt[S.lang] = new Intl.RelativeTimeFormat(S.lang, { numeric: "auto" });
  return relFmt[S.lang].format(-n, unit);
}
const shortDate = (ts) => new Date(ts).toLocaleDateString(S.lang, { day: "numeric", month: "short" });
const clock = (ts) => new Date(ts).toLocaleTimeString(S.lang, { hour: "numeric", minute: "2-digit" });

/* ---------- interface language ---------- */

const T = {
  "hi-IN": {
    mAddShop: "➕ नई दुकान जोड़ें", pickTitle: "कौन सी दुकान खोलें?", pickSub: "इस नंबर की सारी दुकानें। बाद में ऊपर दुकान के नाम पर दबाकर बदल सकते हैं।", roleOwner: "मालिक", waOpen: "WhatsApp पर खुली", shopOff: "बंद है", switchShop: "दुकान बदलें", addTitle: "नई दुकान जोड़ें", addSub: "बस दुकान का नाम लिखिए। भाषा और मालिक का नाम इसी दुकान से ले लेंगे।", addPh: "जैसे: बालाजी किराना", addGo: "दुकान बनाओ", addDone: "नई दुकान {n} बन गई। माइक दबाकर पहली एंट्री बोलिए, जैसे “रमेश ने 200 उधार लिया”।", nameEmpty: "दुकान का नाम लिखिए।", nameLong: "नाम 60 अक्षरों तक ही हो सकता है।", nameBad: "नाम में < > { } जैसे निशान या लिंक नहीं चलेंगे।", nameTaken: "इस नाम की दुकान पहले से है।", tooManyShops: "5 से ज़्यादा दुकानें नहीं जोड़ सकते।", addSlow: "बहुत बार कोशिश हुई। थोड़ी देर बाद फिर कीजिए।", shopGone: "अब आप उस दुकान में नहीं हैं। कोई दूसरी दुकान चुनिए।",
    lblCredit: "उधार लिखा", lblPaid: "जमा हुआ", baaki: "बाकी", reorderAt: "दोबारा ऑर्डर: {n} या कम पर", chipCredit: "उधार", chipPaid: "जमा", low: "कम", out: "खत्म", overdue: "14+ दिन", stockNote: "“आटा खत्म हो रहा है” बोलिए, काया ऑर्डर तैयार करेगी। आपके “हाँ” के बाद ही जाएगा।", ledgerNote: "हर एंट्री के साथ उसकी आवाज़ और शब्द सेव हैं। सुनने के लिए ▶ दबाइए।", reminders: "रिमाइंडर", orders: "ऑर्डर", summaryBtn: "आज का हिसाब", orderDraft: "ऑर्डर तैयार · आपके “हाँ” का इंतज़ार", tapCustomer: "ग्राहक पर टैप करें, उनकी एंट्री दिखेंगी", unpaid: "{n} लोगों ने 14+ दिन से नहीं चुकाया", clear: "साफ़", advance: "एडवांस",
    emptyBig: "माइक दबाइए और बोलिए।", emptySetup: "दुकान सेट करने के लिए “नमस्ते” बोलिए।", emptyText: "काया खाता लिखती है, हर रकम पढ़कर सुनाती है, और किसी और को कुछ भेजने से पहले पूछती है।",
    speakIn: "बोलने की भाषा", hold: "बोलने के लिए दबाए रखें", hint: "या स्पेस बार दबाए रखें", ideas: "क्या बोल सकते हैं?",
    writing: "काया लिख रही है…", moment: "एक पल", listening: "सुन रही हूँ…", sub: "वैसे ही बोलिए जैसे काउंटर पर हेल्पर से बोलते हैं।",
    tabKhata: "खाता", tabLedger: "लेजर", tabStock: "स्टॉक", total: "कुल बाकी", owe: "लोगों पर बाकी", today: "आज उधार", paid: "आज जमा",
    entries: "एंट्री", payments: "भुगतान", tapSend: "भेजने के लिए फिर दबाइए", switched: "अब हिंदी में बोलिए।", logoutAsk: "इस डिवाइस से लॉग आउट करें?\nदोबारा लॉगिन के लिए काया आपके WhatsApp पर OTP भेजेगी।", cancel: "रद्द करें", resetBtn: "पहले जैसा करें",
    more: "और", mSummary: "आज का हिसाब सुनिए", mNew: "नई दुकान (शुरू से सेट करके देखिए)", mReset: "डेमो दुकान पहले जैसी करें", mSignin: "WhatsApp से लॉगिन करें", mDevices: "लॉगिन वाले डिवाइस", mLogout: "लॉग आउट",
    resetAsk: "डेमो दुकान का खाता पहले जैसा कर दें?\nखाता शुरू वाली एंट्री पर लौट आएगा।", newShopMade: "नई दुकान बन गई। सेट करने के लिए “नमस्ते” बोलिए।",
    devApp: "काया ऐप", devBrowser: "ब्राउज़र", devThis: "यही वाला", devHelper: "हेल्पर", devAppKind: "ऐप", devWeb: "वेबसाइट", lastUsed: "आखिरी बार {n}", devSignOut: "इसे लॉग आउट करें", devNone: "कोई डिवाइस लॉगिन नहीं है।", devEnded: "उस डिवाइस से लॉग आउट हो गया।", close: "बंद करें", justNow: "अभी",
    mWaChat: "WhatsApp पर काया से बात करें", waChatSub: "बटन दबाइए: WhatsApp में मैसेज लिखा मिलेगा, बस Send दबाइए। जिस WhatsApp से भेजेंगे, काया उसी पर आपसे बात करेगी: ये नंबर हो या कोई दूसरा, जैसे WhatsApp Business।", waScan: "लैपटॉप पर हैं? फ़ोन से ये QR स्कैन कीजिए।", shopWa: "दुकान वाला WhatsApp: …{n}", waUnlink: "हटाइए", waUnlinkAsk: "ये WhatsApp दुकान से हटा दें? फिर काया लॉगिन वाले नंबर पर बात करेगी।", waUnlinked: "WhatsApp हटा दिया।",
    minAgo: "{n} मिनट पहले", hoursAgo: "{n} घंटे पहले", yesterday: "कल", daysAgo: "{n} दिन पहले",
    shop: "दुकान", demo: "डेमो", newShop: "नई दुकान", shopUnset: "नई दुकान (सेट नहीं हुई)", notSetUp: "अभी सेट नहीं हुई। शुरू करने के लिए “नमस्ते” बोलिए।", paused: "रुकी हुई है। फिर चलाने के लिए “चालू करो” बोलिए।",
    fullVoice: "पूरी आवाज़", noKey: "बिना key के", waLinked: "WhatsApp जुड़ा है", waNotLinked: "WhatsApp नहीं जुड़ा", lSpeech: "सुनना", lUnderstand: "समझना", lVoice: "जवाब की आवाज़",
    vBrowserSpeech: "ब्राउज़र से", vChecks: "Groq LLM + जाँच", vParser: "काया का अपना", vBrowserVoice: "ब्राउज़र की आवाज़", vOff: "बंद", vLinked: "जुड़ा है", vWaiting: "जोड़ने का इंतज़ार", vConnecting: "जुड़ रहा है",
    keysAll: "सारी keys लगी हैं।", keysNone: "बिना keys के भी सब चलता है। Whisper, LLM और असली जैसी आवाज़ के लिए .env में GROQ_API_KEY और ELEVENLABS_API_KEY डालिए।",
    waLink: "WhatsApp जोड़िए", waLinkWhy: "ताकि दुकानदार बस वॉइस नोट भेजें", showQR: "QR दिखाइए →",
    talk: "काया से बात करें", langs: "बोलने की भाषा", typeInstead: "लिखकर भेजिए", send: "भेजें", typeHint: "रमेश भैया ने 260 उधार लिया", speaking: "बोल रहे हैं…", letGo: "बोलिए… छोड़ते ही भेज दूँगी।",
    loadFail: "खाता नहीं खुल पाया: ", waLinkedToast: "WhatsApp जुड़ गया। इस नंबर पर वॉइस नोट भेजिए: +", noSR: "इस ब्राउज़र में आवाज़ पहचानने की सुविधा नहीं है। Chrome या Edge खोलिए, GROQ_API_KEY लगाइए, या नीचे लिखकर भेजिए।",
    micDenied: "काया से बात करने के लिए माइक की इजाज़त दीजिए।", holdLonger: "बोलते समय माइक दबाए रखिए, फिर छोड़िए।", noAudio: "आवाज़ रिकॉर्ड नहीं हुई। माइक देखिए।", startFail: "काया शुरू नहीं हो पाई: ",
    noCustomers: "अभी कोई ग्राहक नहीं। “रमेश ने 200 उधार लिया” बोलिए, काया खाता खोल देगी।", remindersOff: "रिमाइंडर बंद", remindersOn: "रिमाइंडर चालू", noRecent: "हाल की कोई एंट्री नहीं।", nothingYet: "अभी कुछ नहीं लिखा।",
    undone: "हटाया गया", undoneLbl: "हटा दिया", playOriginal: "असली वॉइस नोट सुनिए", sentWa: "WhatsApp पर भेजा", sent: "भेजा", ready: "तैयार", confirmed: "पक्का", cancelled: "रद्द", awaitedTitle: "माल आना बाकी", goodsCame: "आ गया", goodsDrop: "हटाओ", goodsAwaited: "माल pending", goodsReceived: "माल आ गया", goodsDropped: "माल नहीं आएगा", expired: "पुराना हो गया", readySend: "भेजने को तैयार",
    ideasFoot: "कोई लाइन दबाकर भेजिए, या माइक दबाकर अपने शब्दों में बोलिए।", summary9: "रात 9 बजे का हिसाब", playSaid: "जो बोला गया वो सुनिए", hearAgain: "फिर से सुनिए", kaya: "काया",
    kindCustomer: "ग्राहक", kindDistributor: "डिस्ट्रीब्यूटर", sumCredit: "उधार दिया", sumPaid: "वापस आए", heard: "सुना (सेव नहीं हुआ)",
    waOff: "अभी WhatsApp बंद है।", waOffText: "दुकानदार को यह पेज खोलने की ज़रूरत ही नहीं: वो काया के WhatsApp नंबर पर वॉइस नोट भेजते हैं और जवाब भी वॉइस नोट में आता है। यहाँ खाता अपने आप बदलता रहता है।",
    waOnHow: "चालू करने के लिए <code>.env</code> में <code>WHATSAPP_ENABLED=true</code> लिखिए, सर्वर फिर से चलाइए, और इसी टैब से नंबर जोड़िए।",
    waLinkedTo: "जुड़ा है: +", waLinkedText: "इस नंबर पर वॉइस नोट भेजिए और यहाँ खाता बदलते देखिए। काया लिखकर भी जवाब देती है और बोलकर भी।",
    qrAlt: "WhatsApp जोड़ने का QR कोड", qrTitle: "काया को किसी WhatsApp नंबर से जोड़िए", qrHow: "उस फ़ोन पर: WhatsApp → Settings → Linked devices → Link a device, फिर स्कैन कीजिए।",
    pairPh: "या नंबर से जोड़िए: 91XXXXXXXXXX", getCode: "कोड लीजिए", pairHow: "Linked devices → Link a device → Link with phone number instead, फिर यह कोड डालिए।",
    qrExpired: "जोड़ने का कोड पुराना हो गया।", qrFresh: "फ़ोन तैयार हो तो नया शुरू कीजिए।", newQR: "नया QR कोड दिखाइए",
    waAdminOnly: "काया का WhatsApp अभी जुड़ा नहीं है।", waAdminOnlyText: "इसे काया के एडमिन जोड़ते हैं। यहाँ खाता चलता रहेगा।",
  },
  "en-IN": {
    mAddShop: "➕ Add a new shop", pickTitle: "Which shop?", pickSub: "All the shops of this number. You can switch later by tapping the shop name at the top.", roleOwner: "Owner", waOpen: "Open on WhatsApp", shopOff: "Switched off", switchShop: "Switch shop", addTitle: "Add a new shop", addSub: "Just type the shop's name. The language and owner's name come from this shop.", addPh: "e.g. Balaji Kirana", addGo: "Create shop", addDone: "{n} is ready. Hold the mic and say a first entry, like “Ramesh ne 200 udhaar liya”.", nameEmpty: "Type the shop's name.", nameLong: "The name can be at most 60 letters.", nameBad: "The name can't have symbols like < > { } or a link.", nameTaken: "You already have a shop with this name.", tooManyShops: "You can't add more than 5 shops.", addSlow: "Too many tries. Please try again in a while.", shopGone: "You're no longer in that shop. Pick another one.",
    lblCredit: "Credit written", lblPaid: "Payment", baaki: "due", reorderAt: "reorder at {n} or less", chipCredit: "credit", chipPaid: "paid", low: "low", out: "out", overdue: "14+ days", stockNote: "Say “atta is running out” and Kaya drafts the order. It goes out only after your “yes”.", ledgerNote: "Every entry keeps the words and the voice note it came from. Tap ▶ to hear it.", reminders: "Reminders", orders: "Orders", summaryBtn: "Today’s summary", orderDraft: "Order draft · waiting for your “yes”", tapCustomer: "tap a customer for their entries", unpaid: "{n} unpaid for 14+ days", clear: "clear", advance: "advance",
    emptyBig: "Hold the mic and speak.", emptySetup: "Say “namaste” to set up the shop.", emptyText: "Kaya writes the khata, reads every amount back, and asks before anything goes to another person.",
    speakIn: "You speak", hold: "Hold to speak", hint: "or hold the space bar", ideas: "What can I say?",
    writing: "Kaya is writing…", moment: "one moment", listening: "Listening…", sub: "Speak the way you'd tell a helper at the counter.",
    tabKhata: "Khata", tabLedger: "Ledger", tabStock: "Stock", total: "Total due", owe: "customers owe", today: "Credit today", paid: "Paid today",
    entries: "entries", payments: "payments", tapSend: "Tap again to send", switched: "Switched to English.", logoutAsk: "Log out of Kaya on this device?\nTo sign in again, Kaya will send an OTP to your WhatsApp.", cancel: "Cancel", resetBtn: "Reset",
    more: "More", mSummary: "Play today's summary", mNew: "New shop (try onboarding)", mReset: "Reset demo shop", mSignin: "Sign in with WhatsApp", mDevices: "Signed-in devices", mLogout: "Log out",
    resetAsk: "Reset the demo shop?\nIts khata goes back to the starting entries.", newShopMade: "New shop created. Say “namaste” to set it up.",
    devApp: "Kaya app", devBrowser: "Browser", devThis: "this one", devHelper: "Helper", devAppKind: "App", devWeb: "Website", lastUsed: "last used {n}", devSignOut: "Sign out this device", devNone: "No devices signed in.", devEnded: "Signed out of that device.", close: "Close", justNow: "just now",
    mWaChat: "Chat with Kaya on WhatsApp", waChatSub: "Tap the button: WhatsApp opens with the message ready. Just press Send. Kaya chats with you on whichever WhatsApp sends it: this number or another one, like WhatsApp Business.", waScan: "On a laptop? Scan this with your phone.", shopWa: "Shop WhatsApp: …{n}", waUnlink: "Unlink", waUnlinkAsk: "Unlink this WhatsApp from the shop? Kaya will then chat on your sign-in number.", waUnlinked: "WhatsApp unlinked.",
    minAgo: "{n} min ago", hoursAgo: "{n} h ago", yesterday: "yesterday", daysAgo: "{n} days ago",
    shop: "Shop", demo: "demo", newShop: "New shop", shopUnset: "New shop (not set up)", notSetUp: "Not set up yet. Say “namaste” to begin.", paused: "Paused. Say “chalu karo” to resume.",
    fullVoice: "Full voice", noKey: "No-key mode", waLinked: "WhatsApp linked", waNotLinked: "WhatsApp not linked", lSpeech: "Speech", lUnderstand: "Understanding", lVoice: "Reply voice",
    vBrowserSpeech: "Browser speech", vChecks: "Groq LLM + checks", vParser: "Built-in parser", vBrowserVoice: "Browser voice", vOff: "Off", vLinked: "Linked", vWaiting: "Waiting to link", vConnecting: "Connecting",
    keysAll: "All keys set.", keysNone: "Everything works without keys. Add GROQ_API_KEY and ELEVENLABS_API_KEY in .env for Whisper, the LLM and a natural voice.",
    waLink: "Link WhatsApp", waLinkWhy: "so owners can just send voice notes", showQR: "Show QR →",
    talk: "Talk to Kaya", langs: "Language you speak", typeInstead: "Type instead", send: "Send", typeHint: "Ramesh bhaiya took 260 on credit", speaking: "Speaking…", letGo: "Speak… I'll send it as soon as you let go.",
    loadFail: "Couldn't load the khata: ", waLinkedToast: "WhatsApp linked. Send a voice note to +", noSR: "This browser has no built-in speech recognition. Use Chrome or Edge, set GROQ_API_KEY, or type below.",
    micDenied: "Microphone permission is needed to speak to Kaya.", holdLonger: "Hold the mic while you speak, then let go.", noAudio: "No audio was recorded. Check the microphone.", startFail: "Kaya couldn't start: ",
    noCustomers: "No customers yet. Say “Ramesh ne 200 udhaar liya” and Kaya opens the khata.", remindersOff: "reminders off", remindersOn: "reminders on", noRecent: "No recent entries.", nothingYet: "Nothing written yet.",
    undone: "undone", undoneLbl: "Undone", playOriginal: "Play the original voice note", sentWa: "sent on WhatsApp", sent: "sent", ready: "ready", confirmed: "confirmed", cancelled: "cancelled", awaitedTitle: "Goods on the way", goodsCame: "Came", goodsDrop: "Remove", goodsAwaited: "goods pending", goodsReceived: "goods came", goodsDropped: "not coming", expired: "expired", readySend: "ready to send",
    ideasFoot: "Tap a line to send it, or hold the mic and say it in your own words.", summary9: "9 pm summary", playSaid: "Play what was said", hearAgain: "Hear it again", kaya: "Kaya",
    kindCustomer: "customer", kindDistributor: "distributor", sumCredit: "Credit given", sumPaid: "Paid back", heard: "Heard (not saved)",
    waOff: "WhatsApp is off in this run.", waOffText: "Owners don't need this page at all: they send voice notes to Kaya's WhatsApp number and get a voice note back. The khata here updates live.",
    waOnHow: "To turn it on, set <code>WHATSAPP_ENABLED=true</code> in <code>.env</code>, restart, and link a number from this tab.",
    waLinkedTo: "Linked to +", waLinkedText: "Send a voice note to this number and watch the khata update here. Kaya answers with the transcript and a spoken reply.",
    qrAlt: "WhatsApp link QR code", qrTitle: "Link Kaya to a WhatsApp number", qrHow: "On that phone: WhatsApp → Settings → Linked devices → Link a device, then scan.",
    pairPh: "Or link by number: 91XXXXXXXXXX", getCode: "Get code", pairHow: "Linked devices → Link a device → Link with phone number instead, then enter this code.",
    qrExpired: "The link code expired.", qrFresh: "Start a fresh one when the phone is ready.", newQR: "Show a new QR code",
    waAdminOnly: "Kaya's WhatsApp is not linked right now.", waAdminOnlyText: "The Kaya admin links it. The khata here keeps working.",
  },
  "kn-IN": {
    mAddShop: "➕ ಹೊಸ ಅಂಗಡಿ ಸೇರಿಸಿ", pickTitle: "ಯಾವ ಅಂಗಡಿ ತೆರೆಯಬೇಕು?", pickSub: "ಈ ನಂಬರ್‌ನ ಎಲ್ಲಾ ಅಂಗಡಿಗಳು. ನಂತರ ಮೇಲಿನ ಅಂಗಡಿ ಹೆಸರನ್ನು ಒತ್ತಿ ಬದಲಾಯಿಸಬಹುದು.", roleOwner: "ಮಾಲೀಕರು", waOpen: "WhatsApp ನಲ್ಲಿ ತೆರೆದಿದೆ", shopOff: "ಸ್ಥಗಿತವಾಗಿದೆ", switchShop: "ಅಂಗಡಿ ಬದಲಿಸಿ", addTitle: "ಹೊಸ ಅಂಗಡಿ ಸೇರಿಸಿ", addSub: "ಅಂಗಡಿಯ ಹೆಸರನ್ನು ಮಾತ್ರ ಬರೆಯಿರಿ. ಭಾಷೆ ಮತ್ತು ಮಾಲೀಕರ ಹೆಸರು ಈ ಅಂಗಡಿಯಿಂದಲೇ ಬರುತ್ತದೆ.", addPh: "ಉದಾ: ಬಾಲಾಜಿ ಕಿರಾಣಿ", addGo: "ಅಂಗಡಿ ಮಾಡಿ", addDone: "{n} ಸಿದ್ಧವಾಗಿದೆ. ಮೈಕ್ ಒತ್ತಿ ಮೊದಲ ನಮೂದು ಹೇಳಿ, ಉದಾ “ರಮೇಶ್ 200 ಸಾಲ ತೆಗೆದುಕೊಂಡರು”.", nameEmpty: "ಅಂಗಡಿಯ ಹೆಸರು ಬರೆಯಿರಿ.", nameLong: "ಹೆಸರು 60 ಅಕ್ಷರಗಳವರೆಗೆ ಮಾತ್ರ ಇರಬಹುದು.", nameBad: "ಹೆಸರಿನಲ್ಲಿ < > { } ನಂತಹ ಚಿಹ್ನೆಗಳು ಅಥವಾ ಲಿಂಕ್ ಇರಬಾರದು.", nameTaken: "ಈ ಹೆಸರಿನ ಅಂಗಡಿ ಈಗಾಗಲೇ ಇದೆ.", tooManyShops: "5 ಕ್ಕಿಂತ ಹೆಚ್ಚು ಅಂಗಡಿಗಳನ್ನು ಸೇರಿಸಲಾಗುವುದಿಲ್ಲ.", addSlow: "ತುಂಬಾ ಪ್ರಯತ್ನಗಳಾಗಿವೆ. ಸ್ವಲ್ಪ ಸಮಯದ ನಂತರ ಮತ್ತೆ ಪ್ರಯತ್ನಿಸಿ.", shopGone: "ನೀವು ಈಗ ಆ ಅಂಗಡಿಯಲ್ಲಿ ಇಲ್ಲ. ಬೇರೆ ಅಂಗಡಿ ಆರಿಸಿ.",
    lblCredit: "ಸಾಲ ಬರೆಯಲಾಗಿದೆ", lblPaid: "ಜಮಾ", baaki: "ಬಾಕಿ", reorderAt: "{n} ಅಥವಾ ಕಡಿಮೆ ಆದಾಗ ಮರು ಆರ್ಡರ್", chipCredit: "ಸಾಲ", chipPaid: "ಜಮಾ", low: "ಕಡಿಮೆ", out: "ಖಾಲಿ", overdue: "14+ ದಿನ", stockNote: "ಸ್ಟಾಕ್ ಖಾಲಿಯಾಗುತ್ತಿದೆ ಎಂದು ಹೇಳಿ, ಕಾಯಾ ಆರ್ಡರ್ ಸಿದ್ಧಪಡಿಸುತ್ತಾಳೆ. ನಿಮ್ಮ ಒಪ್ಪಿಗೆಯ ನಂತರವೇ ಹೋಗುತ್ತದೆ.", ledgerNote: "ಪ್ರತಿ ನಮೂದು ತನ್ನ ಧ್ವನಿಯನ್ನು ಇಟ್ಟುಕೊಳ್ಳುತ್ತದೆ. ಕೇಳಲು ▶ ಒತ್ತಿ.", reminders: "ನೆನಪಿನ ಸಂದೇಶಗಳು", orders: "ಆರ್ಡರ್\u200cಗಳು", summaryBtn: "ಇಂದಿನ ಲೆಕ್ಕ", orderDraft: "ಆರ್ಡರ್ ಸಿದ್ಧ · ನಿಮ್ಮ ಒಪ್ಪಿಗೆಗಾಗಿ", tapCustomer: "ನಮೂದುಗಳಿಗಾಗಿ ಗ್ರಾಹಕರ ಮೇಲೆ ಒತ್ತಿ", unpaid: "{n} ಜನ 14+ ದಿನಗಳಿಂದ ಪಾವತಿಸಿಲ್ಲ", clear: "ಚುಕ್ತಾ", advance: "ಮುಂಗಡ",
    emptyBig: "ಮೈಕ್ ಒತ್ತಿ ಮಾತನಾಡಿ.", emptySetup: "ಅಂಗಡಿ ಹೊಂದಿಸಲು “ನಮಸ್ತೆ” ಹೇಳಿ.", emptyText: "ಕಾಯಾ ಖಾತೆ ಬರೆಯುತ್ತಾಳೆ, ಪ್ರತಿ ಮೊತ್ತವನ್ನು ಓದಿ ಹೇಳುತ್ತಾಳೆ, ಮತ್ತು ಬೇರೆಯವರಿಗೆ ಏನನ್ನಾದರೂ ಕಳುಹಿಸುವ ಮೊದಲು ಕೇಳುತ್ತಾಳೆ.",
    speakIn: "ಮಾತನಾಡುವ ಭಾಷೆ", hold: "ಮಾತನಾಡಲು ಒತ್ತಿ ಹಿಡಿಯಿರಿ", hint: "ಅಥವಾ ಸ್ಪೇಸ್ ಬಾರ್ ಒತ್ತಿ ಹಿಡಿಯಿರಿ", ideas: "ಏನು ಹೇಳಬಹುದು?",
    writing: "ಕಾಯಾ ಬರೆಯುತ್ತಿದ್ದಾಳೆ…", moment: "ಒಂದು ಕ್ಷಣ", listening: "ಕೇಳುತ್ತಿದ್ದೇನೆ…", sub: "ಅಂಗಡಿ ಸಹಾಯಕನಿಗೆ ಹೇಳುವಂತೆ ಮಾತನಾಡಿ.",
    tabKhata: "ಖಾತೆ", tabLedger: "ಲೆಡ್ಜರ್", tabStock: "ಸ್ಟಾಕ್", total: "ಒಟ್ಟು ಬಾಕಿ", owe: "ಗ್ರಾಹಕರು", today: "ಇಂದಿನ ಸಾಲ", paid: "ಇಂದಿನ ಜಮಾ",
    entries: "ನಮೂದುಗಳು", payments: "ಪಾವತಿಗಳು", tapSend: "ಕಳುಹಿಸಲು ಮತ್ತೆ ಒತ್ತಿ", switched: "ಈಗ ಕನ್ನಡದಲ್ಲಿ ಮಾತನಾಡಿ.", logoutAsk: "ಈ ಸಾಧನದಿಂದ ಲಾಗ್ ಔಟ್ ಮಾಡಬೇಕೆ?\nಮತ್ತೆ ಲಾಗಿನ್ ಆಗಲು ಕಾಯಾ ನಿಮ್ಮ WhatsApp ಗೆ OTP ಕಳುಹಿಸುತ್ತಾಳೆ.", cancel: "ರದ್ದುಮಾಡಿ", resetBtn: "ಮೊದಲಿನಂತೆ ಮಾಡಿ",
    more: "ಇನ್ನಷ್ಟು", mSummary: "ಇವತ್ತಿನ ಲೆಕ್ಕ ಕೇಳಿ", mNew: "ಹೊಸ ಅಂಗಡಿ (ಮೊದಲಿಂದ ಹೊಂದಿಸಿ ನೋಡಿ)", mReset: "ಡೆಮೊ ಅಂಗಡಿಯನ್ನು ಮೊದಲಿನಂತೆ ಮಾಡಿ", mSignin: "WhatsApp ಮೂಲಕ ಲಾಗಿನ್ ಆಗಿ", mDevices: "ಲಾಗಿನ್ ಆಗಿರುವ ಸಾಧನಗಳು", mLogout: "ಲಾಗ್ ಔಟ್",
    resetAsk: "ಡೆಮೊ ಅಂಗಡಿಯ ಖಾತೆಯನ್ನು ಮೊದಲಿನಂತೆ ಮಾಡಬೇಕೆ?\nಖಾತೆ ಮೊದಲಿನ ನಮೂದುಗಳಿಗೆ ಮರಳುತ್ತದೆ.", newShopMade: "ಹೊಸ ಅಂಗಡಿ ಆಯಿತು. ಹೊಂದಿಸಲು “ನಮಸ್ತೆ” ಹೇಳಿ.",
    devApp: "ಕಾಯಾ ಆ್ಯಪ್", devBrowser: "ಬ್ರೌಸರ್", devThis: "ಇದೇ", devHelper: "ಸಹಾಯಕ", devAppKind: "ಆ್ಯಪ್", devWeb: "ವೆಬ್\u200cಸೈಟ್", lastUsed: "ಕೊನೆಯ ಬಳಕೆ {n}", devSignOut: "ಇದನ್ನು ಲಾಗ್ ಔಟ್ ಮಾಡಿ", devNone: "ಯಾವ ಸಾಧನವೂ ಲಾಗಿನ್ ಆಗಿಲ್ಲ.", devEnded: "ಆ ಸಾಧನದಿಂದ ಲಾಗ್ ಔಟ್ ಆಯಿತು.", close: "ಮುಚ್ಚಿ", justNow: "ಈಗಷ್ಟೇ",
    mWaChat: "WhatsApp ನಲ್ಲಿ ಕಾಯಾ ಜೊತೆ ಮಾತಾಡಿ", waChatSub: "ಬಟನ್ ಒತ್ತಿ: WhatsApp ತೆರೆದು ಮೆಸೇಜ್ ಸಿದ್ಧವಾಗಿರುತ್ತದೆ, Send ಒತ್ತಿ. ಯಾವ WhatsApp ನಿಂದ ಕಳುಹಿಸುತ್ತೀರೋ ಕಾಯಾ ಅದರಲ್ಲೇ ಮಾತಾಡುತ್ತಾಳೆ: ಈ ನಂಬರ್ ಅಥವಾ WhatsApp Business ನಂತಹ ಬೇರೆ ನಂಬರ್.", waScan: "ಲ್ಯಾಪ್‌ಟಾಪ್‌ನಲ್ಲಿದ್ದೀರಾ? ಫೋನ್‌ನಿಂದ ಈ QR ಸ್ಕ್ಯಾನ್ ಮಾಡಿ.", shopWa: "ಅಂಗಡಿಯ WhatsApp: …{n}", waUnlink: "ತೆಗೆದುಹಾಕಿ", waUnlinkAsk: "ಈ WhatsApp ಅನ್ನು ಅಂಗಡಿಯಿಂದ ತೆಗೆಯಬೇಕೆ? ಆಮೇಲೆ ಕಾಯಾ ಲಾಗಿನ್ ನಂಬರ್‌ನಲ್ಲಿ ಮಾತಾಡುತ್ತಾಳೆ.", waUnlinked: "WhatsApp ತೆಗೆದುಹಾಕಲಾಗಿದೆ.",
    minAgo: "{n} ನಿಮಿಷಗಳ ಹಿಂದೆ", hoursAgo: "{n} ಗಂಟೆಗಳ ಹಿಂದೆ", yesterday: "ನಿನ್ನೆ", daysAgo: "{n} ದಿನಗಳ ಹಿಂದೆ",
    shop: "ಅಂಗಡಿ", demo: "ಡೆಮೊ", newShop: "ಹೊಸ ಅಂಗಡಿ", shopUnset: "ಹೊಸ ಅಂಗಡಿ (ಹೊಂದಿಸಿಲ್ಲ)", notSetUp: "ಇನ್ನೂ ಹೊಂದಿಸಿಲ್ಲ. ಶುರು ಮಾಡಲು “ನಮಸ್ತೆ” ಹೇಳಿ.", paused: "ನಿಲ್ಲಿಸಲಾಗಿದೆ. ಮತ್ತೆ ಶುರು ಮಾಡಲು “chalu karo” ಹೇಳಿ.",
    fullVoice: "ಪೂರ್ಣ ಧ್ವನಿ", noKey: "ಕೀ ಇಲ್ಲದೆ", waLinked: "WhatsApp ಜೋಡಣೆ ಆಗಿದೆ", waNotLinked: "WhatsApp ಜೋಡಣೆ ಆಗಿಲ್ಲ", lSpeech: "ಕೇಳುವುದು", lUnderstand: "ಅರ್ಥ ಮಾಡುವುದು", lVoice: "ಉತ್ತರದ ಧ್ವನಿ",
    vBrowserSpeech: "ಬ್ರೌಸರ್\u200cನಿಂದ", vChecks: "Groq LLM + ಪರಿಶೀಲನೆ", vParser: "ಕಾಯಾದ ಸ್ವಂತ", vBrowserVoice: "ಬ್ರೌಸರ್ ಧ್ವನಿ", vOff: "ಆಫ್", vLinked: "ಜೋಡಣೆ ಆಗಿದೆ", vWaiting: "ಜೋಡಣೆಗೆ ಕಾಯುತ್ತಿದೆ", vConnecting: "ಸಂಪರ್ಕವಾಗುತ್ತಿದೆ",
    keysAll: "ಎಲ್ಲಾ ಕೀಗಳು ಹಾಕಲಾಗಿದೆ.", keysNone: "ಕೀ ಇಲ್ಲದೆಯೂ ಎಲ್ಲವೂ ಕೆಲಸ ಮಾಡುತ್ತದೆ. Whisper, LLM ಮತ್ತು ಸಹಜ ಧ್ವನಿಗಾಗಿ .env ನಲ್ಲಿ GROQ_API_KEY ಮತ್ತು ELEVENLABS_API_KEY ಹಾಕಿ.",
    waLink: "WhatsApp ಜೋಡಿಸಿ", waLinkWhy: "ಮಾಲೀಕರು ಸುಮ್ಮನೆ ವಾಯ್ಸ್ ನೋಟ್ ಕಳುಹಿಸಲಿ", showQR: "QR ತೋರಿಸಿ →",
    talk: "ಕಾಯಾ ಜೊತೆ ಮಾತನಾಡಿ", langs: "ಮಾತನಾಡುವ ಭಾಷೆ", typeInstead: "ಟೈಪ್ ಮಾಡಿ", send: "ಕಳುಹಿಸಿ", typeHint: "ರಮೇಶ್ ಭಯ್ಯ 260 ರೂಪಾಯಿ ಸಾಲ ತಗೊಂಡ್ರು", speaking: "ಮಾತನಾಡುತ್ತಿದ್ದೀರಿ…", letGo: "ಮಾತನಾಡಿ… ಬಿಟ್ಟ ತಕ್ಷಣ ಕಳುಹಿಸುತ್ತೇನೆ.",
    loadFail: "ಖಾತೆ ತೆರೆಯಲಾಗಲಿಲ್ಲ: ", waLinkedToast: "WhatsApp ಜೋಡಣೆ ಆಯಿತು. ಈ ನಂಬರ್\u200cಗೆ ವಾಯ್ಸ್ ನೋಟ್ ಕಳುಹಿಸಿ: +", noSR: "ಈ ಬ್ರೌಸರ್\u200cನಲ್ಲಿ ಮಾತು ಗುರುತಿಸುವ ಸೌಲಭ್ಯ ಇಲ್ಲ. Chrome ಅಥವಾ Edge ಬಳಸಿ, GROQ_API_KEY ಹಾಕಿ, ಅಥವಾ ಕೆಳಗೆ ಟೈಪ್ ಮಾಡಿ.",
    micDenied: "ಕಾಯಾ ಜೊತೆ ಮಾತನಾಡಲು ಮೈಕ್ ಅನುಮತಿ ಕೊಡಿ.", holdLonger: "ಮಾತನಾಡುವಾಗ ಮೈಕ್ ಒತ್ತಿ ಹಿಡಿಯಿರಿ, ನಂತರ ಬಿಡಿ.", noAudio: "ಧ್ವನಿ ರೆಕಾರ್ಡ್ ಆಗಲಿಲ್ಲ. ಮೈಕ್ ನೋಡಿ.", startFail: "ಕಾಯಾ ಶುರುವಾಗಲಿಲ್ಲ: ",
    noCustomers: "ಇನ್ನೂ ಗ್ರಾಹಕರಿಲ್ಲ. “ರಮೇಶ್ 200 ಸಾಲ ತಗೊಂಡ್ರು” ಎಂದು ಹೇಳಿ, ಕಾಯಾ ಖಾತೆ ತೆರೆಯುತ್ತಾಳೆ.", remindersOff: "ನೆನಪಿಸುವುದು ಆಫ್", remindersOn: "ನೆನಪಿಸುವುದು ಆನ್", noRecent: "ಇತ್ತೀಚಿನ ನಮೂದುಗಳಿಲ್ಲ.", nothingYet: "ಇನ್ನೂ ಏನೂ ಬರೆದಿಲ್ಲ.",
    undone: "ತೆಗೆದುಹಾಕಲಾಗಿದೆ", undoneLbl: "ತೆಗೆದುಹಾಕಲಾಗಿದೆ", playOriginal: "ಮೂಲ ವಾಯ್ಸ್ ನೋಟ್ ಕೇಳಿ", sentWa: "WhatsApp ನಲ್ಲಿ ಕಳುಹಿಸಲಾಗಿದೆ", sent: "ಕಳುಹಿಸಲಾಗಿದೆ", ready: "ಸಿದ್ಧ", confirmed: "ಖಚಿತ", cancelled: "ರದ್ದು", awaitedTitle: "ಬರಬೇಕಾದ ಸರಕು", goodsCame: "ಬಂತು", goodsDrop: "ತೆಗೆದುಹಾಕಿ", goodsAwaited: "ಸರಕು ಬಾಕಿ", goodsReceived: "ಸರಕು ಬಂತು", goodsDropped: "ಬರುವುದಿಲ್ಲ", expired: "ಅವಧಿ ಮುಗಿದಿದೆ", readySend: "ಕಳುಹಿಸಲು ಸಿದ್ಧ",
    ideasFoot: "ಕಳುಹಿಸಲು ಒಂದು ಸಾಲನ್ನು ಒತ್ತಿ, ಅಥವಾ ಮೈಕ್ ಒತ್ತಿ ನಿಮ್ಮದೇ ಮಾತಿನಲ್ಲಿ ಹೇಳಿ.", summary9: "ರಾತ್ರಿ 9ರ ಲೆಕ್ಕ", playSaid: "ಹೇಳಿದ್ದನ್ನು ಕೇಳಿ", hearAgain: "ಮತ್ತೆ ಕೇಳಿ", kaya: "ಕಾಯಾ",
    kindCustomer: "ಗ್ರಾಹಕ", kindDistributor: "ಡಿಸ್ಟ್ರಿಬ್ಯೂಟರ್", sumCredit: "ಕೊಟ್ಟ ಸಾಲ", sumPaid: "ವಾಪಸ್ ಬಂದದ್ದು", heard: "ಕೇಳಿದ್ದು (ಉಳಿಸಿಲ್ಲ)",
    waOff: "ಈಗ WhatsApp ಆಫ್ ಆಗಿದೆ.", waOffText: "ಮಾಲೀಕರಿಗೆ ಈ ಪುಟವೇ ಬೇಡ: ಅವರು ಕಾಯಾದ WhatsApp ನಂಬರ್\u200cಗೆ ವಾಯ್ಸ್ ನೋಟ್ ಕಳುಹಿಸುತ್ತಾರೆ, ಉತ್ತರವೂ ವಾಯ್ಸ್ ನೋಟ್\u200cನಲ್ಲೇ ಬರುತ್ತದೆ. ಇಲ್ಲಿ ಖಾತೆ ತಾನಾಗಿಯೇ ಬದಲಾಗುತ್ತದೆ.",
    waOnHow: "ಆನ್ ಮಾಡಲು <code>.env</code> ನಲ್ಲಿ <code>WHATSAPP_ENABLED=true</code> ಹಾಕಿ, ಮತ್ತೆ ಶುರು ಮಾಡಿ, ಮತ್ತು ಇದೇ ಟ್ಯಾಬ್\u200cನಿಂದ ನಂಬರ್ ಜೋಡಿಸಿ.",
    waLinkedTo: "ಜೋಡಣೆ ಆಗಿದೆ: +", waLinkedText: "ಈ ನಂಬರ್\u200cಗೆ ವಾಯ್ಸ್ ನೋಟ್ ಕಳುಹಿಸಿ, ಇಲ್ಲಿ ಖಾತೆ ಬದಲಾಗುವುದನ್ನು ನೋಡಿ. ಕಾಯಾ ಬರಹದಲ್ಲೂ ಮಾತಿನಲ್ಲೂ ಉತ್ತರಿಸುತ್ತಾಳೆ.",
    qrAlt: "WhatsApp ಜೋಡಿಸುವ QR ಕೋಡ್", qrTitle: "ಕಾಯಾವನ್ನು ಒಂದು WhatsApp ನಂಬರ್\u200cಗೆ ಜೋಡಿಸಿ", qrHow: "ಆ ಫೋನ್\u200cನಲ್ಲಿ: WhatsApp → Settings → Linked devices → Link a device, ನಂತರ ಸ್ಕ್ಯಾನ್ ಮಾಡಿ.",
    pairPh: "ಅಥವಾ ನಂಬರ್\u200cನಿಂದ ಜೋಡಿಸಿ: 91XXXXXXXXXX", getCode: "ಕೋಡ್ ಪಡೆಯಿರಿ", pairHow: "Linked devices → Link a device → Link with phone number instead, ನಂತರ ಈ ಕೋಡ್ ಹಾಕಿ.",
    qrExpired: "ಜೋಡಣೆ ಕೋಡ್\u200cನ ಅವಧಿ ಮುಗಿದಿದೆ.", qrFresh: "ಫೋನ್ ಸಿದ್ಧವಾದಾಗ ಹೊಸದನ್ನು ಶುರು ಮಾಡಿ.", newQR: "ಹೊಸ QR ಕೋಡ್ ತೋರಿಸಿ",
    langNote: "ಕನ್ನಡ ಮಾತು Chrome ನಲ್ಲಿ ಕೆಲಸ ಮಾಡುತ್ತದೆ. ಕನ್ನಡದಲ್ಲಿ ಉತ್ತರಕ್ಕೆ GROQ_API_KEY ಬೇಕು; ಅದಿಲ್ಲದೆ ಕಾಯಾ ಹಿಂದಿಯಲ್ಲಿ ಉತ್ತರಿಸುತ್ತಾಳೆ.",
    waAdminOnly: "ಕಾಯಾದ WhatsApp ಈಗ ಜೋಡಣೆ ಆಗಿಲ್ಲ.", waAdminOnlyText: "ಕಾಯಾ ಅಡ್ಮಿನ್ ಅದನ್ನು ಜೋಡಿಸುತ್ತಾರೆ. ಇಲ್ಲಿ ಖಾತೆ ಕೆಲಸ ಮಾಡುತ್ತಲೇ ಇರುತ್ತದೆ.",
  },
  "ta-IN": {
    mAddShop: "➕ புதிய கடையைச் சேர்", pickTitle: "எந்தக் கடையைத் திறக்க வேண்டும்?", pickSub: "இந்த எண்ணின் எல்லாக் கடைகளும். பிறகு மேலே உள்ள கடைப் பெயரை அழுத்தி மாற்றலாம்.", roleOwner: "உரிமையாளர்", waOpen: "WhatsApp-ல் திறந்துள்ளது", shopOff: "நிறுத்தப்பட்டுள்ளது", switchShop: "கடையை மாற்று", addTitle: "புதிய கடையைச் சேர்", addSub: "கடையின் பெயரை மட்டும் எழுதுங்கள். மொழியும் உரிமையாளர் பெயரும் இந்தக் கடையிலிருந்தே வரும்.", addPh: "எ.கா: பாலாஜி மளிகை", addGo: "கடையை உருவாக்கு", addDone: "{n} தயார். மைக்கை அழுத்தி முதல் பதிவைச் சொல்லுங்கள், எ.கா “ரமேஷ் 200 கடன் வாங்கினார்”.", nameEmpty: "கடையின் பெயரை எழுதுங்கள்.", nameLong: "பெயர் 60 எழுத்துகள் வரை மட்டுமே இருக்கலாம்.", nameBad: "பெயரில் < > { } போன்ற குறிகளோ இணைப்போ இருக்கக் கூடாது.", nameTaken: "இந்தப் பெயரில் ஏற்கனவே ஒரு கடை உள்ளது.", tooManyShops: "5-க்கு மேல் கடைகளைச் சேர்க்க முடியாது.", addSlow: "பல முறை முயன்றீர்கள். சிறிது நேரம் கழித்து மீண்டும் முயலுங்கள்.", shopGone: "நீங்கள் இப்போது அந்தக் கடையில் இல்லை. வேறு கடையைத் தேர்ந்தெடுங்கள்.",
    lblCredit: "கடன் எழுதப்பட்டது", lblPaid: "வரவு", baaki: "பாக்கி", reorderAt: "{n} அல்லது குறைவானால் மீண்டும் ஆர்டர்", chipCredit: "கடன்", chipPaid: "வரவு", low: "குறைவு", out: "காலி", overdue: "14+ நாள்", stockNote: "சரக்கு தீர்கிறது என்று சொல்லுங்கள், காயா ஆர்டர் தயாரிப்பாள். உங்கள் சம்மதத்திற்குப் பிறகே அனுப்பப்படும்.", ledgerNote: "ஒவ்வொரு பதிவும் அதன் குரலைச் சேமிக்கிறது. கேட்க ▶ அழுத்தவும்.", reminders: "நினைவூட்டல்கள்", orders: "ஆர்டர்கள்", summaryBtn: "இன்றைய கணக்கு", orderDraft: "ஆர்டர் தயார் · உங்கள் சம்மதத்திற்காக", tapCustomer: "பதிவுகளுக்கு வாடிக்கையாளரை அழுத்தவும்", unpaid: "{n} பேர் 14+ நாட்களாக செலுத்தவில்லை", clear: "தீர்ந்தது", advance: "முன்பணம்",
    emptyBig: "மைக்கை அழுத்திப் பேசுங்கள்.", emptySetup: "கடையை அமைக்க “நமஸ்தே” என்று சொல்லுங்கள்.", emptyText: "காயா கணக்கு எழுதுவாள், ஒவ்வொரு தொகையையும் படித்துச் சொல்வாள், வேறொருவருக்கு அனுப்பும் முன் கேட்பாள்.",
    speakIn: "பேசும் மொழி", hold: "பேச அழுத்திப் பிடிக்கவும்", hint: "அல்லது ஸ்பேஸ் பாரை அழுத்திப் பிடிக்கவும்", ideas: "என்ன சொல்லலாம்?",
    writing: "காயா எழுதுகிறாள்…", moment: "ஒரு நொடி", listening: "கேட்கிறேன்…", sub: "கடை உதவியாளரிடம் சொல்வது போல் பேசுங்கள்.",
    tabKhata: "கணக்கு", tabLedger: "லெட்ஜர்", tabStock: "சரக்கு", total: "மொத்த பாக்கி", owe: "வாடிக்கையாளர்கள்", today: "இன்றைய கடன்", paid: "இன்றைய வரவு",
    entries: "பதிவுகள்", payments: "வரவுகள்", tapSend: "அனுப்ப மீண்டும் அழுத்தவும்", switched: "இப்போது தமிழில் பேசுங்கள்.", logoutAsk: "இந்தச் சாதனத்திலிருந்து வெளியேறவா?\nமீண்டும் உள்நுழைய காயா உங்கள் WhatsApp-க்கு OTP அனுப்புவாள்.", cancel: "ரத்து செய்", resetBtn: "மீட்டமை",
    more: "மேலும்", mSummary: "இன்றைய கணக்கைக் கேளுங்கள்", mNew: "புதிய கடை (முதலிலிருந்து அமைத்துப் பாருங்கள்)", mReset: "டெமோ கடையை முதல் நிலைக்கு மாற்று", mSignin: "WhatsApp மூலம் உள்நுழையுங்கள்", mDevices: "உள்நுழைந்த சாதனங்கள்", mLogout: "வெளியேறு",
    resetAsk: "டெமோ கடையின் கணக்கை முதல் நிலைக்கு மாற்றவா?\nகணக்கு தொடக்கப் பதிவுகளுக்குத் திரும்பும்.", newShopMade: "புதிய கடை தயார். அமைக்க “நமஸ்தே” என்று சொல்லுங்கள்.",
    devApp: "காயா ஆப்", devBrowser: "பிரவுசர்", devThis: "இதுதான்", devHelper: "உதவியாளர்", devAppKind: "ஆப்", devWeb: "வெப்சைட்", lastUsed: "கடைசியாக {n}", devSignOut: "இதை வெளியேற்று", devNone: "எந்தச் சாதனமும் உள்நுழையவில்லை.", devEnded: "அந்தச் சாதனத்திலிருந்து வெளியேற்றப்பட்டது.", close: "மூடு", justNow: "இப்போதுதான்",
    mWaChat: "WhatsApp-ல் காயாவிடம் பேசுங்கள்", waChatSub: "பட்டனை அழுத்துங்கள்: செய்தி தயாராக WhatsApp திறக்கும், Send அழுத்துங்கள். எந்த WhatsApp-லிருந்து அனுப்புகிறீர்களோ அதிலேயே காயா பேசுவாள்: இந்த எண்ணோ, WhatsApp Business போன்ற வேறு எண்ணோ.", waScan: "லேப்டாப்பில் இருக்கிறீர்களா? போனில் இந்த QR-ஐ ஸ்கேன் செய்யுங்கள்.", shopWa: "கடையின் WhatsApp: …{n}", waUnlink: "நீக்கு", waUnlinkAsk: "இந்த WhatsApp-ஐ கடையிலிருந்து நீக்கவா? பிறகு காயா உள்நுழைவு எண்ணில் பேசுவாள்.", waUnlinked: "WhatsApp நீக்கப்பட்டது.",
    minAgo: "{n} நிமிடங்களுக்கு முன்", hoursAgo: "{n} மணிநேரம் முன்", yesterday: "நேற்று", daysAgo: "{n} நாட்களுக்கு முன்",
    shop: "கடை", demo: "டெமோ", newShop: "புதிய கடை", shopUnset: "புதிய கடை (அமைக்கவில்லை)", notSetUp: "இன்னும் அமைக்கவில்லை. தொடங்க “நமஸ்தே” என்று சொல்லுங்கள்.", paused: "நிறுத்தி வைக்கப்பட்டுள்ளது. மீண்டும் தொடங்க “chalu karo” என்று சொல்லுங்கள்.",
    fullVoice: "முழு குரல்", noKey: "கீ இல்லாமல்", waLinked: "WhatsApp இணைந்தது", waNotLinked: "WhatsApp இணைக்கவில்லை", lSpeech: "கேட்பது", lUnderstand: "புரிந்துகொள்வது", lVoice: "பதில் குரல்",
    vBrowserSpeech: "பிரவுசர் மூலம்", vChecks: "Groq LLM + சரிபார்ப்பு", vParser: "காயாவின் சொந்தம்", vBrowserVoice: "பிரவுசர் குரல்", vOff: "ஆஃப்", vLinked: "இணைந்தது", vWaiting: "இணைக்கக் காத்திருக்கிறது", vConnecting: "இணைகிறது",
    keysAll: "எல்லா கீகளும் உள்ளன.", keysNone: "கீ இல்லாமலும் எல்லாம் வேலை செய்யும். Whisper, LLM மற்றும் இயல்பான குரலுக்கு .env-ல் GROQ_API_KEY, ELEVENLABS_API_KEY சேர்க்கவும்.",
    waLink: "WhatsApp இணைக்கவும்", waLinkWhy: "கடைக்காரர்கள் வாய்ஸ் நோட் மட்டும் அனுப்பலாம்", showQR: "QR காட்டு →",
    talk: "காயாவுடன் பேசுங்கள்", langs: "பேசும் மொழி", typeInstead: "டைப் செய்யுங்கள்", send: "அனுப்பு", typeHint: "ரமேஷ் பையா 260 ரூபாய் கடன் வாங்கினார்", speaking: "பேசுகிறீர்கள்…", letGo: "பேசுங்கள்… விட்டவுடன் அனுப்புகிறேன்.",
    loadFail: "கணக்கைத் திறக்க முடியவில்லை: ", waLinkedToast: "WhatsApp இணைந்தது. இந்த எண்ணுக்கு வாய்ஸ் நோட் அனுப்புங்கள்: +", noSR: "இந்த பிரவுசரில் பேச்சை அறியும் வசதி இல்லை. Chrome அல்லது Edge பயன்படுத்தவும், GROQ_API_KEY சேர்க்கவும், அல்லது கீழே டைப் செய்யவும்.",
    micDenied: "காயாவுடன் பேச மைக் அனுமதி தேவை.", holdLonger: "பேசும்போது மைக்கை அழுத்திப் பிடித்து, பிறகு விடுங்கள்.", noAudio: "குரல் பதிவாகவில்லை. மைக்கைச் சரிபாருங்கள்.", startFail: "காயா தொடங்கவில்லை: ",
    noCustomers: "இன்னும் வாடிக்கையாளர்கள் இல்லை. “ரமேஷ் 200 கடன் வாங்கினார்” என்று சொல்லுங்கள், காயா கணக்கைத் திறப்பாள்.", remindersOff: "நினைவூட்டல் ஆஃப்", remindersOn: "நினைவூட்டல் ஆன்", noRecent: "சமீபத்திய பதிவுகள் இல்லை.", nothingYet: "இன்னும் எதுவும் எழுதவில்லை.",
    undone: "நீக்கப்பட்டது", undoneLbl: "நீக்கப்பட்டது", playOriginal: "அசல் வாய்ஸ் நோட்டைக் கேளுங்கள்", sentWa: "WhatsApp-ல் அனுப்பியது", sent: "அனுப்பியது", ready: "தயார்", confirmed: "உறுதி", cancelled: "ரத்து", awaitedTitle: "வர வேண்டிய சரக்கு", goodsCame: "வந்தது", goodsDrop: "நீக்கு", goodsAwaited: "சரக்கு நிலுவை", goodsReceived: "சரக்கு வந்தது", goodsDropped: "வராது", expired: "காலாவதி", readySend: "அனுப்பத் தயார்",
    ideasFoot: "அனுப்ப ஒரு வரியை அழுத்துங்கள், அல்லது மைக்கை அழுத்தி உங்கள் வார்த்தைகளில் சொல்லுங்கள்.", summary9: "இரவு 9 மணி கணக்கு", playSaid: "சொன்னதைக் கேளுங்கள்", hearAgain: "மீண்டும் கேளுங்கள்", kaya: "காயா",
    kindCustomer: "வாடிக்கையாளர்", kindDistributor: "விநியோகஸ்தர்", sumCredit: "கொடுத்த கடன்", sumPaid: "திரும்ப வந்தது", heard: "கேட்டது (சேமிக்கவில்லை)",
    waOff: "இப்போது WhatsApp ஆஃப்.", waOffText: "கடைக்காரர்களுக்கு இந்தப் பக்கமே தேவையில்லை: காயாவின் WhatsApp எண்ணுக்கு வாய்ஸ் நோட் அனுப்பினால், பதிலும் வாய்ஸ் நோட்டாக வரும். இங்கே கணக்கு தானாக மாறும்.",
    waOnHow: "ஆன் செய்ய <code>.env</code>-ல் <code>WHATSAPP_ENABLED=true</code> என்று வைத்து, மீண்டும் தொடங்கி, இதே டேபில் எண்ணை இணைக்கவும்.",
    waLinkedTo: "இணைந்தது: +", waLinkedText: "இந்த எண்ணுக்கு வாய்ஸ் நோட் அனுப்பி, இங்கே கணக்கு மாறுவதைப் பாருங்கள். காயா எழுத்திலும் குரலிலும் பதில் சொல்வாள்.",
    qrAlt: "WhatsApp இணைக்கும் QR குறியீடு", qrTitle: "காயாவை ஒரு WhatsApp எண்ணுடன் இணைக்கவும்", qrHow: "அந்த போனில்: WhatsApp → Settings → Linked devices → Link a device, பிறகு ஸ்கேன் செய்யவும்.",
    pairPh: "அல்லது எண் மூலம் இணைக்கவும்: 91XXXXXXXXXX", getCode: "குறியீடு பெறு", pairHow: "Linked devices → Link a device → Link with phone number instead, பிறகு இந்தக் குறியீட்டை உள்ளிடவும்.",
    qrExpired: "இணைப்புக் குறியீடு காலாவதியானது.", qrFresh: "போன் தயாரானதும் புதியதைத் தொடங்குங்கள்.", newQR: "புதிய QR குறியீட்டைக் காட்டு",
    langNote: "தமிழ் பேச்சு Chrome-ல் வேலை செய்யும். தமிழில் பதிலுக்கு GROQ_API_KEY தேவை; அது இல்லையென்றால் காயா இந்தியில் பதில் சொல்வாள்.",
    waAdminOnly: "காயாவின் WhatsApp இப்போது இணைக்கப்படவில்லை.", waAdminOnlyText: "காயா அட்மின் அதை இணைப்பார். இங்கே கணக்கு வேலை செய்துகொண்டே இருக்கும்.",
  },
};
const t = (k, n) => String((T[S.lang] || T["hi-IN"])[k] || T["en-IN"][k] || k).replace("{n}", n ?? "");
const kindOf = (kind) => (kind === "credit" ? "credit" : "payment");
const kindChip = (kind) => `<span class="chip ${kindOf(kind)}">${esc(kind === "credit" ? t("chipCredit") : t("chipPaid"))}</span>`;

function applyLang() {
  document.documentElement.lang = S.lang.slice(0, 2);
  document.querySelectorAll("[data-t]").forEach((el) => (el.textContent = t(el.dataset.t)));
  document.querySelectorAll("[data-t-label]").forEach((el) => el.setAttribute("aria-label", t(el.dataset.tLabel)));
  $("#typeBtn").title = t("typeInstead");
  $("#typeInput").placeholder = t("typeHint");
  if (S.shops.length) {
    renderShops();
    $("#shopSelect").value = String(S.shopId);
  }
  if (S.cfg) renderStatus();
  renderMic();
  if (!$("#devicesPop").hidden) showDevices().catch(() => {});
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
  if (S.me) {
    S.shopId = await firstShop(remembered);
    if (!S.shopId) return;
    store.set("kd.shop", String(S.shopId));
    await loadMe();
  } else {
    S.shopId = S.shops.some((s) => s.id === remembered) ? remembered : demo ? demo.id : S.shops[0]?.id;
  }
  $("#shopSelect").value = String(S.shopId);
  renderShopBtn();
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
  $("#waChatItem").hidden = !S.me || S.me.role !== "owner";
  $("#logoutItem").hidden = !S.me;
  // A signed-in number switches between its own shops from the shop name at the top.
  $("#addShopItem").hidden = !S.me;
  if (S.me) $("#newItem").hidden = true;
  $("#shopSelect").hidden = !!S.me;
  $("#shopWrap").hidden = !S.me;
  for (const id of ["#newItem", "#resetItem"]) if (required) $(id).hidden = true;
  // A helper's session can't hear the daily summary, as on WhatsApp.
  $('[data-act="summary"]').hidden = !!S.me && S.me.role !== "owner";
  if (required) {
    $("#tab-whatsapp").hidden = true;
    $("#shopSelect").disabled = true;
  }
}

let devicesSeq = 0;
async function showDevices() {
  const seq = ++devicesSeq;
  const [list, me] = await Promise.all([api(withShop("/api/auth/sessions")), api(withShop("/api/me")).catch(() => null)]);
  if (seq !== devicesSeq) return;
  if (me) S.me = me;
  const pop = $("#devicesPop");
  const linked = S.me && S.me.role === "owner" && S.me.whatsapp_linked
    ? `<div class="device"><div><b>${esc(t("shopWa", S.me.whatsapp_linked))}</b></div><button data-unlink>${esc(t("waUnlink"))}</button></div>` : "";
  pop.innerHTML = `<h2>${esc(t("mDevices"))}</h2>` + linked + (list.length ? "" : `<div class="device"><div class="sub">${esc(t("devNone"))}</div></div>`) + list.map((d) => `
    <div class="device">
      <div><b>${esc(d.device || (d.client === "app" ? t("devApp") : t("devBrowser")))}</b>${d.current ? ` <span class="chip grey">${esc(t("devThis"))}</span>` : ""}
      <div class="sub">${d.role === "helper" ? esc(t("devHelper")) + " · " : ""}${esc(d.client === "app" ? t("devAppKind") : t("devWeb"))} · ${esc(t("lastUsed", ago(d.last_seen)))}</div></div>
      ${d.current ? "" : `<button data-end="${d.id}">${esc(t("devSignOut"))}</button>`}
    </div>`).join("") + `<button class="close" data-close>${esc(t("close"))}</button>`;
  pop.hidden = false;
}

// showWaChat opens Kaya's chat on WhatsApp with a link code, so whichever WhatsApp sends it becomes
// the one Kaya chats with for this shop.
async function showWaChat() {
  const r = await api(withShop("/api/auth/whatsapp/link-code"), { method: "POST" });
  const pop = $("#waChatPop");
  pop.innerHTML = `<h2>${esc(t("mWaChat"))}</h2><p class="sub">${esc(t("waChatSub"))}</p>
    <a class="wa-go" href="${esc(r.wa_link)}" target="_blank" rel="noopener">${esc(t("mWaChat"))}</a>
    ${r.wa_qr ? `<div class="wa-qr"><img src="${esc(r.wa_qr)}" alt="" width="160" height="160"><div class="sub">${esc(t("waScan"))}</div></div>` : ""}
    <button class="close" data-close>${esc(t("close"))}</button>`;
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
  if (S.me) {
    S.mine = await api("/api/auth/shops");
    S.shops = S.mine.shops;
  } else {
    S.shops = await api("/api/shops");
  }
  renderShops();
}

// withShop asks for path as the open shop, so a number in several shops gets its role there.
function withShop(path) {
  if (!S.me || !S.shopId) return path;
  return path + (path.includes("?") ? "&" : "?") + "shop=" + S.shopId;
}

async function loadMe() {
  S.me = await api(withShop("/api/me"));
  applyLogin();
}

// firstShop is the shop a signed-in page opens: the only one, the one this device opened last if
// the number is still in it, or the one picked on the "which shop?" screen.
async function firstShop(remembered) {
  if (S.shops.length === 0) {
    location.replace("/login.html");
    return 0;
  }
  if (S.shops.length === 1) return S.shops[0].id;
  if (S.shops.some((s) => s.id === remembered)) return remembered;
  return pickShop();
}

function shopItemHTML(s, attrs) {
  const off = s.billing && s.billing.status === "suspended";
  const chips = [`<span class="chip ${s.role === "owner" ? "ok" : "grey"}">${esc(s.role === "owner" ? t("roleOwner") : t("devHelper"))}</span>`];
  if (s.whatsapp_active) chips.push(`<span class="chip ok">${esc(t("waOpen"))}</span>`);
  if (off) chips.push(`<span class="chip warn">${esc(t("shopOff"))}</span>`);
  return `<button type="button" class="shop-item" data-shop="${s.id}" ${attrs}><b>${esc(s.name || t("shopUnset"))}</b><span class="chips">${chips.join("")}</span></button>`;
}

let picking = null;
// pickShop shows the "which shop?" screen over everything and resolves with the shop tapped.
function pickShop() {
  document.body.classList.remove("booting");
  $("#pickList").innerHTML = S.shops.map((s) => shopItemHTML(s, "")).join("");
  $("#pickBack").hidden = false;
  $("#pickList button")?.focus();
  return new Promise((resolve) => (picking = resolve));
}

$("#pickList").addEventListener("click", (e) => {
  const b = e.target.closest("[data-shop]");
  if (!b || !picking) return;
  $("#pickBack").hidden = true;
  const done = picking;
  picking = null;
  done(Number(b.dataset.shop));
});

function renderShopBtn() {
  const s = S.shops.find((x) => x.id === S.shopId);
  $("#shopBtnName").textContent = s ? s.name || t("shopUnset") : "";
  $("#shopBtn").setAttribute("aria-label", t("switchShop") + ": " + $("#shopBtnName").textContent);
}

// renderShopPop draws the switcher only when the list changed, so a refresh never swaps a row
// from under a finger.
let shopPopSig = "";
function renderShopPop() {
  const sig = JSON.stringify([S.shopId, S.shops.map((s) => [s.id, s.name, s.role, s.whatsapp_active, s.billing && s.billing.status])]);
  if (sig === shopPopSig && $("#shopPop").childElementCount) return;
  shopPopSig = sig;
  $("#shopPop").innerHTML = S.shops.map((s) => shopItemHTML(s, s.id === S.shopId ? 'aria-current="true"' : "")).join("") +
    `<button type="button" class="shop-add" data-addshop>${esc(t("mAddShop"))}</button>`;
}

let losing = false;
// lostShop takes the page off a shop its number was taken out of: to its only other shop, or to
// the "which shop?" screen, or to sign-in when it has none.
async function lostShop() {
  if (losing) return;
  losing = true;
  try {
    toast(t("shopGone"));
    store.set("kd.shop", "");
    await loadShops();
    const id = await firstShop(0);
    if (id) await switchShop(id);
  } catch (err) {
    toast(err.message);
  } finally {
    losing = false;
  }
}

const addErrors = { name_empty: "nameEmpty", name_long: "nameLong", name_bad: "nameBad", name_taken: "nameTaken", too_many_shops: "tooManyShops", too_many: "addSlow" };
let addBefore = null;
// openAddShop asks only the new shop's name, in Kaya's own popup. Closing it makes nothing.
function openAddShop() {
  closePops();
  addBefore = document.activeElement;
  $("#addName").value = "";
  $("#addName").placeholder = t("addPh");
  $("#addErr").hidden = true;
  $("#addYes").disabled = false;
  $("#addBack").hidden = false;
  $("#addName").focus();
}

function closeAddShop() {
  $("#addBack").hidden = true;
  const to = addBefore && addBefore.offsetParent !== null ? addBefore : $("#menuBtn");
  if (to && typeof to.focus === "function") to.focus();
}

async function addShop() {
  const name = $("#addName").value.trim();
  const err = (key) => {
    $("#addErr").textContent = t(key);
    $("#addErr").hidden = false;
    $("#addName").focus();
  };
  if (!name) return err("nameEmpty");
  $("#addYes").disabled = true;
  try {
    const shop = await api(withShop("/api/auth/shops"), { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name }) });
    $("#addBack").hidden = true;
    await loadShops();
    await switchShop(shop.id);
    showTab("khata");
    toast(t("addDone", shop.name), 6000);
  } catch (e) {
    if (addErrors[e.code]) err(addErrors[e.code]);
    else { $("#addErr").textContent = e.message; $("#addErr").hidden = false; }
  } finally {
    $("#addYes").disabled = false;
  }
}

function renderShops() {
  renderShopBtn();
  if (!$("#shopPop").hidden) renderShopPop();
  $("#shopSelect").innerHTML = S.shops
    .map((s) => `<option value="${s.id}">${esc(s.name || t("shopUnset"))}${s.is_demo ? " · " + esc(t("demo")) : s.phone && !s.phone.startsWith("web-") ? " · WhatsApp" : ""}</option>`)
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
    if (loadWait === 1000) toast(t("loadFail") + e.message);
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
      toast(t("waLinkedToast") + status.phone);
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
    if (S.me) return lostShop();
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
    [t("lSpeech"), c.stt === "groq-whisper" ? "Groq Whisper" : t("vBrowserSpeech"), c.stt === "groq-whisper" ? "" : "wait"],
    [t("lUnderstand"), c.nlu === "groq-llm" ? t("vChecks") : t("vParser"), c.nlu === "groq-llm" ? "" : "wait"],
    [t("tabKhata"), "Postgres", ""],
    [t("lVoice"), c.tts === "elevenlabs" ? "ElevenLabs" : t("vBrowserVoice"), c.tts === "elevenlabs" ? "" : "wait"],
    ["WhatsApp", !wa.enabled ? t("vOff") : st === "connected" ? t("vLinked") : st === "qr" ? t("vWaiting") : t("vConnecting"), !wa.enabled ? "off" : st === "connected" ? "" : "wait"],
  ];
}

function renderStatus() {
  const c = S.cfg;
  const full = c.stt === "groq-whisper" && c.nlu === "groq-llm";
  const wa = c.whatsapp || {};
  const linked = wa.status?.state === "connected";
  const label = t(full ? "fullVoice" : "noKey") + (wa.enabled ? " · " + t(linked ? "waLinked" : "waNotLinked") : "");
  $("#statusBtn").innerHTML = `<span class="led ${full ? "" : "wait"}"></span><span class="txt">${esc(label)}</span>`;
  $("#statusPop").innerHTML =
    layers().map(([k, v, st]) => `<div class="row"><span class="led ${st}"></span><span class="muted">${esc(k)}</span><b>${esc(v)}</b></div>`).join("") +
    `<div class="hint">${esc(t(full ? "keysAll" : "keysNone"))}</div>`;
  const led = $("#tabWa");
  led.className = "led " + (!wa.enabled ? "off" : linked ? "" : "wait");
  // With login required only the super admin links Kaya's number, so shops get no QR banner.
  $("#waBanner").hidden = !(wa.enabled && !linked) || S.cfg.login === "required";
}

function render(first) {
  const keep = [...document.querySelectorAll(".panel")].map((p) => [p, p.scrollTop]);
  const d = S.data;
  const shop = d.shop;
  $("#shopName").textContent = shop.name || t("newShop");
  $("#shopSub").textContent = !shop.onboarded ? t("notSetUp") : shop.paused ? t("paused") : t("sub");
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
    $("#customers").innerHTML = `<li class="muted" style="padding:14px 2px;font-size:13.5px">${esc(t("noCustomers"))}</li>`;
    return;
  }
  $("#customers").innerHTML = list
    .map((c) => {
      const alias = (c.aliases || []).find((a) => /\b(ji|bhaiya|didi|akka|uncle|aunty)\b/i.test(a)) || "";
      const open = S.openCustomer === c.id;
      return `<li>
        <button class="cust ${S.flashCustomer === c.id ? "flash" : ""}" data-cust="${c.id}" aria-expanded="${open}">
          <span><span class="name">${esc(c.name)}</span> ${c.overdue ? `<span class="chip warn">${esc(t("overdue"))}</span>` : ""}${c.reminders_off ? ` <span class="chip grey">${esc(t("remindersOff"))}</span>` : ""}<br><span class="alias">${esc(alias)}</span></span>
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
  if (!es.length) return `<span class="muted">${esc(t("noRecent"))}</span>`;
  return `<ul>${es.map((e) => `<li><span>${shortDate(e.created_at)} · ${kindChip(e.kind)} ${esc(e.items || "")}</span><b>${rs(e.amount)}</b></li>`).join("")}</ul>`;
}

function renderLedger(list) {
  if (!list.length) {
    $("#ledger").innerHTML = `<li class="muted" style="padding:14px 2px;font-size:13.5px">${esc(t("nothingYet"))}</li>`;
    return;
  }
  $("#ledger").innerHTML = list
    .map(
      (e) => `<li class="${e.undone_at ? "undone" : ""} ${S.flashEntry === e.id ? "flash" : ""}">
      <span class="who"><span class="nm">${esc(e.customer_name)}</span> ${kindChip(e.kind)} <span class="ts">${ago(e.created_at)}${e.source === "whatsapp" ? " · WhatsApp" : ""}${e.undone_at ? " · " + esc(t("undone")) : ""}</span></span>
      <span class="amt ${kindOf(e.kind)}">${rs(e.amount)}</span>
      ${e.transcript ? `<span class="said">${e.audio_id ? `<button class="iconbtn" data-audio="${e.audio_id}" title="${esc(t("playOriginal"))}">${ICON.play}</button>` : ""}“${esc(e.transcript)}”</span>` : ""}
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
        <span class="right"><span class="bar"><i class="${isLow ? "low" : ""}" style="width:${pct}%"></i></span><span>${esc(p.stock_text || `${p.stock} ${p.unit}`)}</span></span></li>`;
    })
    .join("");
  $("#ordersWrap").hidden = !orders.length;
  const goods = { awaited: "goodsAwaited", received: "goodsReceived", dropped: "goodsDropped" };
  $("#orders").innerHTML = orders
    .map(
      (o) => `<li><span>${o.qty} ${esc(o.unit)} ${esc(o.product_name)} → ${esc(o.distributor_name)}<br><span class="sm">${ago(o.created_at)}${o.status !== "cancelled" && goods[o.goods] ? " · " + esc(t(goods[o.goods])) : ""}</span></span>
      <span class="status ${o.status === "sent" ? "ok" : o.status === "cancelled" ? "grey" : "warn"}"><span aria-hidden="true">${o.status === "sent" ? "✓" : o.status === "cancelled" ? "✕" : "•"}</span> ${esc(o.status === "sent" ? t("sentWa") : t(o.status))}</span></li>`
    )
    .join("");
  renderAwaited(S.data.awaited || []);
}

function renderAwaited(list) {
  $("#awaitedWrap").hidden = !list.length;
  $("#awaited").innerHTML = list
    .map(
      (a) => `<li data-order="${a.id}"><span>${esc(String(a.qty))} ${esc(a.unit)} ${esc(a.product)} ← ${esc(a.distributor)}<br><span class="sm">${ago(a.created_at)}</span></span>
      <span class="right goods"><button data-goods="came" data-id="${a.id}">${esc(t("goodsCame"))}</button><button class="ghost" data-goods="drop" data-id="${a.id}">${esc(t("goodsDrop"))}</button></span></li>`
    )
    .join("");
}

function renderReminders(list) {
  $("#remindersWrap").hidden = !list.length;
  $("#reminders").innerHTML = list
    .map((r) => `<li><span>${esc(r.customer_name)} · ${rs(r.amount)}<br><span class="sm">${ago(r.created_at)}</span></span><span class="chip ${r.status === "sent" ? "ok" : r.status === "expired" || r.status === "opted_out" ? "grey" : "warn"}">${esc(t(r.status === "sent" ? "sentWa" : r.status === "expired" ? "expired" : r.status === "opted_out" ? "remindersOff" : "readySend"))}</span></li>`)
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
  $("#sheet").innerHTML = ideasHTML(ideaGroups(), true) + `<p class="muted" style="font-size:12px;margin:12px 0 0">${esc(t("ideasFoot"))}</p>`;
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
  const via = m.source === "whatsapp" ? '<span class="via wa">WhatsApp</span>' : m.source === "scheduled" ? `<span class="via">${esc(t("summary9"))}</span>` : "";
  if (m.role === "owner") {
    return `<div class="msg owner ${isNew ? "" : "still"}">
      <div class="bubble">${esc(m.text)}</div>
      <div class="meta">${via}${m.audio_id ? `<button class="iconbtn" data-audio="${m.audio_id}" title="${esc(t("playSaid"))}">${ICON.play}</button>` : ""}<span>${clock(m.created_at)}</span></div>
    </div>`;
  }
  if (m.role === "contact") {
    const c = meta.contact || {};
    const note = meta.reminders ? " · " + t(meta.reminders === "off" ? "remindersOff" : "remindersOn") : "";
    return `<div class="msg kaya contact ${isNew ? "" : "still"}">
      <div class="bubble">${esc(m.text)}</div>
      <div class="meta">${via}${m.audio_id ? `<button class="iconbtn" data-audio="${m.audio_id}" title="${esc(t("playSaid"))}">${ICON.play}</button>` : ""}<span><span class="who">${esc(c.name || "")}</span> (${esc(c.kind === "distributor" ? t("kindDistributor") : c.kind ? t("kindCustomer") : "")})${esc(note)} · ${clock(m.created_at)}</span></div>
    </div>`;
  }
  const card = meta.card ? cardHTML(meta.card) : "";
  const opts = isLatest(m) && meta.options && meta.options.length ? `<div class="opts">${meta.options.map((o) => `<button class="opt" data-say="${esc(o)}">${esc(o)}</button>`).join("")}</div>` : "";
  return `<div class="msg kaya ${isNew ? "" : "still"}">
    <div class="bubble">${esc(S.code && S.code.id === m.id ? S.code.text : m.text)}</div>
    ${card}
    ${opts}
    <div class="meta">${via}<button class="iconbtn" data-speak="${m.id}" title="${esc(t("hearAgain"))}">${ICON.speak}</button><span>${esc(t("kaya"))} · ${clock(m.created_at)}</span></div>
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
      return `<div class="rc"><div class="rc-row"><span class="lbl">${esc(t("summaryBtn"))}</span></div>
        <ul><li><span>${esc(t("sumCredit"))}</span><b class="credit">${rs(d.credit_given)}</b></li><li><span>${esc(t("sumPaid"))}</span><b class="payment">${rs(d.payments_received)}</b></li><li><span>${esc(t("total"))}</span><b>${rs(d.outstanding)}</b></li>
        ${(d.overdue || []).map((c) => `<li><span>${esc(c.name)} <span class="chip warn">${esc(t("overdue"))}</span></span><b>${rs(c.balance)}</b></li>`).join("")}</ul></div>`;
    case "dues":
      return d && d.length ? `<div class="rc"><ul>${d.slice(0, 6).map((c) => `<li><span>${esc(c.name)}</span><b>${rs(c.balance)}</b></li>`).join("")}</ul></div>` : "";
    case "order_confirm":
      return `<div class="rc"><div class="lbl">${esc(t("orderDraft"))}</div><ul>${d.map((o) => `<li><span>${esc(o.qty)} ${esc(o.unit)} ${esc(o.product)}</span><span class="muted">${esc(o.distributor)}</span></li>`).join("")}</ul></div>`;
    case "order_placed":
      return `<div class="rc"><ul>${d.map((o) => `<li><span>${esc(o.qty)} ${esc(o.unit)} ${esc(o.product)} → ${esc(o.distributor)}</span><span class="chip ${o.sent ? "ok" : "warn"}">${esc(t(o.sent ? "sent" : "confirmed"))}</span></li>`).join("")}</ul></div>`;
    case "reminders":
      return d && d.length ? `<div class="rc"><ul>${d.map((r) => `<li><span>${esc(r.customer)} · ${rs(r.amount)}</span><span class="chip ${r.status === "sent" ? "ok" : "warn"}">${esc(t(r.status === "sent" ? "sent" : "ready"))}</span></li>`).join("")}</ul></div>` : "";
    case "undo":
      return d ? `<div class="rc"><span class="lbl">${esc(t("undoneLbl"))}</span><div style="text-decoration:line-through">${esc(d.summary)}</div></div>` : "";
    case "status":
      return d && d.length ? `<div class="rc"><ul>${d.map((a) => `<li><span style="${a.undone_at ? "text-decoration:line-through" : ""}">${esc(a.summary)}</span><span class="muted">${ago(a.created_at)}</span></li>`).join("")}</ul></div>` : "";
    case "stock":
      return d && d.product ? `<div class="rc"><div class="rc-row"><span class="lbl">${esc(d.product)}${d.delta ? ` · ${d.delta > 0 ? "+" : "−"}${esc(d.delta_text || `${Math.abs(d.delta)} ${d.unit}`)}` : ""}</span><span class="amt ${d.stock <= d.reorder_level ? "credit" : ""}">${esc(d.stock_text || `${d.stock} ${d.unit}`)}</span></div><div class="said">${esc(t("reorderAt", d.reorder_text || `${d.reorder_level} ${d.unit}`))}</div></div>` : "";
    case "unclear":
      return d && d.heard ? `<div class="rc"><span class="lbl">${esc(t("heard"))}</span><div class="said">“${esc(d.heard)}”</div></div>` : "";
  }
  return "";
}

function renderWhatsApp() {
  const wa = S.cfg.whatsapp || {};
  const st = wa.status || {};
  let html;
  const pair = `<form id="pairForm" class="pair"><input id="pairPhone" inputmode="numeric" placeholder="${esc(t("pairPh"))}"><button class="small" type="submit">${esc(t("getCode"))}</button></form>
      ${S.pairCode ? `<p class="code">${esc(S.pairCode)}</p><p class="muted">${esc(t("pairHow"))}</p>` : ""}`;
  if (!wa.enabled) {
    html = `<div class="wa-text"><p><b>${esc(t("waOff"))}</b></p><p>${esc(t("waOffText"))}</p><p class="muted">${t("waOnHow")}</p></div>`;
  } else if (st.state === "connected") {
    html = `<div class="wa-text"><p><span class="led"></span> <b>${esc(t("waLinkedTo"))}${esc(st.phone)}</b></p><p>${esc(t("waLinkedText"))}</p></div>`;
  } else if (S.cfg.login === "required" || wa.can_link === false) {
    html = `<div class="wa-text"><p><b>${esc(t("waAdminOnly"))}</b></p><p class="muted">${esc(t("waAdminOnlyText"))}</p></div>`;
  } else if (st.state === "qr" && st.qr) {
    html = `<div class="wa"><img alt="${esc(t("qrAlt"))}" src="/api/whatsapp/qr.png?t=${encodeURIComponent(st.qr.slice(-12))}"><div><p><b>${esc(t("qrTitle"))}</b></p><p class="muted">${esc(t("qrHow"))}</p>
      ${pair}</div></div>`;
  } else {
    html = `<div class="wa-text"><p><b>${esc(t("qrExpired"))}</b> ${esc(t("qrFresh"))}</p><button class="small" id="waRepair">${esc(t("newQR"))}</button>
      ${pair}</div>`;
  }
  if ($("#waCard").dataset.html !== html) {
    const typed = $("#pairPhone") ? $("#pairPhone").value : "";
    const focused = document.activeElement && document.activeElement.id === "pairPhone";
    $("#waCard").innerHTML = html;
    $("#waCard").dataset.html = html;
    if ($("#pairPhone")) {
      $("#pairPhone").value = typed;
      if (focused) $("#pairPhone").focus();
    }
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

const tabFor = { stock: "stock", entry: "khata", balance: "khata", undo: "ledger", order_confirm: "stock", order_placed: "stock", goods_awaited: "stock", stock: "stock", reminders: "khata", summary: "khata", dues: "khata" };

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
  $("#micLabel").textContent = working ? t("writing") : rec ? (R.toggle ? t("tapSend") : t("speaking")) : t("hold");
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
    toast(t("noSR"), 6000);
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
    $("#liveText").textContent = t("letGo");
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
  return t("langNote");
}

// ask shows Kaya's own yes/no popup instead of the browser's native one, which names the site
// ("localhost says") and cannot be styled or translated. The line before the first newline is the
// title. Esc, the backdrop and Cancel all answer no; focus stays inside and goes back afterwards.
function ask(text, yes) {
  const [title, ...rest] = text.split("\n");
  const back = $("#askBack");
  $("#askTitle").textContent = title;
  $("#askText").textContent = rest.join("\n");
  $("#askText").hidden = rest.length === 0;
  $("#askNo").textContent = t("cancel");
  $("#askYes").textContent = yes;
  const before = document.activeElement;
  back.hidden = false;
  $("#askNo").focus();
  return new Promise((resolve) => {
    const done = (answer) => {
      back.hidden = true;
      back.removeEventListener("click", onClick);
      back.removeEventListener("keydown", onKey);
      // The menu item that asked is hidden by now, so its button takes the focus back.
      const to = before && before.offsetParent !== null ? before : $("#menuBtn");
      if (to && typeof to.focus === "function") to.focus();
      resolve(answer);
    };
    const onClick = (e) => {
      if (e.target === back || e.target.id === "askNo") done(false);
      else if (e.target.id === "askYes") done(true);
    };
    const onKey = (e) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        done(false);
      } else if (e.key === "Tab") {
        e.preventDefault();
        (document.activeElement === $("#askNo") ? $("#askYes") : $("#askNo")).focus();
      }
    };
    back.addEventListener("click", onClick);
    back.addEventListener("keydown", onKey);
  });
}

function closePops(except) {
  [["#statusPop", "#statusBtn"], ["#menuPop", "#menuBtn"], ["#shopPop", "#shopBtn"]].forEach(([pop, btn]) => {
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
  renderShopBtn();
  if (S.me) await loadMe();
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
  $("#shopBtn").addEventListener("click", (e) => {
    e.stopPropagation();
    renderShopPop();
    togglePop("#shopPop", "#shopBtn");
    if (!$("#shopPop").hidden) loadShops().catch(() => {});
  });
  $("#shopPop").addEventListener("click", (e) => {
    if (e.target.closest("[data-addshop]")) return openAddShop();
    const b = e.target.closest("[data-shop]");
    if (!b) return;
    closePops();
    const id = Number(b.dataset.shop);
    if (id !== S.shopId) switchShop(id).catch((err) => toast(err.message));
  });
  $("#addForm").addEventListener("submit", (e) => {
    e.preventDefault();
    addShop();
  });
  $("#addNo").addEventListener("click", closeAddShop);
  $("#addBack").addEventListener("click", (e) => { if (e.target === $("#addBack")) closeAddShop(); });
  $("#addBack").addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      e.stopPropagation();
      closeAddShop();
    }
  });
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
      } else if (act === "addshop") {
        openAddShop();
      } else if (act === "new") {
        const shop = await api("/api/shops", { method: "POST" });
        await loadShops();
        await switchShop(shop.id);
        toast(t("newShopMade"));
      } else if (act === "signin") {
        location.href = "/login.html";
      } else if (act === "devices") {
        await showDevices();
      } else if (act === "wachat") {
        await showWaChat();
      } else if (act === "logout") {
        if (!(await ask(t("logoutAsk"), t("mLogout")))) return;
        await api("/api/auth/logout", { method: "POST" });
        store.set("kd.signedIn", "");
        // The next sign-in asks again which shop to open.
        store.set("kd.shop", "");
        location.replace(S.cfg.login === "required" ? "/login.html" : "/app");
      } else if (act === "reset") {
        if (!(await ask(t("resetAsk"), t("resetBtn")))) return;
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
  $("#waChatPop").addEventListener("click", (e) => {
    if (e.target.closest("[data-close]")) $("#waChatPop").hidden = true;
  });
  $("#devicesPop").addEventListener("click", async (e) => {
    if (e.target.closest("[data-close]")) {
      devicesSeq++;
      $("#devicesPop").hidden = true;
      return;
    }
    if (e.target.closest("[data-unlink]")) {
      if (!(await ask(t("waUnlinkAsk"), t("waUnlink")))) return;
      try {
        await api(withShop("/api/auth/whatsapp/link"), { method: "DELETE" });
        S.me.whatsapp_linked = "";
        await showDevices();
        toast(t("waUnlinked"));
      } catch (err) { toast(err.message); }
      return;
    }
    const end = e.target.closest("[data-end]");
    if (!end) return;
    try {
      await api(withShop(`/api/auth/sessions/${end.dataset.end}`), { method: "DELETE" });
      await showDevices();
      toast(t("devEnded"));
    } catch (err) { toast(err.message); }
  });
  document.addEventListener("click", async (e) => {
    if (!e.target.closest(".pop, .sheet")) closePops();
    const say = e.target.closest("[data-say]");
    if (say) return sendText(say.dataset.say, "tap");
    const gd = e.target.closest("[data-goods]");
    if (gd) {
      if (gd.disabled) return;
      gd.disabled = true;
      try {
        const res = await api(`/api/shops/${S.shopId}/goods/${gd.dataset.id}/${gd.dataset.goods}`, { method: "POST" });
        if (res.reply && res.reply.text) toast(res.reply.text);
        await loadState();
      } catch (err) {
        toast(err.message);
        gd.disabled = false;
      }
      return;
    }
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
  toast(t("startFail") + e.message, 8000);
});
