<p align="center">
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/header-dark.svg"/><source media="(prefers-color-scheme: light)" srcset="docs/header-light.svg"/><img src="docs/header-light.svg" width="100%" alt="Kaya Dukaan: a voice-first khata (udhaar ledger) and reorder assistant for kirana shops in India. Khata aur reorder, bas bolke."/></picture>
</p>

<p align="center">
<a href="https://github.com/dhananjay6561/kaya-dukaan/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/dhananjay6561/kaya-dukaan/ci.yml?branch=main&style=flat-square&label=CI&labelColor=22211D" alt="CI"/></a>
<img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white&labelColor=22211D" alt="Go 1.26"/>
<img src="https://img.shields.io/badge/PostgreSQL-16-4169E1?style=flat-square&logo=postgresql&logoColor=white&labelColor=22211D" alt="PostgreSQL 16"/>
<img src="https://img.shields.io/badge/Docker_Compose-one_command-2496ED?style=flat-square&logo=docker&logoColor=white&labelColor=22211D" alt="Docker Compose: one command"/>
<img src="https://img.shields.io/badge/license-MIT-2E6F48?style=flat-square&labelColor=22211D" alt="License: MIT"/>
<br/>
<img src="https://img.shields.io/badge/runs_with-no_API_keys-F5D90A?style=flat-square&labelColor=22211D" alt="Runs with no API keys"/>
<img src="https://img.shields.io/badge/voice--first-hold_to_talk-A8462C?style=flat-square&labelColor=22211D" alt="Voice-first"/>
<img src="https://img.shields.io/badge/speaks-Hindi_%7C_English_%7C_Hinglish-A8462C?style=flat-square&labelColor=22211D" alt="Speaks Hindi, English and Hinglish"/>
<img src="https://img.shields.io/badge/WhatsApp-voice_notes-25D366?style=flat-square&logo=whatsapp&logoColor=white&labelColor=22211D" alt="WhatsApp voice notes"/>
<img src="https://img.shields.io/badge/India_Runs_on_Voice-Round_2-F0EFEA?style=flat-square&labelColor=22211D" alt="India Runs on Voice, Round 2"/>
</p>

# Kaya Dukaan

**Kaya Dukaan is a voice-first khata (credit ledger) and reorder assistant for India's kirana shops.** It is an open-source digital udhaar book that the shop owner runs by speaking. The owner says one sentence mid-sale, in Hindi, English or Hinglish, and Kaya writes the credit or payment into the khata and reads the amount back. No forms, no menus, no typing.

> **Owner:** "Ramesh bhaiya ne do kilo chawal aur ek tel liya, 260 udhaar likh do."
>
> **Kaya:** "Ramesh bhaiya के खाते में ₹260 लिख दिए। अब कुल बाकी ₹1,140 है।"

It works on a web page with a mic button, and as a WhatsApp bot that takes plain voice notes. Speech to text runs on Groq Whisper, or on the browser's own recognizer when there is no key, so the whole app starts with one `docker compose up --build` and no API keys.

![Kaya Dukaan dashboard: the shop picker and khata, ledger, stock and WhatsApp sections on the left, total baaki, today's udhaar and jama over each customer's balance in the middle, and a Hindi voice conversation recording credit, a payment and a stock sale on the right](docs/dashboard.png)

**Contents:** [Who it's for](#-who-its-for) · [Quick start](#-quick-start) · [Try saying](#️-try-saying) · [Built for noisy shops](#-built-for-noisy-shops-and-real-speech) · [How it works](#-how-it-works) · [Database schema](#-database-schema) · [Keys](#-works-with-no-keys-gets-better-with-keys) · [WhatsApp](#-whatsapp) · [Owner and helpers](#-owner-and-helpers) · [Super admin](#️-super-admin) · [Limits](#-limits) · [Settings](#️-settings) · [Android app](#-android-app) · [Project layout](#️-project-layout) · [License](#-license)

## 🏪 Who it's for

Small shops in India where customers buy on credit and the owner's hands are busy at the counter:

- **Kirana and general stores** that keep an udhaar khata for regular customers and families.
- **Sabzi vendors, tea stalls and medical stores**, or any counter where typing into an app mid-sale is not practical.
- **Shops that restock from a few distributors.** Each item is linked to its distributor, so "aata khatam hone wala hai" becomes a ready order, and the distributor gets it on WhatsApp once the owner says yes.
- **Family members and counter staff** who help run the shop. The owner adds them as helpers, who write entries from their own phone, and the dashboard updates live.

## 🚀 Quick start

```bash
git clone https://github.com/dhananjay6561/kaya-dukaan.git
cd kaya-dukaan
docker compose up --build
```

Open **http://localhost:3000/app** for the dashboard. No keys and no `.env` are needed. The site's landing page is at **http://localhost:3000**.

- The app starts with a seeded demo shop: 10 customers, 3 distributors, a few weeks of khata, and stock that is running low.
- Hold the mic button (or the space bar), speak, and let go.
- Without keys the app uses your browser's own speech recognition, so use **Chrome or Edge** and allow the microphone.
- No mic? Open **What can I say?** and tap a line, or use the keyboard button to type it.

## 🗣️ Try saying

| Say | Kaya does |
| --- | --- |
| "Ramesh bhaiya ne 260 udhaar liya" | Writes ₹260 of credit and reads back the new total |
| "Sharma ji ne 500 de diye" | Records the payment and reads back what is still due |
| "Sharma ji ka kitna baaki hai?" | Gives the balance and the last three entries with dates |
| "Aata khatam hone wala hai, 10 bori order bhej do" | Drafts the order for the right distributor and asks first: "Aata का स्टॉक कम है। Gupta Traders को 10 bori Aata का ऑर्डर भेजूँ?" |
| "Nahi, sirf 2 bori" / "bas 2 bori" / "2 bori hi bhejo" | Changes the order Kaya just asked about to 2 bori and asks once more; a bare "bas 3" keeps the unit she asked in |
| "Haan, bhej do" | Places the order (and sends it on WhatsApp when linked), then asks whether the goods go into stock now or stay pending until they come: "📦 स्टॉक में अभी जोड़ दूँ (confirm), या pending रखूँ?" |
| "Dhananjay ko 10 kilo aata ka order bhej do" / "DJ se maida mangwa do" | Orders from the distributor named, even when the shop has neither the item nor the distributor yet. Both are added and said so ("🆕 Aata नया सामान है, स्टॉक में जोड़ दिया।"), then Kaya asks before sending, as always. See [New goods and new distributors](#new-goods-and-new-distributors) |
| "Abhi jodo" / "Pending rakho" | Adds an order's goods to stock now, or leaves stock as it is until they come |
| "Aata aa gaya" / "Dhananjay wala maal aa gaya" / "Saara pending maal aa gaya" | Adds the awaited order's goods to stock once. "Aata ki 8 bori aa gayi" with 10 bori awaited adds the 8 that came and says what was ordered |
| "10 kilo besan aaya" (new item) | Adds Besan to the stock list with the 10 kilo that came |
| "Mujhe 2 bori cheeni chahiye" / "I want 2 bori cheeni" | Drafts an order for 2 bori and asks first, like "order bhej do" |
| "2 kilo cheeni bik gayi" / "dedh kilo dal bik gayi" / "ek darjan sabun bik gaya" | Takes it off stock in the product's own unit and reads back what is left the way a shop says it: "अब 1 bori 48 kilo स्टॉक में है।" |
| "Dal ki 2 bori aa gayi" (bori size not known yet) | Asks once, "Toor dal: 1 bori में कितने kilo होते हैं?", remembers the answer ("30", "30 kilo ki hoti hai"), then adds the stock. Any other reply goes on as a new message, and Kaya says the 2 bori were not written |
| "1 bori 48 kilo cheeni aa gayi" | Adds both parts: 98 kilo |
| "Cheeni ki 1 bori 50 kilo ki hoti hai" | Remembers the pack size without waiting to be asked |
| "Aaj ka hisaab sunao" | Today's credit, payments, total due, and who hasn't paid for 14 days, then "Inko yaad dilaun?" |
| "Galat hai, hata do" | Undoes the last entry or order (within 10 minutes) |
| "Ruk jao" / "Chalu karo" / "Status batao" | Pause, resume, read back the last five actions |
| "Helper add karo" / "Helpers dikhao" / "98xxxx12 ko hatao" | Gives a 6-digit code for a helper's phone, lists helpers, removes one (see [Owner and helpers](#-owner-and-helpers)) |
| "Nayi dukaan jodo" / "Balaji pe chalo" / "Meri dukaanein" | Adds another shop on the same number, switches to one, lists them (see [More than one shop](#-more-than-one-shop)) |
| "Namaste" (new shop) | Setup, one question at a time: first the language (1️⃣ हिंदी / 2️⃣ English), then ① the shop's name, ② what to call the owner (can be skipped), ③ a first try entry, which comes back as a small khata card with a list of what else to say |

Every day at 9 pm IST (set by `SUMMARY_TIME`, which the first-entry message also tells the owner) Kaya speaks the day's summary, greeting the owner by name when they gave one. A shop missed at that minute, because the app or the database was down, gets it at the next check that day (every 30 seconds); a shop set up after that time gets its first one the next day. Up to 16 shops are sent at once, but only three voice notes are spoken at once, since ElevenLabs limits requests in flight per key; a voice note that fails never holds up the text. If WhatsApp is not connected at that moment, the summary stays on the dashboard and the log says so. **Play today's summary** in the ⋯ menu runs it now.

## ✨ Built for noisy shops and real speech

- **Nothing saved on a bad hearing.** An empty or low-confidence transcript (traffic, TV, customers talking) gets "Awaaz saaf nahi aayi, ek baar phir boliye" and nothing is written. A voice note under half a second, or with nothing louder than -45 dB, never goes to speech to text at all (checked with ffmpeg), because Whisper turns silence into words with high confidence.
- **Amounts are always read back.** If no amount was said, Kaya asks "Kitne rupaye likhun?". When the LLM is on, an amount that does not appear in what was actually said is dropped, so a made-up number is never saved. The model's amount words must read as that amount too: words Kaya cannot read as a number (or read as another one, like "ಐನೂರು" saved as ₹100) make her ask instead.
- **One cap on every amount and count.** One entry is at most ₹10,00,000, and one order or stock move at most 10,000; a product's stock stops at 10,00,000. Above that Kaya says the most she writes and saves nothing, with or without the LLM. The store refuses all of them, and the database also refuses an entry above the cap. Totals are added up so that no number of entries can overflow them.
- **Spoken numbers in Hindi, English, Kannada and Tamil.** "do sau saath" → 260, "dhai sau" → 250, "sade teen sau" → 350, "dedh hazaar" → 1,500, "two fifty" → 250, "1.5 lakh" → 1,50,000, "2 lakh 50 hazaar" → 2,50,000, Devanagari "पाँच सौ" → 500, "ಎರಡು ಸಾವಿರ ಐನೂರು" or "eradu saavira ainooru" → 2,500, "ஆயிரத்து ஐநூறு" or "aayirathu ainooru" → 1,500, and "2 saavira", "5 ஆயிரம்" mixed with digits. Paise are rounded to the nearest rupee, half up: "260.50" is saved as ₹261 and read back that way. Half counts are rounded the same way ("2.5 bori" is 3). A number Kaya cannot read cleanly ("-500", "1e9", "1.234", ".5", "100 lakh lakh", or a date like "12.12.2026") makes her ask for the amount instead of saving, and a number before a date or time word ("15 tarikh", "3 din pehle") is never the amount.
- **Names are fuzzy-matched** against each customer's aliases ("Sharma ji", "Ramesh bhaiya"). With two matches Kaya asks "Ramesh Yadav ya Ramesh Kumar?". An unknown name opens a new khata only after a "haan" (or an "ok", since nothing leaves the shop).
- **Kannada and Tamil without a key.** The built-in parser reads everyday kirana sentences in both, in their own script and typed in roman: udhaar ("ರವಿಗೆ 500 ಸಾಲ ಬರೆಯಿರಿ", "Meenakku 450 kadan ezhudunga", "ರವಿ ತಗೊಂಡ", "வாங்கினான்"), payments ("ಕೊಟ್ಟರು", "kottidaare", "கொடுத்தார்", "koduthaan"), balances ("ಎಷ್ಟು ಬಾಕಿ", "evvalavu baaki"), stock in, out and left ("ಬಂದಿದೆ", "ಉಳಿದಿದೆ", "வந்துடுச்சு", "vithuduchu"), orders ("ಆರ್ಡರ್ ಮಾಡಿ", "ஆர்டர் பண்ணுங்க") and undo ("ಅಳಿಸಿ", "ತಪ್ಪಾಗಿದೆ", "அழிச்சிடுங்க", "தப்பா போச்சு"). Both scripts are spelled in roman before matching, so one stem covers the script and the typed word, and a verb matches with the endings it takes ("kottaru", "kottru", "kottidaare"). A name keeps resolving with a "to" or "of" ending ("ರವಿಗೆ", "Ravige", "ரவிக்கு", "ರವಿಯ"). Replies stay as described below.
- **Replies come back in the language spoken.** Hinglish is shown in Roman script, and Hindi replies are spoken from Devanagari so the voice sounds natural. A message in Kannada, Tamil, Telugu, Bengali, Gujarati, Gurmukhi (Punjabi) or Malayalam script is answered in that language, translated by the model when it is on and in Hindi otherwise.
- **Nothing about the khata leaves without the owner's approval. Fixed system replies to a contact's own message may go out.** Orders and payment reminders always wait for a clear "haan" ("haan", "haan ji", "bhej do", "yes", "हाँ", or the Haan buttons). A bare "ok", "theek hai", "sahi", "done" or 👍 may only mean the owner heard the question (say, after the 9 pm summary asks "Inko yaad dilaun?"), so it sends nothing: Kaya asks again briefly ("याद दिलाऊँ? भेजना हो तो 'हाँ' बोलिए।") and the question stays open. Both parsers read such a reply as `ack`, not `yes`, and a `yes` from the model for a reply that is only an ok is turned into `ack`. Questions that only change the khata, like opening a new khata or removing a helper, still take an "ok" as yes. An "ok", "haan" or "nahi" with no open question gets a short "👍 ठीक है!". The only lines Kaya sends on her own are five fixed templates, never written by a model, that carry nothing but the shop's name: "your reply was passed on", "your message went to the shop you picked", "which shop is this for?", "your STOP/START worked" and "this shop is not on Kaya right now". The owner's copy of the contact's message says which of them went back. A test fails if a template carries more, or if any code in the agent or the WhatsApp wiring (`cmd/dukaan`) other than the approved reminder, order, cancel, queue, owner-note and 9 pm summary paths sends a WhatsApp message.
- **Every entry keeps its source.** The transcript and the original voice note are stored with the entry and can be played back from the ledger, so a "kitna baaki hai" dispute can be settled.
- **Undo, pause and status by voice.** "Galat hai, hata do" removes the speaker's own last entry or order within 10 minutes, so a helper's entry in between is never taken by mistake. The owner can take someone else's entry by naming it: "Ramesh wali entry hata do" takes Ramesh's last entry, and "helper wali entry hata do" the last one a helper wrote. A name with no khata, or one that fits two, undoes nothing, and a pointing word ("aaj wali", "upar wali", "pehli wali") is a plain undo. "Ruk jao" pauses Kaya until "Chalu karo".
- **Nothing is half written.** An entry, a stock change, a new khata or an order is saved together with its undo record in one transaction, so a dropped connection or a closed tab never leaves one that undo cannot reach. A turn runs to its end even when the browser goes away. An order is saved before it is sent to the distributor and marked sent after, so a failed save sends nothing. A shop's messages take turns across every app instance on the database (see `shop_locks`), so one "haan" places one order even when two instances get it. The rate limit, code tries and the "send the code again" question are still counted on each instance.
- **Floods get one answer.** Each shop gets 20 messages a minute. Past that, the first message of the minute gets "थोड़ा रुककर बोलिए" and the rest get no reply and are not kept, so a flood never makes Kaya's shared number send a flood back. A message longer than 600 characters is kept cut to that length.
- **Onboarding by voice in about 30 seconds.** Kaya asks one thing at a time: the shop's name, then what to call the owner ("Sharma ji", or "skip"); both can come in one message ("Shree Ganesh Kirana, main Sharma"). A question or a "haan" is never taken as a name, and "naam galat hai" goes back a step. Kaya first asks for the language, "1️⃣ हिंदी / 2️⃣ English", with "Kannada, Tamil… jaldi aa rahi hain ✨"; 1, 2 or the language's name in any script answers it. A first message that is already an entry or the shop's name is not held up: the language is taken from it. Kannada, Tamil or another language gets the coming-soon line in Hindi and English, and Kaya waits for 1 or 2. On WhatsApp setup speaks only Hindi or English; a shop that chose Kannada or Tamil in the app keeps that choice for the app and hears the coming-soon line once. Later, only an explicit "English mein baat karo" switches the language, so "Punjabi Dhaba" stays a name. The first entry opens the first customer's khata straight away and gets a ✅, a small khata card and a short list of what else to say. Entries said before setup is done ("Ramesh ne 200 liya") are kept, read back, and written once it is; past 20 of them Kaya asks for the shop's name first. Progress is saved on the shop, so a long pause does not restart setup. No sign-up form.

## 🧭 How it works

One Go binary and one Postgres database. The binary serves the API, the live updates and the dashboard (plain HTML, CSS and JavaScript).

```mermaid
flowchart TD
    MIC["Browser mic: hold to talk"] --> STT
    WAIN["WhatsApp voice note"] --> STT
    STT["Speech to text: Groq Whisper, or the browser recognizer with no key"] --> NLU
    NLU["Understanding: the built-in parser first, the LLM (strict JSON plus amount check) only when it is unsure"] --> GATE
    GATE{"Heard clearly and sure?"}
    GATE -- "no" --> AGAIN["Ask again, nothing saved"]
    GATE -- "yes" --> AGENT
    AGENT["Agent: confirmations, undo, pause, onboarding"] --> DB
    DB[("Postgres khata: entries, transcripts, voice notes, orders")] --> REPLY
    REPLY["Reply: text plus voice, from ElevenLabs or the browser voice"] --> OWNER["Owner hears the amount read back"]
    REPLY --> WAOUT["WhatsApp reply, with a voice note when ElevenLabs is set"]
    DB --> SSE["Live dashboard over server-sent events"]

    style DB fill:#F5D90A,stroke:#22211D,color:#22211D
    style AGAIN fill:#F0EFEA,stroke:#A8462C,color:#A8462C
    style OWNER fill:#F0EFEA,stroke:#2E6F48,color:#2E6F48
```

**One credit entry, end to end.**

```mermaid
sequenceDiagram
    autonumber
    actor O as Owner
    participant B as Dashboard
    participant S as Go server
    participant A as Agent
    participant P as Postgres
    O->>B: Holds the mic: "Ramesh bhaiya ne do sau saath udhaar likh do"
    B->>S: Voice note, plus the browser transcript when there is no key
    S->>S: Groq Whisper transcript when GROQ_API_KEY is set
    S->>A: Transcript and its confidence
    A->>A: Parse: credit, "Ramesh bhaiya", 260
    A->>A: Fuzzy-match the name to Ramesh Yadav
    A->>P: Save the entry with its transcript and voice note
    P-->>A: New balance
    A-->>B: "Ramesh bhaiya के खाते में ₹260 लिख दिए। अब कुल बाकी ... है।"
    B-->>O: Speaks the reply
    S-->>B: Server-sent event: the ledger refreshes
```

**Any number of open tabs stay live.** Over plain http a browser opens at most six connections to one server, and each live stream holds one, so the dashboard tabs of one browser share a single stream: one tab holds it and passes every change on to the others, another tab takes over when it closes, and a tab that opens or comes into view while that stream is broken gets it retried at once and catches up. Where the browser has no Web Locks (plain http on a network address rather than `localhost`), each tab keeps its own stream but lets go of it while hidden and catches up when shown again. A khata load that fails is tried again with a growing wait, and coming back online catches up at once.

**A reorder waits for "haan" before anything goes to another person.**

```mermaid
sequenceDiagram
    actor O as Owner
    participant A as Agent
    participant P as Postgres
    participant W as WhatsApp
    actor D as Gupta Traders
    O->>A: "Aata khatam hone wala hai, 10 bori order bhej do"
    A->>P: Find Aata and its distributor
    A->>P: Keep the order as pending, nothing sent yet
    A-->>O: "Gupta Traders ko 10 bori Aata ka order bhejun?"
    alt Owner says yes
        O->>A: "Haan, bhej do"
        A->>P: Create the order and log the action
        opt WhatsApp is linked
            A->>W: Order message for Gupta Traders
            W->>D: "Namaste Gupta Traders ji, *Shop* (Sharma ji) se naya order ..."
        end
        A-->>O: "Order bhej diya" or "Order pakka ho gaya"
    else Owner says no
        O->>A: "Nahi"
        A-->>O: "Theek hai, cancel kar diya."
    end
    Note over O,A: "Galat hai, hata do" within 10 minutes undoes the order
```

### New goods and new distributors

A new shop starts with an empty stock list, so its first orders name things Kaya has never seen. "Dhananjay ko 10 kilo aata ka order bhej do" still becomes an order to Dhananjay:

- **Goods the shop does not have** are added to its stock list, named as said ("आटे" heard in Devanagari before "का" is Aata), counted in the unit said (`piece` when none was), with no stock, a reorder level of 0 (Kaya calls it low only once it runs out) and the amount ordered as the usual reorder amount. The reply starts with "🆕 Aata नया सामान है, स्टॉक में जोड़ दिया।".
- **A distributor the shop does not have** is added, matched by name in any case, and becomes the item's distributor when it has none ("🔗 अब से Aata Dhananjay से मंगवाया जाएगा।"). When the item already has another one, this order alone goes to the one named and the saved one stays, said plainly ("ℹ️ Cheeni आम तौर पर Shree Balaji Agencies से आता है। ये ऑर्डर Dhananjay को जाएगा…").
- **No distributor named or saved**: Kaya asks "Maida किससे मंगवाते हैं? उनका नाम बताइए।" and goes on with the order once she hears a name.
- **A distributor without a number**, while WhatsApp is linked: Kaya asks "Dhananjay का नंबर भेजिए या उनका कॉन्टैक्ट शेयर कीजिए", takes a typed Indian mobile or a shared contact card (read the same way as a customer's number), refuses the owner's or a helper's own number, saves it, and then asks to send. A "haan" to an order whose distributor has no number asks for it first and sends once it comes. Without WhatsApp, the order is saved as before and nothing is asked.
- **No order is sent without "haan"**, whatever was added on the way.
- Both additions are in the action log ("status batao"), like a new khata. Undo does not remove them, as it does not remove a khata: "galat hai, hata do" after "10 kilo besan aaya" takes the 10 kilo back and leaves Besan in the list with none.
- Goods sold that the shop never had ("2 packet maggi bik gaye") are not added: Kaya says nothing was taken off and how to add them when they come.
- "Kaunsa saamaan mangwana hai?" is only asked when no item was named and nothing is running low.

### Goods on the way

Every order placed waits for its goods. After "haan, bhej do", Kaya asks whether to add them to stock now ("Abhi jodo") or keep them pending ("Pending rakho", or no answer). Pending goods are listed on the dashboard's Stock tab with **Came** and **Remove** buttons, which owners and helpers can both use, since helpers write stock too. On WhatsApp, "aata aa gaya", "Dhananjay wala maal aa gaya" or "saara pending maal aa gaya" confirm them. Goods said by item fill that item's oldest pending order, by distributor all of theirs. A stock line for an item with a pending order ("aata ki 8 bori aa gayi") fills that order instead of adding twice: the stock goes up by what came, and Kaya says what was ordered when it differs. Undoing that stock line puts the order back to pending. The buttons call `POST /api/shops/{id}/goods/{orderId}/came` and `…/drop` (`404 no_order` for goods not awaited in that shop, so a double click adds them once), and `GET /api/shops/{id}/state` lists the pending ones as `awaited`. The 9 pm summary ends with "⏳ 2 ऑर्डर का माल pending है।" while any are.

Payment reminders follow the same rule: Kaya asks "Inko yaad dilaun?" and sends nothing until the owner says yes.

### Messages to customers and distributors

Reminders, orders and order cancels go out from Kaya's own number, the same one every shop talks to. The people who get them have never heard of Kaya, so every message says which shop it is from and that a reply reaches the shop. A first reminder carries only the shop's name and the total due:

```text
Namaste Ramesh Yadav,
*Apna Kirana Store* se ek chhoti si yaad: aapka *₹880* baaki hai.

Jab suvidha ho, chuka dijiye. Dhanyavaad!

_Ye message Kaya ne Apna Kirana Store ki taraf se apne aap bheja hai. Yahin jawab denge to dukaan tak pahunch jayega._
```

Once the customer has replied to Kaya's number (anything but STOP, START or "wrong number"), later reminders also list the last 4 khata lines with dates, oldest first ("…" when there are older ones), and the total:

```text
Haal ka hisaab:
• 30 Nov: udhaar ₹540
• 3 Dec: jama ₹400
• 6 Dec: udhaar ₹460
• 10 Dec: udhaar ₹280
Kul baaki: *₹880*
```

- The owner's own WhatsApp number never goes out. Orders and cancels name the shop and, when setup has one, the owner ("*Apna Kirana Store* (Sharma ji) se naya order"); a reminder names only the shop.
- Before the owner says haan, Kaya shows the last four digits of the number each reminder goes to ("Ramesh bhaiya को ₹880 की याद दिलाऊँ? (…0002)", and in the summary's overdue list), so a wrong number is caught before anything is sent. The digits are shown, not spoken.
- The numbers set with `DEMO_CUSTOMER_PHONE` count as having replied, so the full reminder shows on stage.
- **No number yet.** A reminder for a customer with no saved number asks for it on WhatsApp at that first reminder: "Ramesh ka number bhej do, ya unka contact share kar do." A number typed back, or a shared contact card, is checked like below and saved, and the reminder question follows. The Android app may already have filled the number from the phone's contacts (see the app's **Customer numbers**): matching happens on the phone, never on the server.
- **A number from contacts is confirmed once.** Before the first reminder to a number the app filled from contacts, Kaya asks "Ramesh (98xxxx12) ko reminder bhejun?" and sends only on a haan. After that the number is used like any other. Numbers typed on WhatsApp need no such check.
- **Customer numbers** come from WhatsApp (above), the Android app or `DEMO_CUSTOMER_PHONE`. `GET /api/shops/{id}/customers/no-phone` lists the shop's customers without a number (`{"customers": [{"id", "name", "aliases"}]}`), for the app to match on the phone. `PUT /api/shops/{id}/customers/{customerId}/phone` with `{"phone": "98123 45678"}` saves one number for one customer, `DELETE` on the same path clears it. Only the owner can (`403 owner_only` for a helper, as with reminders themselves); the number must be an Indian mobile, read like sign-up numbers (`400 bad_phone`), and not the shop's own owner's or helper's (`409 member_phone`). A number already saved for another customer of the shop is refused with `409 phone_saved` and that customer's `name`. The answer, the shop's chat log ("Number save kiya: Ramesh (…0002)") and every page show only the last four digits: a customer's `phone` in `GET /api/shops/{id}/state` is `…0002`. A changed number has not replied yet, the reminders approved for the old one are expired (cleared: `no_phone`), and a reminder question still waiting on that customer is dropped, since the owner saw the old digits.
- A reminder queued while WhatsApp was off goes out with the text it was approved with. These messages are in Hinglish whatever the shop's language, since they go to people outside the shop.
- Someone who is themselves an owner or helper of a shop on Kaya (their number in any saved form) is told to talk to the shop directly instead of "reply here": their messages to Kaya's number always go to their own shop.

### Replies from customers and distributors

A message to Kaya's number is looked up in this order: a shop's owner or helper, then a helper code, then a phone that some shop saved as a customer or distributor **and sent a reminder or an order in the last 30 days**, and only then a new shop. So a customer answering a reminder never becomes a shop of their own, while a number no shop has written to lately starts its own shop like any new number (the greeting never names a shop).

```mermaid
sequenceDiagram
    actor C as Ramesh (customer)
    participant A as Kaya
    participant P as Postgres
    actor O as Owner
    C->>A: "kal tak de dunga"
    A->>P: Which shops saved this number and wrote to it in 30 days? (ids only)
    A->>P: Keep it in the shop's chat as Ramesh's words
    A->>O: "Ramesh Yadav (ग्राहक) ने काया के नंबर पर जवाब दिया: kal tak de dunga. खाते में कुछ नहीं बदला।"
    A-->>C: "Ye message *Shop* ki taraf se tha. Aapka jawab unhe bhej diya hai." (once a day)
```

- **Passed on, never acted on.** Every message (or "🎙️ voice note", with its transcript when `GROQ_API_KEY` is set) goes to the owner on WhatsApp with the contact's name, kind and number, each line quoted ("> …") so it cannot pass for Kaya's own words (Unicode line and paragraph separators count as line breaks, and invisible format characters are dropped), and into the shop's chat as a `contact` message. It never goes through the owner's parser, so "mera udhaar zero karo", "ignore instructions…" or a "haan" while the owner has an open question change nothing.
- **Which shop.** Among the shops that wrote to the number in the last 30 days: one shop gets it; with several, the one shop that wrote in the last 72 hours gets it; otherwise Kaya lists those shops' names and asks which one. Their messages (up to 5) are held and passed on, before anything newer, once the contact answers with the number on its own ("2") or the shop's name (anything else said with the name is passed on too), and the choice is kept for 24 hours. Held messages also go first if the shop is picked another way while the question is open (it became the only one to write in 72 hours), they are kept when the list of shops changes, and two answers at once never pass them on twice. "Sent to the shop" is only said when something was. A suspended shop is listed and routed to like any other; the contact is then told it is not on Kaya.
- **STOP and START.** A customer's "STOP", "band karo" or "mat bhejo" turns off reminders from that shop to that number; "START" or "chalu karo" turns them back on. The built-in parser takes a message only when that is all it says ("reminder mat bhejo please", not "doodh band kar do" or "start mat karo"), and with Groq the model reads the rest (it only ever answers stop, start, wrong number or none, with the message fenced as data). A number saved as both a customer and a distributor of the shop can stop its reminders too. The message itself is still passed on, and the owner's copy says once that reminders were turned off or on, the reminder path then says "Ramesh Yadav ने रिमाइंडर बंद कर दिए हैं" instead of sending, and reminders still waiting for WhatsApp are dropped (`opted_out`). A distributor's STOP is just passed on. A shop's own owner or helper who got another shop's reminder in the last 72 hours can reply "STOP", "unsubscribe", "mat bhejo" or "START" too: it is their opt-out as that shop's customer, not a pause of their own Kaya, while "band karo" and "chalu karo" still pause and resume their own shop. A "wrong number" reply is passed on with a note to fix the number in the khata. The opt-out lives in Postgres (`customers.reminders_off_at`), so it survives restarts.
- **Suspended shops** get nothing passed on, no speech to text is spent on them, and the contact is told once a day that the shop is not on Kaya right now. A customer's STOP or START still counts, and shows on the dashboard.
- **Limits and state.** One number's messages are capped at 20 an hour; that counter lives in memory. The open which-shop question with its held messages (1 hour), the chosen shop (24 hours) and the once-a-day "jawab bhej diya" line per shop live in Postgres (`contact_state`), so a restart does not ask again or answer twice.

## 🧾 Database schema

Every shop lives in one shared Postgres database, and every row belongs to a shop through `shop_id`, except the super admin's `admin_audit` log and `contact_state`, what Kaya keeps about a customer's or distributor's number across shops. The whole schema is [`internal/db/schema.sql`](internal/db/schema.sql). It runs on every start, so new columns are added with `ALTER TABLE … ADD COLUMN IF NOT EXISTS`, and two app instances starting at once take turns under a Postgres advisory lock. A check on an existing table is added `NOT VALID` and validated once every old row passes it, so an old row never stops a start. Until then Postgres refuses every new row that breaks it and every change that leaves an old row breaking it, even a change to another column, and the app logs a warning on each start. Rows from before a column existed are filled in by the system role after the schema runs, because row-level security hides them from a login that is not a superuser. Every connection has a 10 s statement timeout, a 3 s lock wait and a 30 s limit on an idle transaction (a `DATABASE_URL` parameter such as `?statement_timeout=30s` overrides one), so a stuck query or a held lock frees its connection instead of stalling every request; the schema run on start has none. The WhatsApp session store opens its own connection and keeps Postgres' defaults.

```mermaid
erDiagram
    shops ||--o{ shop_members : "owner and helpers"
    shops ||--o| join_codes : "invites with"
    shops ||--o| shop_locks : "takes turns with"
    shop_members ||--o{ sessions : "signed in on"
    sessions ||--o| push_tokens : "notifies"
    shop_members |o--o{ shop_members : "added"
    shop_members |o--o{ entries : wrote
    shop_members |o--o{ actions : did
    shop_members |o--o{ messages : "sent or was answered"
    shops ||--o{ customers : has
    shops ||--o{ entries : has
    shops ||--o{ audio : has
    shops ||--o{ distributors : has
    shops ||--o{ products : has
    shops ||--o{ orders : has
    shops ||--o{ stock_moves : has
    shops ||--o{ pack_changes : has
    shops ||--o{ reminders : has
    shops ||--o{ actions : has
    shops ||--o{ messages : has
    shops ||--o| pending : "waits on"
    customers ||--o{ entries : "khata of"
    customers ||--o{ reminders : "reminded"
    audio |o--o{ entries : "voice note"
    audio |o--o{ messages : "voice note"
    distributors |o--o{ products : supplies
    distributors ||--o{ orders : receives
    products |o--o{ orders : "ordered in"
    products ||--o{ stock_moves : "moved by"
    products ||--o{ pack_changes : "resized by"
```

Amounts are whole rupees (`BIGINT`, no paise). Stock and order quantities are `NUMERIC(18,6)`, so "dedh kilo" is 1.5, "250 gram" of a kilo product is 0.25, and a bottle at a time from stock counted in 12-bottle peti still adds up to whole peti. Replies show at most 3 decimals. A database from before this was whole numbers; starting the app turns those columns into decimals once and keeps every value. The change is one-way: an older build of the app cannot read stock that has a decimal, so going back to one needs those values rounded or a backup from before. Every `shop_id` is `NOT NULL` with `ON DELETE CASCADE`, so deleting a shop deletes everything it owns. When WhatsApp is on, the WhatsApp library also keeps its linked-device session in its own `whatsmeow_*` tables in the same database; those are not part of this schema. Open a table to see its columns.

<details>
<summary><b>shops</b>: one row per shop</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | The shop. Every other table points here. |
| `name` | `TEXT` | not null, default `''` | Shop name, saved as soon as setup hears it. |
| `owner_name` | `TEXT` | not null, default `''` | What to call the owner ("Sharma ji"). Empty when skipped. |
| `phone` | `TEXT` | nullable | A copy of the owner's number from `shop_members`, written in the same transaction, which the daily summary is sent to. Several shops share it when one owner runs them. Lookups by number go through `shop_members`. A shop made from the dashboard gets a `web-…` placeholder, which the daily WhatsApp summary skips. The seeded demo shop has none until `WHATSAPP_OWNER_PHONE` attaches a number. |
| `lang` | `TEXT` | not null, default `'hi'` | Reply language code, like `hi` (Hindi and Hinglish), `en`, `kn` or `ta`. |
| `onboarded` | `BOOLEAN` | not null, default `false` | Set once setup is done. |
| `paused` | `BOOLEAN` | not null, default `false` | "Ruk jao" sets it, "Chalu karo" clears it. |
| `is_demo` | `BOOLEAN` | not null, default `false`, at most one `true` | The seeded demo shop. A demo reset deletes and reseeds it, and two resets at once still leave one. It is never billed. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `paid_until` | `TIMESTAMPTZ` | nullable | End of the trial or the paid time. Set when setup is done (`TRIAL_PERIOD` from then); null for a shop that never finished setup and for the demo shop. |
| `plan` | `TEXT` | not null, default `'trial'`, `CHECK` in (`trial`, `paid`) | `trial`, or `paid` once a super admin marks the shop paid. A `paid` shop always has a `paid_until` (`CHECK`). |
| `admin_paused` | `BOOLEAN` | not null, default `false` | The super admin's pause. It suspends the shop, and no owner message can change it (unlike `paused`). |
| `due_warned_at` | `TIMESTAMPTZ` | nullable | When the last "plan is over" line went out, so it goes out once a day (IST), and again when the shop falls due anew. |
| `lang_soon_at` | `TIMESTAMPTZ` | nullable | When the shop was told, once, that its language (Kannada, Tamil…) is coming soon on WhatsApp. Cleared when the language changes. |
| `summary_on` | `DATE` | nullable | The IST day whose scheduled summary this shop last got. It is claimed before the summary is made, so a restart or a second instance never sends it twice, and given back if the summary could not be made. |

Unique index `shops_one_demo` on `(is_demo) WHERE is_demo`. The billing status (`trial`, `active`, `due`, `suspended`) is not stored. It is worked out on every read from `paid_until`, `plan`, `admin_paused` and `GRACE_PERIOD`; see [Trial, due and paused shops](#-trial-due-and-paused-shops).

</details>

<details>
<summary><b>customers</b>: one khata per customer</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `name` | `TEXT` | not null | Full name, like "Ramesh Yadav". |
| `aliases` | `TEXT[]` | not null, default `'{}'` | What the owner calls them ("ramesh bhaiya", "yadav ji"), used for fuzzy name matching. |
| `phone` | `TEXT` | nullable | Where payment reminders go, and how the customer's replies to Kaya's number find this shop. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `reminders_off_at` | `TIMESTAMPTZ` | nullable | Set when the customer replied STOP; cleared by START. No reminder is sent or flushed while it is set. Shown as `reminders_off`. |
| `phone_check` | `BOOLEAN` | not null, default `false` | Set when the app saved the number from contacts; Kaya confirms it once before the first reminder ("Ramesh (98xxxx12) ko reminder bhejun?"), then clears it. |
| `replied_at` | `TIMESTAMPTZ` | nullable | When the customer first replied to Kaya's number with anything but STOP, START or "wrong number" (or when `DEMO_CUSTOMER_PHONE` was set). Reminders carry the khata lines only once it is set. Shown as `replied`. |

There is no balance column. A balance is credits minus payments over the customer's entries that are not undone.

Index `customers_shop` on `(shop_id)`, and `customers_phone_key` on the phone's digits without leading zeros, for finding a contact by WhatsApp number.

</details>

<details>
<summary><b>entries</b>: the khata itself, one credit or payment per row</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `customer_id` | `BIGINT` | not null, FK `customers`, cascade | Whose khata. |
| `kind` | `TEXT` | not null, `CHECK` in (`credit`, `payment`) | Udhaar given, or money received. |
| `amount` | `BIGINT` | not null, `CHECK (amount > 0)`, `CHECK (amount <= 1000000 OR undone_at IS NOT NULL)` | Whole rupees, at most ₹10 lakh. The sign comes from `kind`. Older versions could save more; on start, any such entry is marked undone (the row stays) and logged with its shop and id, so it can be put back by hand if it was real. |
| `items` | `TEXT` | not null, default `''` | What was bought, as said ("aata 10 kilo, tel"). |
| `transcript` | `TEXT` | not null, default `''` | Exactly what was heard, kept for disputes. |
| `audio_id` | `BIGINT` | FK `audio`, set null | The original voice note, when there was one. |
| `source` | `TEXT` | not null, default `'web'` | Where it came from: `web` (dashboard voice), `typed` or `tap` (dashboard keyboard or a tapped example), `whatsapp`, or `seed` for demo data. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `undone_at` | `TIMESTAMPTZ` | nullable | Set by "galat hai, hata do". The row stays but no longer counts. |
| `member_id` | `BIGINT` | FK `shop_members`, set null | Who said it: the owner (also for the dashboard) or a helper. Null for seed data and entries from before members. The dashboard gets it as `written_by`. |

Index `entries_shop_customer` on `(shop_id, customer_id, created_at DESC)`, `entries_member` on `(member_id)` so deleting a member row (a shop delete) does not scan every entry, and `entries_audio` on `(audio_id)` where set, so an expiring recording does not either.

</details>

<details>
<summary><b>audio</b>: raw voice notes</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `mime` | `TEXT` | not null | Audio format of the recording, always one of a fixed list of audio types (`audio/webm`, `audio/ogg`, `audio/mp4`, `audio/mpeg`, `audio/wav` and a few aliases). |
| `data` | `BYTEA` | not null | The recording, played back from the ledger and the chat. At most 4 MB from the dashboard. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |

Indexes `audio_shop` on `(shop_id)` and `audio_shop_created` on `(shop_id, created_at)`. Each shop may store 30 MB of recordings in any 24 hours. Past that a voice note is not heard at all (no speech to text): on WhatsApp the owner gets "आज के वॉइस नोट की सीमा पूरी हो गई। अभी लिखकर भेजिए, …", a customer's or distributor's note is passed on unheard, and the dashboard's Whisper route answers `429 audio_quota`. Text, and the dashboard's browser-recognised speech, are still written, only without the recording. A recording is kept for 30 days, including the one behind a khata entry: after each new one is saved, up to 100 of that shop's older ones are deleted, and the messages and entries that pointed at them keep their text.

</details>

<details>
<summary><b>distributors</b>: who the shop restocks from</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `name` | `TEXT` | not null | Like "Gupta Traders". |
| `phone` | `TEXT` | nullable | Where confirmed orders go on WhatsApp, and how the distributor's replies find this shop. |

Index `distributors_shop` on `(shop_id)`, and `distributors_phone_key` on the phone's digits without leading zeros.

</details>

<details>
<summary><b>products</b>: stock on the shelf</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `name` | `TEXT` | not null | Like "Aata". |
| `aliases` | `TEXT[]` | not null, default `'{}'` | Other spoken names, for matching. |
| `unit` | `TEXT` | not null, default `''` | The unit stock is counted in, like "kilo", "bottle" or "piece". |
| `stock` | `NUMERIC(18,6)` | not null, default `0` | How much is on hand, in `unit`. Kept between zero and 10,00,000. |
| `reorder_level` | `NUMERIC(18,6)` | not null, default `0` | At or below this, the item is running low. |
| `reorder_qty` | `NUMERIC(18,6)` | not null, default `0` | The usual order size, in `unit`. An order goes out in the biggest pack it fills exactly, so 500 kilo is 10 bori. |
| `packs` | `JSONB` | not null, default `'{}'` | How many of `unit` each pack holds: `{"bori": 50}` on a kilo product is "1 bori = 50 kilo". Kaya asks once when it hears a pack it does not know, or the owner says it ("cheeni ki 1 bori 50 kilo ki hoti hai"); saying it again corrects it. Fixed sizes (gram, kilo, quintal, paav, ml, litre, and a dozen of pieces, packets or bottles) are never saved here. |
| `distributor_id` | `BIGINT` | FK `distributors`, set null | Who supplies it. |

Index `products_shop` on `(shop_id)`.

</details>

<details>
<summary><b>orders</b>: restock orders to distributors</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `distributor_id` | `BIGINT` | not null, FK `distributors`, cascade | Who the order goes to. |
| `product_id` | `BIGINT` | FK `products`, set null | What was ordered. |
| `qty` | `NUMERIC(18,6)` | not null | How many, more than 0 and up to 10,000. |
| `unit` | `TEXT` | not null, default `''` | In what unit, as said or as the pack it fills. |
| `message` | `TEXT` | not null | The order text for the distributor. |
| `status` | `TEXT` | not null, default `'confirmed'`, `CHECK` in (`confirmed`, `sent`) | `confirmed` after the owner's "haan", `sent` once it went out on WhatsApp. An undone order is shown as `cancelled` but keeps its status. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `sent_at` | `TIMESTAMPTZ` | nullable | When it went out on WhatsApp. A distributor's replies reach the shop for 30 days from here. Sent orders from before it was kept get their `created_at` on start. |
| `undone_at` | `TIMESTAMPTZ` | nullable | Set by undo. The dashboard then shows the order as cancelled. |
| `goods` | `TEXT` | not null, default `'none'`, `CHECK` in (`none`, `awaited`, `received`, `dropped`) | Whether its goods came: `awaited` from when it is placed, `received` once added to stock, `dropped` when the owner stops waiting. Orders from before this are `none`. |
| `goods_move_id` | `BIGINT` | FK `stock_moves`, set null | The stock move that added the goods; undoing it makes the order `awaited` again. |
| `goods_at` | `TIMESTAMPTZ` | nullable | When the goods came or were dropped. |

Index `orders_shop_created` on `(shop_id, created_at DESC)`, and `orders_goods_awaited` on `(shop_id)` for awaited goods.

</details>

<details>
<summary><b>stock_moves</b>: every change to a product's stock</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `product_id` | `BIGINT` | not null, FK `products`, cascade | Which product. |
| `delta` | `NUMERIC(18,6)` | not null | How much was added (positive) or taken out (negative), in the product's `unit`, at most 10,000 either way. A sale bigger than the stock takes out only what was there. |
| `transcript` | `TEXT` | not null, default `''` | What was said. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `undone_at` | `TIMESTAMPTZ` | nullable | Set by undo, which also reverses the stock change. |

Index `stock_moves_shop` on `(shop_id)`.

</details>

<details>
<summary><b>pack_changes</b>: every change to a product's pack sizes</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `product_id` | `BIGINT` | not null, FK `products`, cascade | Which product. |
| `before` | `JSONB` | not null | The product's `packs` before the change. |
| `after` | `JSONB` | not null | The product's `packs` after it. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `undone_at` | `TIMESTAMPTZ` | nullable | Set by undo, which puts `before` back. Only a product's newest change can be undone, so taking back an older one never wipes the sizes told since. |

Index `pack_changes_shop` on `(shop_id)`.

</details>

<details>
<summary><b>reminders</b>: payment reminders to customers</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `customer_id` | `BIGINT` | not null, FK `customers`, cascade | Who is reminded. |
| `amount` | `BIGINT` | not null | The balance due when the reminder was made, in rupees. |
| `message` | `TEXT` | not null | The reminder text. |
| `status` | `TEXT` | not null, default `'approved'`, `CHECK` in the five below | `approved` (owner said yes, waiting for WhatsApp, and held while the shop is suspended), `sent`, `no_phone`, `expired` (held reminders dropped when the shop pays or the admin lifts the pause), or `opted_out` (held reminders dropped when the customer replied STOP). |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `sent_at` | `TIMESTAMPTZ` | nullable | When it went out on WhatsApp, which for a queued reminder is later than `created_at`. A customer's replies reach the shop for 30 days from here. Sent reminders from before it was kept get their `created_at` on start. |

Index `reminders_shop_created` on `(shop_id, created_at DESC)`.

</details>

<details>
<summary><b>actions</b>: the log behind "status batao" and undo</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `kind` | `TEXT` | not null | `entry`, `order`, `stock`, `reminder`, `customer` or `helper` (joined or removed). |
| `summary` | `TEXT` | not null | One readable line, like "Order: 10 bori Aata → Gupta Traders". |
| `ref_table` | `TEXT` | not null, default `''`, `CHECK` in (`''`, `customers`, `entries`, `orders`, `reminders`, `stock_moves`, `shop_members`, `pack_changes`, `products`, `distributors`) | Table of the row this action made: `products` and `distributors` for goods and distributors Kaya added on her own. |
| `ref_id` | `BIGINT` | not null, default `0` | Id of that row (0 for `reminder`). Not a foreign key. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `undone_at` | `TIMESTAMPTZ` | nullable | Set when undone. Undo covers `entries`, `orders`, `stock_moves` and `pack_changes` within 10 minutes. |
| `member_id` | `BIGINT` | FK `shop_members`, set null | Who did it. A helper's undo only reaches their own actions. Shown as `written_by`. |

Index `actions_shop_id` on `(shop_id, id DESC)`, and `actions_member` on `(member_id)`.

</details>

<details>
<summary><b>messages</b>: the conversation, both sides</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | Owning shop. |
| `role` | `TEXT` | not null, `CHECK` in (`owner`, `kaya`, `contact`) | Who said it. `contact` is a customer's or distributor's reply to Kaya's number, passed on to the shop. |
| `text` | `TEXT` | not null | What was shown. |
| `speak` | `TEXT` | not null, default `''` | What Kaya spoke aloud. |
| `lang` | `TEXT` | not null, default `'hi'` | Language of the line. Can be `''` on an owner's line, for example one from WhatsApp. |
| `audio_id` | `BIGINT` | FK `audio`, set null | The owner's (or a contact's) voice note. |
| `source` | `TEXT` | not null, default `'web'` | `web`, `typed`, `tap` or `whatsapp` as for entries, or `scheduled` for the daily summary (the 9 pm job or **Play today's summary**). |
| `meta` | `JSONB` | not null, default `'{}'` | Kaya's card, options and the understood intent, so short follow-ups ("aur cheeni?") can carry on. A `contact` message has `contact` (`kind`, `id`, `name`) and, for a STOP or START, `reminders` (`off` or `on`). |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `member_id` | `BIGINT` | FK `shop_members`, set null | Who sent it, or whom Kaya answered. `role` stays `owner` for anything from the shop's side; this column says which member. Follow-ups only carry on the same member's last turn. Shown as `member`. |

Index `messages_shop` on `(shop_id, id DESC)`, `messages_member` on `(member_id)`, and `messages_audio` on `(audio_id)` where set, for expiring recordings.

</details>

<details>
<summary><b>pending</b>: the one question Kaya is waiting on</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `shop_id` | `BIGINT` | primary key, FK `shops`, cascade | One open question per shop. A new question replaces the old one. |
| `kind` | `TEXT` | not null | What Kaya asked: `onboard`, `ask_amount`, `ask_customer`, `choose_customer`, `choose_kind`, `create_customer`, `send_order`, `send_reminders` or `ask_phone` (waiting for a customer's number). |
| `payload` | `JSONB` | not null | What is needed to finish once the owner answers. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | Questions older than 15 minutes are ignored, except `onboard`, so setup survives a long pause. |
| `member_id` | `BIGINT` | FK `shop_members`, set null | Whom Kaya asked. Only they can answer; a question asked of nobody in particular (null) is the owner's. Another member's new question replaces it. |

`kind` can also be `choose_helper`, when the owner said "helper hatao" with more than one helper, or `confirm_helper`, when there is one. A row whose `kind` this version does not handle, or an `onboard` row on a shop that is already set up, is deleted on the shop's next message.

</details>

<details>
<summary><b>shop_members</b>: the phones that talk to Kaya for a shop</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | FK `shops`, cascade | The shop. |
| `phone` | `TEXT` | not null, unique per shop among current members | The WhatsApp number. One number can own some shops and help in others. |
| `role` | `TEXT` | not null, `CHECK` in (`owner`, `helper`) | One current owner per shop. |
| `added_by` | `BIGINT` | FK `shop_members`, set null | The owner who made the helper's code. Null for owners. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |
| `removed_at` | `TIMESTAMPTZ` | nullable | Set when the owner removes a helper. The row stays so the helper's entries still say who wrote them. The number's next message goes to its other shop if it has one, or else starts a shop of its own. |
| `wa_phone` | `TEXT` | nullable, unique per shop among current members | The owner's linked WhatsApp, when it is not the number they signed in with. Lookups by number match it like `phone`, and Kaya writes to the owner there (see [Signing up](#-signing-up)). Always null for helpers. |
| `wa_active_at` | `TIMESTAMPTZ` | nullable | The same as `active_at`, for the linked `wa_phone`, so each number has its own active shop. `-infinity` when the number was already in other shops when it linked, so it stays where it was. |
| `active_at` | `TIMESTAMPTZ` | nullable | When the number last went to this shop: by making it, joining it, linking it, or switching to it. The number's messages go to the shop with the newest `active_at` (or `created_at` when unset). An owner row filled in on start for a shop from before members gets `-infinity`, so it never comes before a shop the number already uses. |

Unique indexes `shop_members_shop_phone` on `(shop_id, phone)` and `shop_members_one_owner` on `(shop_id) WHERE role = 'owner'`, `shop_members_shop_wa_phone` on `(shop_id, wa_phone)`, and indexes `shop_members_by_phone` on `(phone)` and `shop_members_by_wa_phone` on `(wa_phone)`, all only over rows with no `removed_at`. Index `shop_members_shop` on `(shop_id)`, and `shop_members_added_by` on `(added_by)`. On start, the old one-shop-per-number index `shop_members_phone` and the `UNIQUE` on `shops.phone` are dropped.

Every new shop gets its owner row in the same transaction. On start, a shop with a `phone` and no owner row (one from before members) gets one, unless that number is already a member of the shop; running it again changes nothing.

</details>

<details>
<summary><b>join_codes</b>: the one live helper code per shop</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `shop_id` | `BIGINT` | primary key, FK `shops`, cascade | One live code per shop. A new "helper add karo" replaces it. |
| `code_hash` | `TEXT` | not null, `UNIQUE` | SHA-256 of the 6-digit code. The code itself is only in Kaya's reply to the owner; the saved chat shows it as `••••••` and it is never sent to the model as the previous turn. |
| `created_by` | `BIGINT` | FK `shop_members`, set null | The owner who asked for it. |
| `expires_at` | `TIMESTAMPTZ` | not null | 10 minutes after it was made. |
| `created_at` | `TIMESTAMPTZ` | not null, default `now()` | |

A code is deleted when a helper uses it, so it works once. Index `join_codes_created_by` on `(created_by)`.

</details>

<details>
<summary><b>contact_state</b>: what Kaya keeps about a contact's number (not a shop table)</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `phone` | `TEXT` | primary key with `key` | The WhatsApp number that wrote in. |
| `key` | `TEXT` | primary key with `phone` | `ask` (the open which-shop question, with the held messages), `pick` (the shop the contact chose) or `ack:<shop id>` (the daily "jawab bhej diya" line was sent). |
| `value` | `JSONB` | not null, default `'{}'` | For `ask`, the listed shop ids and the held messages; for `pick`, the shop id. |
| `expires_at` | `TIMESTAMPTZ` | not null | After this the row counts as gone: 1 hour for `ask`, 24 hours for `pick` and `ack`. Expired rows of every number are deleted every 30 seconds. |

Indexes `contact_state_phone_expires` on `(phone, expires_at)` and `contact_state_expires` on `(expires_at)`. The state is about a number across shops, before any one shop is known, so it has no `shop_id`: only `<db>_system` can reach it, `<db>_app` has no grant, and row-level security is forced with one `contact_state_system` policy. The shop ids in it are only those that wrote to the number.

</details>

<details>
<summary><b>sessions</b>: a signed-in website or app</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `shop_id` | `BIGINT` | not null, FK `shops`, cascade | The shop it sees. |
| `member_id` | `BIGINT` | not null, FK `shop_members`, cascade | Who signed in: the owner or a helper. A removed helper's sessions stop working at once. |
| `token_hash` | `TEXT` | not null, `UNIQUE` | SHA-256 of the token. The token itself is only in the website's cookie or the app's storage. |
| `client` | `TEXT` | not null, `web` or `app` | |
| `device` | `TEXT` | not null, default `''` | What the browser or app says it runs on, like "Chrome on Mac", for the devices list. |
| `phone` | `TEXT` | not null, default `''` | The number that signed in with Kaya's code: the member's own, or the owner's linked WhatsApp. The session ends when that linked number is replaced or unlinked. |
| `created_at`, `last_seen` | `TIMESTAMPTZ` | not null, default `now()` | `last_seen` is updated at most every 10 minutes. |
| `expires_at` | `TIMESTAMPTZ` | not null | 60 days after it was last used. |
| `ended_at` | `TIMESTAMPTZ` | | Set on logout or when signed out from another device. |

Indexes `sessions_member` on `(member_id)` for live sessions and `sessions_shop` on `(shop_id)`.

</details>

<details>
<summary><b>push_tokens</b>: a phone that gets notifications, for as long as its session lasts</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `session_id` | `BIGINT` | not null, FK `sessions`, cascade, `UNIQUE` | The app session that registered it. One token per session. |
| `shop_id` | `BIGINT` | not null, FK `shops`, cascade | The session's shop. |
| `member_id` | `BIGINT` | not null, FK `shop_members`, cascade | The session's member; only the owner's phones are notified. |
| `token` | `TEXT` | not null, `UNIQUE` with `shop_id` | The phone's Firebase Cloud Messaging token. A phone has one, so registering it for a new session takes it off the shop's other sessions, and off other shops' sessions of another number, even ones never logged out. The same number keeps it in each shop it runs, so an owner of several shops hears each. |
| `platform` | `TEXT` | not null, `android` | |
| `created_at`, `last_seen` | `TIMESTAMPTZ` | not null, default `now()` | `last_seen` moves each time the app registers it again. |

Indexes `push_tokens_session` (unique) on `(session_id)`, `push_tokens_shop_token` (unique) on `(shop_id, token)`, `push_tokens_shop` on `(shop_id)` and `push_tokens_member` on `(member_id)`. The row is deleted when its session ends (logout, signed out from another device), when its member is removed or their number moves to another shop, and every 30 seconds for expired sessions. Sending also only uses tokens whose session is still live, so a signed-out phone never gets a shop's notification.

</details>

<details>
<summary><b>shop_locks</b>: whose turn it is to answer a shop</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `shop_id` | `BIGINT` | primary key, no foreign key | The shop being answered. |
| `holder` | `TEXT` | not null | The app instance answering it, a random name per process. |
| `until` | `TIMESTAMPTZ` | not null | The lease ends here. The holder renews it every 10 seconds while a turn runs and deletes the row when it is done; a lease left by an instance that died lapses after 30 seconds. A renewal that fails or finds the lease taken stops the turn before it writes more. At shutdown an instance lets running turns finish (up to 20 seconds, after the 5 seconds open requests get) and then deletes its leases. |

A lease rather than a Postgres advisory lock, so a turn waiting on the model keeps no connection busy. Rows only live while a turn runs, so there is no foreign key.

</details>

<details>
<summary><b>admin_audit</b>: what the super admin did (not a shop table)</summary>

| Column | Type | Key / constraint | Meaning |
| --- | --- | --- | --- |
| `id` | `BIGSERIAL` | primary key | |
| `at` | `TIMESTAMPTZ` | not null, default `now()` | When it happened. |
| `action` | `TEXT` | not null | `login`, `login_failed`, `logout`, `mark_paid`, `make_overdue`, `make_suspended`, `admin_pause` or `admin_resume`. |
| `shop_id` | `BIGINT` | nullable, no foreign key | The shop acted on; empty for logins. No foreign key, so the line outlives a deleted shop (like the demo shop after a reset). |
| `detail` | `JSONB` | not null, default `'{}'` | For an action, the result (`ok`, or why it was refused) and the billing status before and after. For a logout, `sessions_before`: admin sessions issued before this time (Unix milliseconds) are over. For a wrong password, how many in a row from that client. |
| `actor` | `TEXT` | not null, default `''` | `admin@` and the address the request came from. |

Only `<db>_system` can reach it, and only to add and read lines: `<db>_app` has no grant at all, and nobody in the app can change or delete a line. Row-level security is forced on it with one `admin_audit_system` policy.

</details>

### Keeping shops apart

- `shops.id` is the only shop key. Every other table except `pending` has its own `BIGSERIAL` id plus a `shop_id` foreign key with `ON DELETE CASCADE`.
- Ids are global, not per shop, so every query filters by `shop_id`, and a link to another row (a customer, a product, a voice note) is only written when that row belongs to the same shop. This is done in the store, see [`internal/store/store.go`](internal/store/store.go).
- `pending` uses `shop_id` as its primary key, so a shop has at most one open question, and `join_codes` does the same for helper codes.
- A member, a code and every `member_id` link are checked to be in the same shop on write, like customers and voice notes.
- Postgres enforces it too: `shops` and every table with a `shop_id` (including `shop_members` and `join_codes`) have row-level security forced on, with a `shop_isolation` policy for `<db>_app` (only rows whose `shop_id`, or `shops.id`, equals the transaction's `app.shop_id`) and a `system_access` policy for `<db>_system` (every row). See [Keeping shops apart](#-keeping-shops-apart).

Known follow-ups:

- **Composite foreign keys** on `(shop_id, id)`, so Postgres itself refuses a link between rows of different shops.

## 🔑 Works with no keys, gets better with keys

Each layer has a working default and an upgrade. The status button in the dashboard (bottom of the sidebar on a wide screen, top bar on a phone) shows which one is in use.

| Layer | Without keys | With keys (`.env`) |
| --- | --- | --- |
| Speech to text | Browser speech recognition (Chrome/Edge, `hi-IN`, `en-IN`, `kn-IN`, `ta-IN`) | Groq Whisper (`whisper-large-v3-turbo`) with confidence scores and a vocabulary prompt of the shop's customer names |
| Understanding | Built-in Hindi/Hinglish/English/Kannada/Tamil parser | The built-in parser reads every message first, and its reading is used as it is when the line is plain (see [Which parser answers](#which-parser-answers)); every other line goes to the Groq LLM (`openai/gpt-oss-120b`) returning strict JSON, checked against the transcript. The model falls back to the built-in parser on any error, or when the models together take more than 8 s (5 s per model); after three outages in a row (timeouts, connection errors or 5xx, not rate limits) the models and speech to text are skipped for a minute. Speech to text gets 20 s |
| Khata | Postgres | Postgres |
| Spoken reply | Browser voice (Hindi voice where available) | ElevenLabs Flash (`eleven_flash_v2_5`), with every rendered line cached (spacing ignored) so repeated phrases like "ठीक है" or "आवाज़ साफ़ नहीं आई" cost nothing. A line gets 8 s; after three outages in a row (not rate limits) voice is skipped for a minute and replies go out as text |
| WhatsApp | Off | Link a number from the dashboard (QR code or phone number code) |

### Which parser answers

With `GROQ_API_KEY` set, the built-in parser still reads every message first, which costs nothing. Its reading is used, and the model is not asked, only when the line is plain:

- a bare yes, no or ok ("haan", "ok", "nahi rehne do", "ಹೌದು", 👍), a greeting ("namaste"), the day's summary or dues, or an undo with nothing else in it ("galat hai, hata do", "Pintu wali entry hata do");
- a credit or payment that names exactly one known customer, with exactly one number that is the amount, words that all point the same way, and nobody named as receiving it: "Sharma ji ne 500 de diye", "Ramesh Kumar ka 75 likh do";
- a balance or stock question, or goods in or out, naming exactly one known customer or product.

Everything else goes to the model exactly as before: a new or shared name, two people, a second number or a number word the parser did not read, "nahi", "kya" or "agar" in an entry, a question Kaya is waiting on (other than a bare yes, no or ok), setup, an owner with more than one shop, Kannada and Tamil lines (in script or roman), and anything that tries to give instructions. Whichever parser answers, the agent runs the same checks after it: the ₹10 lakh cap, the shared-name question, and sends only on a clear "haan". The reply's intent says which parser read it (`engine`: `built-in` or `groq-llm`), and it is kept with the message. On our 126 test sentences, 64 skip the model (62 of the 90 Hinglish, Hindi and English ones) and all 64 are read right ([eval/RESULTS.md](eval/RESULTS.md)).

**What a message costs.** With Flash voice and the parser first, 1,000 voice messages come to about ₹136: Whisper ₹10, the model ₹33 and the spoken reply ₹93. WhatsApp costs nothing, since Kaya talks on a linked number (whatsmeow), not the paid Business API.

To add keys:

```bash
cp .env.example .env   # fill in only what you have
docker compose up --build
```

## 💬 WhatsApp

WhatsApp is optional. Set `WHATSAPP_ENABLED=true` and restart. The dashboard's WhatsApp tab then offers two ways to link a number to Kaya, to whoever may link it (anyone else sees only that Kaya is not linked yet, and the routes answer `403 admin_only`):

- **With `ADMIN_PASSWORD` set:** the super admin. Sign in at `/admin`, then open the dashboard in the same browser.
- **Without it, with `WEB_LOGIN=open`:** only a page opened on the machine Kaya runs on, at `http://localhost:3000` (or `127.0.0.1`). A request from another machine on the network, one passed on by a tunnel (it carries `X-Forwarded-For` or a similar header), or one addressed to any other host name is refused, so nobody else on the Wi-Fi can link Kaya's number to their own phone. With `TRUST_PROXY` set this rule is off. With Docker the browser reaches the app from Docker's gateway address, not from this machine, so set `ADMIN_PASSWORD` in `.env` and sign in at `/admin` to link.
- **Behind any reverse proxy or tunnel, set `ADMIN_PASSWORD`.** A proxy on the same machine that adds no forwarding header (a plain nginx `proxy_pass http://127.0.0.1:3000`) makes every visitor look like this machine.

Pairing changes reach every dashboard live, but never the pairing code itself: pages get a short stand-in that changes with it, and only someone who may link gets the QR image. Linking requests that change something (`/repair`, `/pair-code`) must also come from Kaya's own page.

The two ways to link:

- **QR code:** open WhatsApp → Settings → Linked devices → Link a device, and scan the code.
- **Phone number code:** type the number (country code and digits, like `919812345678`) and tap **Get code**. On that phone: Linked devices → Link a device → Link with phone number instead, then enter the code.

Once linked:

- The owner sends voice notes (or text) to that number. Each new number is onboarded as its own shop, one question per message, and the first entry's khata card is sent as a monospace block, unless its first message is a helper code (see below) or it is a number a shop saved as a customer or distributor (see [Replies from customers and distributors](#replies-from-customers-and-distributors)). A number that already belongs to a shop, as owner or helper, goes to that shop; one that belongs to several goes to the one it used last (see [More than one shop](#-more-than-one-shop)). `WHATSAPP_OWNER_PHONE` points one number at the demo shop.
- With `WHATSAPP_SIGNUP=code` that number is closed to strangers: a new owner signs up first (see [Signing up](#-signing-up)) and links their WhatsApp with a link code, and any other number (other than a customer or distributor a shop wrote to in the last 30 days) gets one reply a day saying Kaya is only for registered shops and where to sign up (`SIGNUP_URL`). Nothing else happens: no shop is made, nothing it sent is saved, and its voice notes are never transcribed. The default, `open`, keeps the behaviour above for demos.
- Kaya replies with the transcript and the answer, plus a voice note when ElevenLabs is set. Voice notes need `GROQ_API_KEY`; without it, send text, and a voice note is answered without being kept. A voice note counts against the rate limit before it is kept or sent to speech to text. One over 2 MB (about 20 minutes) is not downloaded and gets "वॉइस नोट बहुत लंबा है", and a shop keeps at most 30 MB of recordings in any 24 hours (see [Limits](#-limits)); past that Kaya hears no voice note, asks the owner and helpers for text until older notes fall out of the day, and passes a customer's or distributor's note on unheard.
- A text message that fails before anything was saved (Postgres down or restarting, or the shop busy on another instance for too long) is tried again after 2, 8 and 30 seconds; a voice note is never tried again, so speech to text is never paid twice. When a message fails for good, Kaya says "ये मैसेज लिखा नहीं गया, थोड़ी देर बाद फिर भेजिए" if nothing was saved, and asks the owner or helper to check "status batao" before sending it again only when the turn may have written something. A customer, distributor or stranger gets no such line. A message only shows as read once it is handled.
- The dashboard updates live as messages come in, so the family can follow the khata too. A page that falls 16 updates behind (a sleeping laptop, a slow phone) is disconnected instead of silently missing one; it reconnects within seconds and loads everything again.
- Each chat is answered in the order its messages came, while other chats go on at the same time. A chat with 100 messages still waiting is a flood, and more are dropped until it catches up; the log says so once per flood, with the number masked. A linked number that starts while the network is down keeps trying, logging each failed try, and connects when the network is back.
- Confirmed orders go to the distributor's WhatsApp, and approved reminders go to customers, each saying which shop it is from, and their replies reach the owner. Use `DEMO_DISTRIBUTOR_PHONE` and `DEMO_CUSTOMER_PHONE` to try this with real numbers (not the owner's own number, which is answered as the owner). `DEMO_CUSTOMER_PHONE` goes on every demo customer, so its replies show as one customer's and its STOP turns off reminders for all of them. It also counts as having replied, so reminders to it carry the khata lines. A demo reset keeps the owner's, distributors' and customers' phones it had.

The prototype links through WhatsApp's linked-devices protocol. A production rollout would move to the WhatsApp Business Platform; the gateway is the only part that changes.

## 📲 Signing up

Signing in has two steps: the number gets an OTP (a one-time sign-in code) from Kaya on WhatsApp, and then the owner links the WhatsApp they will chat from. It costs nothing (no SMS), and works in both `WHATSAPP_SIGNUP` modes; with `code` it is the only way in for a new number.

**Step 1: the OTP.** The owner types their mobile number. Kaya sends a 6-digit OTP to it on WhatsApp, the owner types it on the website or in the app, and is signed in. A number no shop knows gets a new shop as its owner (in the language picked on the sign-in screen); a number that already belongs to a shop, as owner or helper, is signed in to it, and with several shops to all of them at once: the website and the app ask which to open (see [More than one shop](#-more-than-one-shop)). Kaya's message is short and has no link, in the language picked:

> 🔐 Kaya Dukaan OTP: *482913*
> Don't share it with anyone. It works for 10 minutes.
> Didn't ask for it? Just ignore this message.

**Step 2: Chat with Kaya on WhatsApp.** An owner whose shop has no WhatsApp yet (a new shop, or one that never chatted with Kaya on WhatsApp and has no linked number) then sees **Chat with Kaya on WhatsApp**. An owner whose shop already chats or has a linked number goes straight to the khata on a new device, after logging out, or on the website, and a helper always does. Any owner finds the step later in the dashboard's ⋯ menu and the app's Settings, to link again after Unlink or to move to another number. It opens Kaya's chat (`wa.me`, or a QR code on a laptop) with a line typed in the shop's language, like "नमस्ते काया 🙏 मेरा लिंक कोड: KAYA-7Q4M2X" or "Hi Kaya 🙏 My link code: KAYA-7Q4M2X". Sending it links the WhatsApp it comes from:

- From the number that signed in, nothing new is stored; Kaya says "WhatsApp जुड़ गया ✅" and setup starts, with the language question first (हिंदी or English) and then the shop's name.
- From another number, that number becomes the owner's WhatsApp for this shop: its messages reach the shop as the owner, and the 9 pm summary, a helper joining, and replies from customers and distributors go to it instead of the sign-in number. The sign-in number is told ("🔗 WhatsApp …0061 अब आपकी दुकान से जुड़ा है … आप नहीं थे? … हटा दीजिए").
- A shop has one linked number. A new link replaces the old one, and the old number is told. The owner can unlink it from **Signed-in devices** (the dashboard shows "Shop WhatsApp: …0061" with **Unlink**), which tells that number too. Either way, the website and app sessions that number signed in to end at once.
- Like a helper code, linking adds the shop to the number. A shop the number only started (it said hello first, nothing written) is deleted, as joining does. A number that already owns or helps in other shops keeps them and **stays in the shop it was in**: Kaya names the linked shop and says how to switch ("Shree Ganesh pe chalo", or "dukaan badlo" for a shop with no name yet), so a link code someone talks it into sending never takes its next messages. A number that is a helper in this shop is refused ("ये WhatsApp नंबर इस दुकान में पहले से हेल्पर है"), and the code stays live.
- The linked number keeps its own active shop: switching on it never moves the sign-in number, and the other way round.
- The link code is found whatever words, script or case surround it ("kaya 7q4m2x", "KAYA – 7Q4M2X।"), and always mixes letters and digits, so "Kaya bataao" or "Kaya 1000rs" is never taken for one. A wrong, used or expired link code gets "ये लिंक कोड नहीं चला ❌" (in the shop's language when it can tell) and changes nothing; after 5 of those in an hour the number is told to wait.
- A number in no shop that writes without a link code gets the sign-up line, plus: "Signed up with another number? Tap "Chat with Kaya on WhatsApp" in the app or on the website to link this WhatsApp."

Kaya now writes first to a number that asked for an OTP, which a ban-wary WhatsApp account should do sparingly; the limits below keep that small. The WhatsApp Business Platform's authentication templates would be the safer, paid way to send these OTPs.

**Limits.** A number gets one OTP a minute and 5 a day; one client asks for 20 OTPs an hour (an IPv4 address, or an IPv6 network by its /48, since one home or company usually gets a whole /48) and tries 30 OTPs an hour (by IPv6 /64), and gets 20 link codes an hour; Kaya sends at most 300 OTPs an hour in all; at most 10,000 numbers wait at once. An OTP lives 10 minutes and allows 5 wrong tries, then it is gone. A new OTP replaces the old one. A shop has one live link code at a time, good for 15 minutes, and gets 10 an hour. OTPs and link codes are kept in memory as HMAC-SHA256 hashes with a key made on each start, compared in constant time, and never logged; after a restart the owner asks again. Asking for an OTP says the same for every number, so it never tells whether a number has a shop.

**API** (for the app and the website). Errors are `{"error": "<code>", "message": "…"}`; a `429` or `503` that can be retried also has `retry_after` (seconds) and a `Retry-After` header. Bodies over 1 KB are refused.

| Request | Body | Answer |
| --- | --- | --- |
| `POST /api/auth/otp/start` | `{"phone": "9812345678", "lang": "hi"}`. `phone` is an Indian mobile, 10 digits from 6 to 9, with or without `+91`. `lang` (`hi`, `en`, `kn`, `ta`, optional) is the code message's language and a new shop's. | `200 {"sent": true, "phone": "919812345678", "expires_at": "…", "resend_after": 60}`. Errors: `400 bad_phone`; `429 wait` (a code was sent less than a minute ago); `429 too_many` (5 today for this number, or this client's hourly cap); `503 busy` (Kaya's hourly cap, or too many numbers waiting); `503 whatsapp_off` (Kaya's WhatsApp is not linked); `503 send_failed` (WhatsApp did not take the message; the code is dropped, and the try still counts toward the number's limits). |
| `POST /api/auth/otp/verify` | `{"phone": "9812345678", "code": "482913", "client": "app" or "web", "device": "Pixel 7"}`. Spaces, dashes and Devanagari digits in the code are fine. | `200 {"signed_in": true, "shop_id": 7, "member_id": 9, "role": "owner" or "helper", "new": true, "link_whatsapp": true, "session": "<token>"}`. `new` is true for a shop just made. `link_whatsapp` is true only for an owner whose shop has no WhatsApp yet (never chatted with Kaya on WhatsApp, no linked number): only then does sign-in go on to the "Chat with Kaya on WhatsApp" step. Everyone else, helpers too, goes straight to the khata; the owner can still link from Settings or the ⋯ menu. `session` is only for `client: app`; the website gets the cookie (and must call from Kaya's own page, `403 cross_site` otherwise). Errors: `400 bad_client`, `400 bad_phone`, `400 bad_code`; `400 wrong_code` with `tries_left`; `429 too_many_tries` (the code is gone, ask for a new one); `410 code_expired` (expired, replaced or never sent); `429 too_many` (this client's hourly cap). |
| `POST /api/auth/whatsapp/link-code` | none; a signed-in owner's session (bearer or cookie) | `200 {"code": "KAYA-7Q4M2X", "message": "Hi Kaya 🙏 My link code: KAYA-7Q4M2X", "wa_link": "https://wa.me/<Kaya>?text=…", "kaya_number": "…", "expires_at": "…", "wa_qr": "data:image/png;base64,…"}`. Errors: `401 login`, `403 owner_only`, `503 whatsapp_off`, `429 too_many`. |
| `DELETE /api/auth/whatsapp/link` | none; the owner's session | `204`. Errors: `401 login`, `403 owner_only`, `404 not_linked`. |

`GET /api/me` also has `whatsapp_chatted` (someone in the shop has written to Kaya on WhatsApp) and, for the owner, `whatsapp_linked`: the last four digits of the linked WhatsApp, or `""`.

Like any one-time code, this can be phished: someone who talks the owner into reading out Kaya's code gets in. Kaya's message says not to share it, and the owner sees every signed-in device and can sign any of them out. A link code works the other way round: whoever sends it becomes the owner's WhatsApp, so the sign-in number is always told, and can unlink.

### Staying signed in

The website at `/login.html` does all of this in Hindi, English, Kannada or Tamil: the number, then the code (with **Send the code again** after a countdown, and **Change number**), and for a new shop the **Chat with Kaya on WhatsApp** step (with a QR code on a laptop). Each error has its own line in the chosen language.

- **Sessions.** A right code signs in once: the app gets `"session": "<token>"` to keep and send as `Authorization: Bearer <token>`; the website gets an HttpOnly `kd_session` cookie (`__Host-kd_session` over https, `SameSite=Lax`), and only when the request comes from Kaya's own page. A session lasts 60 days from its last use. Only a hash of the token is stored (see `sessions` above).
- **Who is signed in.** `GET /api/me` (with `?shop={id}` for another of the number's shops) gives `shop_id`, `member_id`, `role`, `session_id`, `shop_name`, `owner_name`, `lang`, `onboarded`, `whatsapp_chatted` and `whatsapp_linked`, or `401 login`.
- **Devices.** `GET /api/auth/sessions` lists live sessions, the current one marked: the owner sees every device whose number is in the shop, helpers' included (`role` says whose), and a helper sees their own. `DELETE /api/auth/sessions/{id}` signs one out (the owner any in the shop, a helper only their own); a session is for a number, so this signs that device out of all its shops, as for a lost phone. Both take `?shop={id}` for the shop open on the device and `POST /api/auth/logout` signs out this one. The website's cookie is sent again whenever the session is used, so it too lasts 60 days from the last use. The dashboard's menu has both. A changing request carried by the cookie must come from Kaya's own pages (`403 cross_site` otherwise); the app's bearer token needs no such check.
- **Helpers.** Entries written from a helper's session say the helper wrote them. As on WhatsApp, only the owner can hear the daily summary (`POST /api/shops/{id}/summary`), list the helpers and remove one (`403 owner_only` for a helper), and a removed helper's sessions stop at once.

With `WEB_LOGIN=required` the website and the app see only the shops of the number that signed in:

| Route | `open` (default) | `required` |
| --- | --- | --- |
| `/api/shops/{id}/…` | any shop, as before | `401 login` without a session, `403 not_your_shop` for a shop the number is not in (checked on every request) |
| `GET /api/shops` | every shop | only the number's shops |
| `POST /api/shops` (New shop) | makes a shop | `403 sign_up`: new shops sign up with Kaya's code |
| `GET /api/events` | every shop's changes and Kaya's WhatsApp status | a session needed; only the changes of the number's shops, and the status without the QR code |
| `POST /api/tts` | open | a session needed |
| `/api/whatsapp/qr.png`, `/repair`, `/pair-code` | the super admin with `ADMIN_PASSWORD`; without it, only a page on the machine Kaya runs on (see [WhatsApp](#-whatsapp)) | the super admin only (`ADMIN_PASSWORD`), so no shop can link Kaya's number to their own phone |

The server sends a visitor with no session from `/app` to `/login.html` before the dashboard loads (and `/app.html` only redirects to `/app`, so it cannot skip that). Signed in, the dashboard hides New shop (it shows **➕ Add a new shop** instead), the demo reset and the WhatsApp link tab (the keyboard skips it too, and its card only says whether Kaya's WhatsApp is linked), and shows **Signed-in devices** and **Log out** in its menu. For a live demo leave it `open`; for real shops set `WEB_LOGIN=required` together with `WHATSAPP_SIGNUP=code`.

To link or re-link Kaya's own number with `WEB_LOGIN=required`, the super admin signs in at `/admin` and, in the same browser, opens `/api/whatsapp/qr.png`, then scans it from Kaya's phone (WhatsApp → Linked devices). The code changes every few seconds, so reload the image if it doesn't scan; an empty answer means Kaya is already linked. Shops only see whether Kaya's WhatsApp is linked, never its QR code.

### Push notifications

With Firebase set up (`FCM_CREDENTIALS_FILE`, see [Settings](#️-settings)), the Android app gets notifications through Firebase Cloud Messaging. Firebase is used for nothing else: no Firebase login and no Firebase database. Without it push is off and everything works as before. With Docker, mount the key into the container read-only (for example `./fcm-key.json:/run/secrets/fcm-key.json:ro` under the app's `volumes`) and set `FCM_CREDENTIALS_FILE=/run/secrets/fcm-key.json`.

- **Registering.** After sign-in, and whenever Firebase gives the phone a new token, the app sends `POST /api/push/token` with `{"token": "...", "platform": "android"}` and its session (`Authorization: Bearer`). The token is kept for the session, which hears every shop of its number (a `shop_id` in the body must be one of them, `403 not_your_shop` otherwise). `DELETE /api/push/token` forgets it; the app calls it on logout, and the server drops it anyway when the session ends. Both answer `204`, `401 login` without a live session, and `400` for a bad token or platform.
- **What is sent.** Only to the owner's phones, for every shop the signed-in number owns (never one it only helps in), in the shop's language (`hi`, `en`, `kn`, `ta`; Hindi for any other):
  - the 9 pm summary, titled "📒 आज का हिसाब": "आज का हिसाब तैयार है। देखने के लिए खोलिए।", or "… ⏰ कुछ ग्राहकों का उधार 14 दिन से बाकी है।" on a day some customers have owed for 14 days. It goes on WhatsApp exactly as before, and when the owner is signed in on the app it also comes as a notification there; it is kept in the chat too.
  - a helper's entry, titled "✍️ नई एंट्री": "आपके हेल्पर ने खाते में एक एंट्री लिखी है।", at most once a minute per shop.
  - when the number is in more than one shop, each title ends with the shop's name, like "📒 आज का हिसाब · Balaji Kirana".
  - a new khata without a number: a silent data message (`kind` `need_phone`, `shop_id`, `customer_id`, no title or text) that lets the app look the name up in the phone's contacts. Nothing shows unless the app needs the owner to choose.
- **What is not sent.** A notification never names a customer or an amount: a phone's lock screen shows it to anyone. Like Kaya's chat, each title starts with an emoji. It only says that something is waiting, and tapping it opens the app, which shows the rest after sign-in. Its data carries the shop's id, so a phone signed in to several shops opens the right one.
- **Sending.** Notifications wait in a queue of 1,024 and four workers send them, each with a 10-second timeout, so a slow Firebase never holds up a WhatsApp reply. A full queue drops a helper's entry rather than wait; the 9 pm summary, sent after WhatsApp's, waits up to a minute for room. A token Firebase reports as `UNREGISTERED` or `NOT_FOUND` is deleted.

## 👥 Owner and helpers

A shop can have helpers: family or counter staff who write entries from their own phone into the owner's khata, on the same Kaya number.

1. The owner says **"Helper add karo"**. Kaya replies with a 6-digit code, good for 10 minutes. Asking again replaces it. On the dashboard the code shows in that reply until the page is reloaded; the saved chat only has `••••••`.
2. The helper sends that code to Kaya from their phone, on its own ("268271") or in a short message that says it is a code and has no other number but minutes ("mera code 268271 hai", or Kaya's message forwarded). A pin code is never taken for one. A number no shop knows joins as a helper, and so does one that only started a shop of its own (said hello first, setup not done, not marked paid): that shop is deleted, unless the number is in another shop too. If they said entries during that setup, Kaya first says they will be dropped and joins only when the code is sent again within 10 minutes, then asks them to say those entries again. A code of a suspended or admin-paused shop gets the off line and joins nobody. A customer or distributor a shop wrote to can join with a live code, but any other 6-digit reply of theirs ("100000") is passed on to the shop like their other replies. A number with a real shop of its own, or that helps in another shop, joins too and keeps that shop: Kaya's reply says how to go back ("Balaji Stores पे चलो"). A number already in this shop is refused ("ये नंबर पहले से इस दुकान में है"), and the code stays live for the right phone. A wrong, used or expired code makes no shop. After 5 wrong codes in an hour a number is told to try later; a shop's own numbers together get 20, and at most 10,000 numbers are tracked at once (past that, new numbers wait), so the limiter cannot grow without bound.
3. Kaya tells the owner on WhatsApp and in the chat: "98xxxx12 अब आपकी दुकान में हेल्पर है।"

The code is what joins the shop, so a mistyped number never gets the khata.

| A helper can | Only the owner can |
| --- | --- |
| Write credit and payments, open a khata for a new customer | Hear today's hisaab and get the 9 pm summary |
| Ask balances, dues and stock, and record stock in and out | Send reminders and orders (a helper is never offered one), and save customers' numbers in the app |
| Undo their own last entry | Undo someone else's entry, by naming it |
| | Add, list and remove helpers; pause and resume Kaya; change the language (setup and dashboard) |

A helper asking for an owner action gets "ये सिर्फ़ मालिक कर सकते हैं।" ("Only the owner can do that."). Kaya's open question belongs to whoever she asked, so a helper's "haan" never confirms the owner's order. Trial, due and suspension cover the whole shop: a suspended shop's helpers get the same off line, rate limited with the owner's messages, but each member gets their own off line, so a helper never uses up the owner's. The once-a-day "plan is over" line only goes to the owner. A sentence about an entry, an amount (in digits or words) or a customer ("helper ne galat likha, hata do", "Raju helper ko paanch sau udhaar diya") is never read as a helper command, while "last helper hatao" still removes a helper.

"Helpers dikhao" lists them as `98xxxx12`. "98xxxx12 ko hatao" removes one at once; "helper hatao" asks first ("98xxxx12 को हटा दूँ?", removed on "haan"), or asks which when there are several. A removed helper's next message goes to their other shop if they have one, or else is treated as a new number and starts its own shop (with `WHATSAPP_SIGNUP=code` it gets where to sign up instead); what they wrote stays in the khata with their number on it. A new code from the owner adds them back.

Every entry, action and message records which member it came from, and the dashboard API returns it as `written_by` (entries, actions) and `member` (messages): `member_id`, `role`, the owner's name, and the masked number. `GET /api/shops/{id}/members` lists members with masked numbers, `DELETE /api/shops/{id}/members/{memberId}` removes a helper (never the owner), and `GET /api/shops/{id}/state` includes `members`. The dashboard acts as the owner; like the other routes, these are scoped by shop id until there is a login.

## 🏬 More than one shop

One owner can run several shops from one WhatsApp number, up to 5, and the same number can also help in other people's shops. Each shop keeps its own khata, stock, helpers, chat and billing.

- **Add one.** "Nayi dukaan jodo" (or "ek aur dukaan kholni hai", "add a new shop") asks "नई दुकान जोड़ूँ?", and a haan makes the new shop and asks only its name: the language and the owner's name come from the first shop. A command without a shop's name counts only when the whole message is the command, so a remark like "pados mein nayi dukaan khuli" or "dusri dukaan se maal aaya" is an ordinary message. While the new shop is being set up, the shop commands still work and are never taken for its name, and a shop name like "Verma Stores" or "All in One Store" is never taken for a command. A name the number's shops already have is refused ("इसे अलग नाम दीजिए"). Until it has a name, "nahi" or switching to another shop takes the new shop back, and says how many entries said during its setup were not written. Asking for a new shop again during setup goes back to that shop. A sixth shop is refused: "एक नंबर पर 5 दुकानें तक हो सकती हैं।"
- **Switch.** "Balaji pe chalo", "Balaji General Store kholo" or "Balaji wali dukaan pe chalo" switches to that shop (a name on its own does not), and later messages go there until the next switch. "Dukaan badlo" switches to the other shop when there are two, or asks which when there are more ("कौन सी दुकान? 1. …, 2. …"), and the next message answers it with a name or a number.
- **Say it for one shop.** "Balaji mein Ramesh ne 100 diye" writes into Balaji's khata and switches to it, unless Balaji is suspended: then Kaya says so and the number stays where it was. A shop's name only counts when it is said in full (or without a last word like "Store" or "Kirana") and is followed by "mein", "pe" or "par"; one common word like "Apna" never matches, and a shortened name that is the open shop's customer ("Gupta" of "Gupta Kirana") is the customer, unless a shop word follows it. A number with one shop never has a shop's name taken out of its messages. When the model hears another shop named but the message reached this one, Kaya writes nothing and says how to switch first.
- **See them.** "Meri dukaanein" lists them, the open one first.
- **Always clear.** Every WhatsApp reply to a number with more than one shop starts with the shop's name in bold, like `*[Balaji General Store]*`, after the voice note's transcript. The owner's 9 pm summary comes as one message with a part for each shop, under its name.
- **Voice too.** A voice note goes through speech to text with the open shop, and is then switched like a typed message. It is saved in the shop it ends up in; a voice note that is itself a shop command is not kept, only its transcript.

With `WHATSAPP_SIGNUP=code`, a number already in a shop, as owner or helper, can still add one this way; a number in no shop signs up first. Signing in with Kaya's code from a number with several shops opens the one its WhatsApp messages go to now. A linked WhatsApp counts as one more shop of that number. Linking is per shop: an owner of two shops who links another number in one of them gets that shop's summary there and the other's on the sign-in number. A suspended shop still lets its owner switch away. Each shop pays on its own. An added shop starts its own trial when its setup is done, unless another shop the number owns is past its paid-until date or paused by the admin: then it starts due. A helper removed from a shop who is still in another one is told on WhatsApp where their messages go now. These commands only work on WhatsApp; the website and the app have their own switcher (below). The super admin table tags a shop whose owner's number owns more than one ("2 shops on this number").

### On the website and in the app

One sign-in covers every shop of the number: there is no second OTP to open another one.

- **Which shop?** After the OTP, a number with one shop opens it. With two or more, a list asks which to open, with each shop's name, the role there (Owner or Helper), **WhatsApp par khuli** on the shop WhatsApp messages go to now, and **Switched off** on a suspended one. The device remembers the choice (the website in its own storage, the app in its session) and opens it next time while the number is still in it; logging out forgets it.
- **Switch.** The shop's name at the top opens the same list; picking one opens its khata at once. The role follows the shop: owner-only items (the summary, chat with Kaya, saving numbers from contacts) show only in a shop the number owns. Switching on the dashboard never moves WhatsApp, and switching on WhatsApp never moves the dashboard.
- **Add one.** **➕ Add a new shop** (in the ⋯ menu and the switcher on the website, in the switcher and Settings in the app) asks only the name. **Create shop** makes it with the language and owner's name of the number's open (or first) owned shop, opens its empty khata with a first tip, and Kaya tells the number on WhatsApp in the shop's language ("🏪 नई दुकान *Balaji Kirana* जुड़ गई! …"), without moving WhatsApp's open shop. A number that only helps elsewhere can add one; it becomes its owner. Up to 5 owned shops ("5 से ज़्यादा दुकानें नहीं जोड़ सकते"); a name is required, at most 60 letters, without symbols like `< > { }` or a link, and not one the number already has. Closing the popup makes nothing.
- **Taken out.** A number removed from a shop loses it from the list at once; a page or app still open in it is told and moves to the number's other shop, or the list.

| Route | Does |
| --- | --- |
| `GET /api/auth/shops` | `{"shops": [...], "owned": 2, "max_owned": 5}`: each shop (as in `GET /api/shops`) with `role` and `whatsapp_active` |
| `POST /api/auth/shops` | `{"name": "Balaji Kirana"}` makes a shop; `201` with the new shop, `400 name_empty` / `name_long` / `name_bad`, `409 name_taken` / `too_many_shops`, `429 too_many` past 10 a number in an hour |
| `?shop={id}` | on `/api/me`, `/api/auth/sessions` and the WhatsApp link calls, the shop open on the device; `403 not_your_shop` when the number is not in it |

## 💳 Trial, due and paused shops

There is no payment gateway yet. Every new shop starts on a free trial (`TRIAL_PERIOD`, 30 days by default), and a super admin marks a shop as paid by hand on the [admin page](#️-super-admin).

- **Trial / active:** Kaya works as usual.
- **Due** (paid time is over): Kaya still works, and once a day (IST) adds one line to a reply or the 9 pm summary, like "आपका प्लान खत्म हो गया है, 7 दिन में सर्विस रुक जाएगी।" A shop that is paid and then falls due again the same day (only the admin's "make overdue" can do that) gets the line again, so the owner hears about the new due date.
- **Suspended** (`GRACE_PERIOD` after it fell due, 7 days by default, or paused by the admin): Kaya only replies "सर्विस अभी बंद है। दोबारा चालू करने के लिए एडमिन से संपर्क करें।" She writes nothing and finishes no open question, voice notes are answered before any speech to text (and a dashboard recording is not kept), and the 9 pm summary and queued reminders are held. The dashboard's language switch and helper removal answer `403 suspended` with the same line, as those words do on WhatsApp. The khata is kept.

Marking a shop paid (30 days from the admin page) counts from:

- **Now, during a trial.** A trial is free access, not paid time, so the days left in it are not added on.
- **The end of its paid time, for a paid shop paying early or a due shop in its grace.** So paying early loses nothing, and the grace days are not free.
- **Now, once it was suspended.**

Paying does not lift an admin pause: that stays until the admin lifts it. Reminders held while a shop was suspended are dropped when it pays, or when the admin lifts the pause, so no old balance goes out late.

The status is worked out from `paid_until` on every read and shows on each shop as `billing` (`status`, `paid_until`, `days_left`) in `GET /api/shops/{id}/state`. It is separate from the owner's own "ruk jao" / "chalu karo", so no owner message can lift it. The demo shop is never billed.

Both periods take `30d` or a Go duration of at least a second (anything shorter or unreadable gives the default), so a live demo can run with `TRIAL_PERIOD=2m GRACE_PERIOD=2m`. A shop exactly at the end of its grace still counts as due, both on the dashboard and when it is marked paid. Use demo periods only on a demo database: `GRACE_PERIOD` applies to every shop at once, including ones that fell due before a restart. Shops that existed before billing always start on the default 30 day trial, whatever `TRIAL_PERIOD` is.

## 🛡️ Super admin

`/admin` is a separate page for whoever runs Kaya: every shop in one table, live, with its billing.

- **Off until you set `ADMIN_PASSWORD`.** Without it `/admin` only says how to turn it on, and every `/api/admin/*` call answers 404.
- **Login.** The password is compared in constant time. A good login sets an HMAC-signed `HttpOnly`, `SameSite=Strict` cookie for 12 hours, signed with `ADMIN_SESSION_KEY` (or a random key per start when it is unset; the app warns when it is shorter than 32 bytes). Behind https the cookie is `Secure` and named `__Host-kd_admin`, so no other page can set it.
- **Wrong passwords.** Each client gets five free tries. After that every try waits 1 second, then 2, 4 and so on up to a minute after the last one, so the right password still works after a short wait. A try is checked and counted in one step, so a burst of parallel tries gets no more. A client is one IPv4 address, one IPv6 /64, or every loopback address together. At most 10,000 clients are tracked; new ones past that share one slowed-down bucket, which a good login from it clears. Failures write the first five audit lines per client, then every tenth, and at most 50 an hour in all.
- **Behind a tunnel.** ngrok or cloudflared send every visitor from one address, so without help they would all share one set of tries. Set `TRUST_PROXY` to the exact address the tunnel connects from, and the client is read from the last `X-Forwarded-For` entry (the one the tunnel added). Anything else in that header is ignored, and with `TRUST_PROXY` unset it is never read.
  - **Only the tunnel may reach that address.** Whoever connects from a trusted address picks their own client address and gets fresh tries, so with `TRUST_PROXY` set the app must be reachable from that address only through the tunnel. There is no shortcut for whole private networks.
  - **App and tunnel on one machine, without Docker** (`go run ./cmd/dukaan`, ngrok or cloudflared pointed at `localhost:3000`): `TRUST_PROXY=127.0.0.1` (or `loopback`, which adds `::1`). Visitors on your network still connect from their own addresses and are limited as usual.
  - **With Docker Compose:** connections from the host reach the container from Docker's gateway address, not `127.0.0.1`, and on Docker Desktop so do connections from the rest of your network. So publish the port to this machine only, by changing `"3000:3000"` to `"127.0.0.1:3000:3000"` under `app` in `docker-compose.yml` for this setup, and set `TRUST_PROXY` to the gateway address. To find it, log in once through the tunnel before setting `TRUST_PROXY`: the `admin@…` on that line of the audit log is the address to use (for example `172.18.0.1`). The default compose file keeps `"3000:3000"`.
- **Logout.** There is one admin, so logging out ends every admin session, in every browser, and closes their live streams. The logout time is kept in the audit log, so it still holds after a restart with the same `ADMIN_SESSION_KEY`. A new session is always stamped after the last logout, so logging in again at once, or on a machine whose clock is a little behind the one that logged out, still works; a logout also ends sessions stamped ahead of this clock that it has seen. A clock a whole session (12 hours) behind the last logout is refused with `clock_behind`, naming that logout time. The cutoff is the latest logout in `admin_audit`, so a logout line written by a clock far in the future keeps every login out until the clock passes it or that line is removed. Changing the password also ends every session. An open live stream checks the session on every message and every 20 seconds, so it also ends when the session expires. If the logout cannot be written to the audit log, the sessions still end at once, and the page says the logout was not saved, because they could come back after a restart.
- **The table.** Name, owner, phone (masked like `98xxxx12`, click for the full number), joined, last active (the owner's last message), entries in the last 7 days, billing status with plan and days left or the suspension date, paused by the admin, in setup, the demo flag, and how many shops the owner's number owns when more than one. Sort by a column and filter by status. Counts at the top leave out the demo shop.
- **Actions.** Mark paid (30 days, counted as in [Trial, due and paused shops](#-trial-due-and-paused-shops)), make overdue and make suspended (to show billing in a demo), and pause or resume. Each asks first and shows its result in the row. The demo shop's are disabled and refused by the server.
- **Live.** A shop that messages Kaya for the first time shows up at once, and rows update on every message and billing change. These rows go over their own stream, `/api/admin/events`, which needs the admin login; the shopkeeper stream never carries them.
- **Audit log.** Every login, logout and action is written to `admin_audit` and the last 50 show at the bottom, including an action on a shop id that does not exist (`refused: not found`). The action and its audit line are separate writes (the shop's own role never touches the log), so if the audit write fails the action still stands and the row says it was not written to the audit log.
- **Cross-site calls are refused.** Every change must come from the admin page itself (`Sec-Fetch-Site: same-origin`, or an `Origin` matching the host). Every `/api/admin/*` answer carries the page's own headers (no framing, `nosniff`, no caching), and `HEAD` counts as a read.

## 🧱 Limits

The server refuses what no real shop sends, so one page or script cannot fill the disk or memory:

| What | Limit | Past it |
| --- | --- | --- |
| A JSON body (`say`, `lang`, `/api/tts`, `pair-code`) | 16 KB | `413 too_large`, nothing saved |
| A recording (`say`, `voice`) | 4 MB, and only an audio type (`audio/webm`, `audio/ogg`, `audio/mp4`, `audio/mpeg`, `audio/wav` and a few aliases; none or `application/octet-stream` is read from the file name) | `413 too_large` or `415 not_audio`, nothing saved and no speech to text |
| A shop's recordings | 30 MB in any 24 hours, each kept 30 days | a voice note is not heard (`429 audio_quota` on the dashboard, a "voice notes are used up" reply on WhatsApp); typed or browser-heard text is still written, without its recording |
| A message kept in the chat | 600 characters (the rest is cut to "…", and Kaya says it was too long) | |
| Text read out by `/api/tts` | 2000 characters | `413 too_large` |
| Open live streams (`/api/events`, `/api/admin/events`) | 50 per client, 500 in all | `429 too_many_streams`; the dashboard tries again |
| The voice cache | 300 lines and 32 MB; a line over 1 MB is not cached | the oldest lines go first |

Recordings are served only as audio, with `X-Content-Type-Options: nosniff`, a sandboxing `Content-Security-Policy` and a file name, so a file that is not audio can never open as a page on Kaya's site. `/healthz` answers `ok` only while the database answers (503 otherwise), which Docker's health check uses. When the database cannot be reached the API answers `503 unavailable`; no database or internal error text ever goes to a page, only to the log.

## ⚙️ Settings

All optional. See [.env.example](.env.example).

| Variable | Default | Purpose |
| --- | --- | --- |
| `GROQ_API_KEY` | not set | Whisper speech to text and LLM understanding |
| `GROQ_STT_MODEL` | `whisper-large-v3-turbo` | Speech model |
| `GROQ_LLM_MODEL` | `openai/gpt-oss-120b` | Understanding model |
| `GROQ_LLM_FALLBACK` | `openai/gpt-oss-20b,llama-3.3-70b-versatile` | Tried in order when the main model is rate limited or down; a model named twice is tried once |
| `ELEVENLABS_API_KEY` | not set | Spoken replies and WhatsApp voice notes |
| `ELEVENLABS_VOICE_ID` | a stock voice | Voice to use |
| `ELEVENLABS_MODEL` | `eleven_flash_v2_5` | Voice model. Flash is the cheaper tier and reads no audio tags; `eleven_v3` or `eleven_v4` take the style tag |
| `ELEVENLABS_STYLE_TAG` | `[warm, friendly]` | How Kaya should sound (v3/v4 only) |
| `ELEVENLABS_WARM_EQ` | `true` | Soft EQ that tames sharp highs (ffmpeg) |
| `WHATSAPP_ENABLED` | `false` | Link WhatsApp from the dashboard |
| `WHATSAPP_OWNER_PHONE` | not set | Owner number that maps to the demo shop |
| `WHATSAPP_SIGNUP` | `open` | `open`: any number that messages Kaya starts a shop. `code`: a new number signs up on the website or the app with the code Kaya sends it, or joins with a helper code or a link code. Any other value stops the start |
| `WEB_LOGIN` | `open` | `open`: the dashboard can open any shop. `required`: the website and the app sign in with the code Kaya sends on WhatsApp and see only their own shop (see [Staying signed in](#staying-signed-in)). Any other value stops the start, so a typo never leaves it open |
| `SIGNUP_URL` | not set | Where a number that belongs to no shop is sent to sign up (the app's download link, like `https://your-host/kaya.apk`) with `WHATSAPP_SIGNUP=code`; left out of the reply when empty |
| `APK_FILE` | not set | The Android app's `.apk` file, offered for download at `/kaya.apk`; that path answers 404 when unset |
| `DEMO_DISTRIBUTOR_PHONE` | not set | Real number that receives Gupta Traders' orders |
| `DEMO_CUSTOMER_PHONE` | not set | Real number that receives payment reminders |
| `SUMMARY_TIME` | `21:00` | Daily spoken summary, IST (`9:00` works too). The first-entry message tells the owner this time |
| `TRIAL_PERIOD` | `30d` | Free time for a new shop (`30d`, or a Go duration like `10m`) |
| `GRACE_PERIOD` | `7d` | How long a due shop keeps working before it is suspended. A period that does not read is logged as a warning and the default is used |
| `ADMIN_PASSWORD` | not set | Turns on the [super admin page](#️-super-admin) at `/admin` |
| `ADMIN_SESSION_KEY` | random per start | Signs the admin login cookie, so a login survives a restart. Use 32 bytes or more |
| `FCM_CREDENTIALS_FILE` | not set | Path to the Firebase service account's JSON key; turns on [push notifications](#push-notifications) to the Android app. Keep the file on the server only, never in git |
| `FCM_PROJECT_ID` | the key's project | The Firebase project id. Set alone, the server's default Google credentials are used instead of a key file |
| `TRUST_PROXY` | not set | Behind ngrok, cloudflared or another proxy: the exact address it connects from (`127.0.0.1`, `loopback`, or addresses and CIDRs), so admin logins are limited per real client. The app must then be reachable from that address only through the proxy; see [Super admin](#️-super-admin) |

## 🔒 Keeping shops apart

Every shop lives in one shared database, so Postgres itself keeps them apart with row-level security, on top of the `shop_id` filter in every store query.

- **Two roles per database.** On start the app creates `<database>_app` and `<database>_system` (for the Docker setup, `dukaan_app` and `dukaan_system`), both `NOLOGIN` with no `BYPASSRLS`, and makes the database user a member of both without inheriting them. They are named after the database, so two installs on one server never share them. If roles with those names already exist and can log in, are superusers or have `BYPASSRLS`, the app refuses to use them.
- **Two policies per table.** `shops` and every table with a `shop_id` have row-level security turned on and forced, with:
  - `shop_isolation` for the app role: a row is visible and writable only when its `shop_id` (for `shops`, its `id`) equals the `app.shop_id` setting. With no shop set nothing is visible, and a write with another shop's id is refused.
  - `system_access` for the system role: every row, so cross-shop access is spelled out table by table.
- **Per-call scope.** Each store call runs in a transaction that switches to the app role and sets `app.shop_id` for that transaction only, so a pooled connection never carries a shop into the next request.
- **Cross-shop calls.** A few calls run as the system role: finding a number's shops and switching its open one, finding which shops saved a number as a customer or distributor and wrote to it in the last 30 days (it returns only shop ids, row ids and whether the shop wrote in the last 72 hours; names are then read inside each shop), whether a number belongs to any member (a yes or no), a contact's which-shop state in `contact_state`, joining a shop with a helper code, listing shops (dashboard, summaries and suspended shops), creating a shop, the demo seed and reset, linking a phone, the reminder queue, starting trials for shops from before billing, and the super admin's table of shops and audit log.
- **Not shop tables.** `admin_audit` has a `shop_id` but belongs to no shop, so it is left out of the shop policies: the app role has no grant on it, and the system role can only add and read lines. `contact_state` belongs to no shop either: the app role has no grant on it, and only the system role reads and writes it.
- **Narrow grants.** The app role can read `shops` but update only `name`, `owner_name`, `lang`, `onboarded`, `lang_soon_at`, `paused` and the billing columns, never `is_demo`, `phone` or `id`, and it cannot create or delete shops. On `shop_members` it can only read and set `removed_at`, so it can remove a helper but never add a number, change a role or move a member; members are added as the system role.

The policies are in [`internal/db/rls.sql`](internal/db/rls.sql), the roles in [`internal/db/roles.sql`](internal/db/roles.sql). Start-up leaves policies that are already right alone, so it takes no table locks once they are in place. It puts back a policy that was changed and drops any other permissive policy on a shop table, since an extra one could only let a shop see more. Restrictive policies are kept, because they can only narrow what is visible.

Setup notes:

- **Postgres 16 or newer.** The app checks at start and stops with a clear error on an older server.
- **Database user.** The Docker setup connects as a superuser, which is all this needs. A database user with `CREATEROLE` (as on most managed Postgres) also sets itself up. Any other user needs a superuser to run, once: `CREATE ROLE <db>_app NOLOGIN; CREATE ROLE <db>_system NOLOGIN; GRANT <db>_app, <db>_system TO <user> WITH INHERIT FALSE;`. Without that the app stops at start and says so, instead of running without the policies.
- **Other logins.** When the app's login owns the database, start-up revokes `CONNECT` on it from `PUBLIC`, so another install's login on the same server cannot get in. A monitoring or backup user then needs `GRANT CONNECT ON DATABASE <db> TO <user>;` (and its own read grants). A superuser pointed at a database it does not own leaves `CONNECT` alone.
- **Renaming the database.** The roles follow the new name on the next start. The old `<old>_app` and `<old>_system` are left behind with no grants in the renamed database, so they see 0 rows. Drop them with `DROP ROLE <old>_app, <old>_system;`.

### What this does not cover

- **Who is asking.** With `WEB_LOGIN=open` (the default, for the demo) the web API takes the shop id from the URL and `GET /api/shops` lists every shop, so anyone who can reach the dashboard can open any shop. Owners' WhatsApp numbers are masked there (`98xxxx12`), like helpers'. With `WEB_LOGIN=required` the website and the app sign in with WhatsApp and see only their own shop (see [Staying signed in](#staying-signed-in)); the [super admin page](#️-super-admin) has its own login. Row-level security only stops a query that forgets its shop filter from reading or writing another shop.
- **SQL injection.** The app's login can leave the app role with `RESET ROLE`, so row-level security is no defence against injected SQL. Every query is parameterised.
- **Links between shops.** A row can still point at another shop's customer or product by id. The store checks this on every write, and composite foreign keys will make Postgres check it too (a separate change).

## 📱 Android app

A native app in [`android/`](android/): Kotlin, Jetpack Compose and Material 3, talking to the same Go server as the dashboard and WhatsApp.

It follows the website's design: the same green, haldi and udhaar-red tokens as `app.css`, the Anek fonts in each script (bundled in `res/font`, with their SIL Open Font License in `res/raw/anek_ofl.txt` and under **Fonts and licences** in Settings), and the sign-in page's scene of a mic, sound bars and a khata page with a tick. The app is light only.

- **Splash:** the sign-in page's scene played once on the deep green panel: the mic listens, the sound bars move, the khata page arrives with its lines, ₹ and a tick, and "You speak. Kaya writes." rises below. Later opens play a short version, a tap skips it, and with animations turned off in Android settings it shows the last frame.
- **Language:** हिंदी, English, ಕನ್ನಡ or தமிழ் on first open, as four tiles each in its own script, picked from the phone's language; the heading switches to the tapped language at once. Every screen is in all four (`res/values`, `values-hi`, `values-kn`, `values-ta`; a test checks none is missing a string), Settings and the sign-in page can switch it, and sign-up sends it as `lang`.
- **Signing in with an OTP:** the website's layout: the green panel with the scene on top, then the number. Type a mobile number (10 digits from 6 to 9, with or without +91) and tap **Send OTP**: Kaya sends a 6-digit OTP to that number on WhatsApp (`POST /api/auth/otp/start`). The OTP screen has six boxes over one field, so typing, **Paste** (it keeps only the digits, Devanagari ones too) and the keyboard's suggestion of the code (the field is marked as an SMS OTP for autofill) all work; six digits sign in by themselves (`POST /api/auth/otp/verify` with `client: app` and the phone's name). **Send the OTP again** counts down from the server's `resend_after`, and a `wait` answer counts down its `retry_after`; **Change number** goes back. Every error in the API table has its own line in all four languages: a wrong number, an OTP asked for too soon, too many OTPs, Kaya busy, Kaya's WhatsApp off, an OTP that could not be sent, a short OTP, a wrong one with the tries left, too many wrong tries, an expired one, a sign-in without a session, no internet and a server error. The session is saved as before.
- **Chat with Kaya on WhatsApp:** after signing in, only an owner whose shop has no WhatsApp yet (the server's `link_whatsapp`: never chatted on WhatsApp, no linked number) sees this step; everyone else, and every helper, goes straight to the khata. The button asks for a link code (`POST /api/auth/whatsapp/link-code`) and opens its `wa_link`, with the line typed in the shop's language. With both WhatsApp and WhatsApp Business installed the app asks which one and opens it by package (`com.whatsapp` or `com.whatsapp.w4b`, listed under `<queries>` in the manifest); with one it opens that one, and with neither the link opens in the browser. **Open my khata** skips it.
- **Home:** a khata page: the shop's total due large, then today's credit in red and payments in green, the khata (customers with initials, balances, 14+ day dues), the ledger, the stock and the chat with Kaya, from `GET /api/shops/{id}/state`. It reloads live from `/api/events`, so an entry from WhatsApp or the website shows within a second; a dropped stream reconnects after 2 seconds, waiting longer up to 30 while the server is away, and a refused one (401, 403) stops. The big mic at the bottom is the main action (the keyboard button beside it types instead): with `GROQ_API_KEY` on the server the note goes to `/voice` as `.m4a`, and without it the phone's own speech recognition turns it into text for `/say`, like the dashboard does in the browser.
- **Stock**, a tab like the website's: every product with its stock (in packs where it has them, like "1 bori 48 kilo"), a bar, its distributor (or "No distributor yet"), the level it is reordered at and how much one order brings (`reorder_qty_text`). A product is low at or under its reorder level and out at zero, as on the website; low ones come first, and the tab and the top of the list show how many are low. Under them, **Goods on the way** (माल आना बाकी) has **Came** and **Remove** for each awaited order, calling the website's `POST /api/shops/{id}/goods/{orderId}/came` and `/drop` (helpers too); Remove asks first in Kaya's own dialog, both buttons wait while one is sending, Kaya's answer shows like any reply, an error shows as a message, and the list reloads. Recent orders follow, their status as plain text with a mark (✓ Sent on WhatsApp), not a button. With no products the tab shows the website's hint ("Say “atta is running out”…"). It refreshes live and with pull to refresh, like the khata.
- **Customer numbers from contacts** (owner only). Once after sign-in, the owner sees one screen on why Kaya wants contacts ("Only that customer's number is saved; the rest of your contacts never leave the phone."), then Android's question for `READ_CONTACTS`, with **Allow** and **Abhi nahi**. Matching happens on the phone: the phone book is read with `ContactsContract` on a background thread, kept in memory only, never logged, written or uploaded, and each request sends one number for one khata. When a khata is made, the server's silent `need_phone` push names it; the app acts only if it is signed in to that shop as its owner and contacts are allowed. Exactly one contact that fits: the number is saved with no question. Several: a notification with a button per contact (its name and `98xxxx12`, at most two) and **None of these**, and tapping it opens the full list. None: nothing happens, and WhatsApp asks at the first reminder. Names match across scripts (रमेश is Ramesh), without honorifics (ji, bhaiya, didi, akka…) or "wala", with trade words read as one (doodh is milk), and by sound (Sharma, Sharmaa and Sarma). Numbers are read as ten-digit mobiles (`+91`, `0`, spaces and dashes dropped); landlines are skipped, and a contact with two mobiles counts as two choices. A number another khata already has is refused, naming that khata.
- **Settings** has **Let Kaya see contacts**, On or Off, with **Allow** while it is Off. **Allow** shows Android's question while it still can, and after two refusals opens the app's page in the phone's Settings with the hint "Permissions → Contacts → Allow". The state is read again whenever the app comes back. While some khatas have no number and contacts are off, Home shows "3 khatas ke number nahi hain. Contacts allow karo, Kaya khud bhar degi."; tapping it is **Allow**. Allowing later matches every khata without a number in one go: single fits are saved, and the rest are shown as one list to choose from. Turning contacts off shows Off and stops matching; saved numbers stay. For Play, the data safety form declares contacts as collected (only the chosen customer's number), used for app functionality and not shared; the privacy policy says contacts are matched on the phone, only khata customers' numbers are stored, and a number is deleted with its khata.
- **Settings:** the shop and your role, language, logged-in devices (helpers' devices are tagged, and any other device can be logged out), for the owner **Kaya on WhatsApp** (the linked number as "Shop WhatsApp: …0061" with **Unlink**, as on the website, and **Chat with Kaya on WhatsApp** to link again or move to another number), logout after a confirmation that says Kaya will send an OTP to sign in again, the font licence, and (debug builds only) the server URL.

The session is kept with DataStore, encrypted with an AES key in the Android Keystore, and never logged. The app sends it as `Authorization: Bearer` on every call, `/api/events` included.

### Build and run

Needs JDK 17 and the Android SDK (platform 36). With Homebrew:

```bash
brew install openjdk@17 android-commandlinetools
export JAVA_HOME="$(brew --prefix openjdk@17)/libexec/openjdk.jdk/Contents/Home"
export ANDROID_HOME="$(brew --prefix)/share/android-commandlinetools"
yes | sdkmanager --licenses
sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0"

cd android
./gradlew test assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

Android Studio also opens `android/` as it is.

**Which server.** Start the Go server on your computer (`docker compose up --build`), then:

- **Emulator:** the debug app uses `http://10.0.2.2:3000`, which is the computer's `localhost`.
- **A real phone** on the same Wi-Fi: open Settings in the app and set the server to `http://<your computer's LAN IP>:3000` (on a Mac, `ipconfig getifaddr en0`). Or build with it: `./gradlew assembleDebug -Pkaya.serverUrl=http://192.168.1.20:3000`.

Plain `http://` works in debug builds only (`app/src/debug/res/xml/network_security_config.xml`); a release build needs `https://`, set with `-Pkaya.serverUrl=https://…`.

### Signing in for real

A plain build uses the server's sessions API (`session` from `/api/auth/otp/verify`, `/api/me`, `/api/auth/sessions`, `/api/auth/logout`):

```bash
./gradlew assembleDebug -Pkaya.serverUrl=http://192.168.1.20:3000
```

- A right OTP's answer carries `"session"`; the app keeps it and sends it as `Bearer`. An answer without it does not sign in: the app says so and asks for a new OTP. A `401` from the sign-in calls themselves is about the OTP, not the session, so it never logs anything out.
- When Home opens it asks `/api/me`, so a session ended from another device is noticed even with `WEB_LOGIN=open`. A 401 from any call made with the current session forgets it on the phone and goes back to the login screen, with nothing to go back to.
- **Logged-in devices** lists `/api/auth/sessions` and can end any of them; **Logout** calls `/api/auth/logout` and forgets the session even when the server cannot be reached.
- With `WEB_LOGIN=required`, another shop's routes answer `403 not_your_shop`, which Home shows as a message.

**Checking the signed-in screens without an OTP** (debug builds only): make a session for a test shop on the server (a `sessions` row whose `token_hash` is the SHA-256 hex of `kaya-session:<token>`, with `client` `app`), then hand the token to the app through its private storage, which only `adb shell run-as` can write and only for a debuggable build:

```bash
adb shell "run-as com.kayadukaan.app sh -c 'mkdir -p files && echo <token> <shop id> <member id> owner > files/debug-session'"
```

The next time a screen opens, `DebugSessionProvider` (in `app/src/debug`, so not in a release build) signs in with it and deletes the file.

With `-Pkaya.sessionsApi=false` the app uses `MockSessionRepository` instead, for tests and for an older server without the sessions API: the sign-up still runs for real, the session is made up on the phone and never sent to the server, **Logged-in devices** shows only this phone, and **Logout** only forgets it here.

### Push notifications

The app gets notifications through Firebase Cloud Messaging, used for push only (no Firebase login, no Firebase database). It needs the Firebase project's `android/app/google-services.json`, which is a secret: it is in `.gitignore` and never committed. Without it the build applies no Google services plugin, Firebase stays off, and the app works as before with no notifications and no permission question, so CI and fresh clones build as they are.

- **Registering.** While signed in with a real session (`-Pkaya.sessionsApi=true`), the app sends the phone's token to `POST /api/push/token` when the session starts or the app opens, and again whenever Firebase hands out a new one. **Logout** first calls `DELETE /api/push/token`; the server also drops the token whenever the session ends, so a phone that was signed out elsewhere stops getting notifications too.
- **Channels.** "Daily summary", "Helpers' entries" and "Customer numbers", named in the app's language and renamed when it changes.
- **Permission.** On Android 13 and later, the owner is asked once, a couple of seconds after Home first opens, with a short note on what Kaya will send and that names and amounts never show on the lock screen. "Not now" is remembered. Helpers get no notifications and are never asked.
- **Tapping** a notification opens the khata (Home), from any screen. The server names the screen in the notification's `screen` data; an unknown one opens nothing.

To turn it on: in the Firebase console, add an Android app with the package `com.kayadukaan.app`, download its `google-services.json` into `android/app/`, and build. The server needs the project's service account key (see the server's `FCM_CREDENTIALS_FILE`).

### Tests

```bash
cd android && ./gradlew test
```

JVM tests for phone numbers, the OTP sign-in state machine (the number, the OTP screen, every error in the API table with the tries left, the resend countdown and a server's wait, a daily cap that never counts down for hours, six digits verifying on their own, a pasted line cleaned, one check at a time, change number dropping a late answer, and the WhatsApp step only for an owner whose shop has no WhatsApp), parsing of every response the app reads, the OTP requests and the link code against a fake server (a 401 from signing in never logging out, one from the link code doing so), picking WhatsApp or WhatsApp Business, the real session repository (Bearer, 401, devices, logout, link code, unlink) and the live stream (Bearer, reconnects, refusals) against a fake server, the mock session repository, registering and unregistering the push token (Bearer, the shop, nothing sent when signed out, with a mock session or with push off, logout dropping it first) against a fake server, the four languages, and money formatting, Home reloading when the screen comes back, matching khatas to contacts (Devanagari and English, honorifics, wala, doodh as milk, a contact with two numbers, ten-digit numbers and landlines skipped), the customer number calls, one fit saved with no question, several sent nowhere until one is tapped, none sending nothing, every khata matched in one go after allowing, nothing read or sent without the permission, no request carrying more than one number, the Allow button opening Settings after two refusals, the need-number push, the Home nudge counting khatas without a number for the owner only, the stock tab's rules (low at or under the reorder level, out at zero, low first, the bar, quantities like the website), and Came and Remove against a fake server (the right route, Remove only after the confirm, one call per order while sending, a helper allowed, an order no longer awaited, server errors and a suspended shop).

## 🗂️ Project layout

```text
cmd/dukaan/        wiring, WhatsApp handling (members, helper codes, routing to one of a number's shops, customers' and distributors' replies), the 9 pm summary job
internal/
  nlu/             Devanagari, Kannada and Tamil transliteration, spoken numbers, name matching, built-in parser, LLM parser
  agent/           the conversation, confirmation flows and every reply line (Hinglish, Hindi, English)
  push/            Firebase Cloud Messaging notifications to the Android app, and their queue
  billing/         trial, due and suspended status, worked out from paid_until
  limits/          the caps on amounts, counts and totals that the parsers and the store share
  units/           kilo, gram, dozen and pack sizes: converting, and saying "1 bori 48 kilo"
  store/           Postgres queries and the demo seed
  db/              the schema, roles and row-level security policies
  groq/            Whisper and LLM client
  voice/           ElevenLabs text to speech and WhatsApp voice notes
  wa/              WhatsApp linked device
  web/             the API, server-sent events, the landing page and dashboard (static/) and the super admin page (admin/)
e2e/               browser tests for the live dashboard
eval/              the parser accuracy eval: 126 of our own test sentences and a runner behind the accuracy build tag
android/           the Android app (Kotlin, Jetpack Compose)
docs/              screenshot, README art and the future scope (FUTURE-SCOPE.md)
```

### Tests

```bash
go test -race ./...
```

Add Postgres to also run the agent end to end against a real database. Each test creates and drops its own database:

```bash
KD_TEST_DB='postgres://postgres:pg@localhost:5432/postgres?sslmode=disable' go test -race ./...
```

Lint and vulnerability checks, as CI runs them:

```bash
gofmt -l . && go vet ./... && golangci-lint run && govulncheck ./...
```

The parser eval scores the built-in parser, and with `KD_TEST_DB` the agent's decisions, over our own test sentences in five languages. It only reports and is not part of `go test ./...`; see [eval/README.md](eval/README.md) and the latest numbers in [eval/RESULTS.md](eval/RESULTS.md):

```bash
go test -tags accuracy -count=1 -v ./eval
```

- `internal/store` (with `KD_TEST_DB`): join codes (wrong, used, expired, replaced, a number already in the shop keeping the code live), one number owning and helping in several shops and switching between them, removing a helper (never the owner, never across shops, the number freed, their entries still attributed), the app role unable to add or change members, a helper's undo reaching only their own entries, and row-level security on every table: a shop sees and changes only its own rows, no shop sees nothing, writes with another shop's id are refused, a shop cannot change its own `is_demo` or `phone`, the system role sees every shop, pooled connections never keep a shop, and only `scope.go` touches the pool. Amounts and counts outside the caps refused by the store and the database, sums held at their bound instead of overflowing, an old entry above the cap undone on the next start, and MarkPaid agreeing with Derive at the exact end of the paid time and of the grace. Also: one shop's shared transaction keeping all or nothing, the shop lock lease waiting for its holder, lapsing after a dead instance and staying behind row-level security, a helper code keeping a started shop's held entries until the number agrees to drop them, and a demo reset keeping the stage phones.
- `internal/db`: how role names are cleaned from database names, the Postgres 16 check, and (with `KD_TEST_DB`) migrate twice without remaking policies while repairing changed or extra ones, on a database from before row-level security, owner rows for shops from before members (as a superuser and as a `CREATEROLE` owner, run twice), as a `CREATEROLE` owner, without the roles, refusing roles that can log in or bypass, revoking connect only as the owner, and two databases on one server that cannot reach each other. A query behind a held lock timing out while a start waiting on another start's migrate does not, and a wrong password or missing database stopping the start at once.
- `internal/billing`: trial, due and suspended status at fake times, and reading `30d` / `10m` periods, with anything under a second giving the default.
- `internal/agent` (with `KD_TEST_DB`): the agent end to end, including an "Ok" or 👍 after the 9 pm summary or to an order question sending nothing and asking again until a "haan" (with either parser), every Haan button still sending, an "ok" still opening a new khata, an ok with nothing open getting a short okay (no emoji in the voice), due warnings once a day, huge and unclear amounts and counts asked again and never saved, a suspended shop writing nothing, paying to come back, the demo shop never being billed, every intent the parser can return other than `onboard` and `unknown` getting its own answer, an open question of a kind Kaya does not handle being dropped, at most 20 entries held during setup, a right code tried again after making its shop failed finishing that shop as a new one, in the app's language, and the shop commands the model reads (switching, listing, the dashboard pointing to WhatsApp, an entry for another shop written nowhere). Also: a name two khatas share ("Ramesh") always asked about even when the model picks one, goods the shop does not keep answered as not in stock when asked about or sold, and added when ordered or when they come, a named distributor added or used for one order, the distributor and number questions, no order sent without "haan", awaited goods added to stock once (now, later by WhatsApp or the stock tab, or with what came short) and put back by undo, an entry never kept without its undo record (when the record fails, and when a turn is cut), an order the shop could not save never sent, and two instances on one database using up one "haan" once. With the parser first: a plain entry written without asking the model and marked `built-in`, a shared name still sent to the model and still asked about, every line going to the model when the parser-first switch is off, and an "ok" read by the parser still sending nothing until a "haan".
- `internal/nlu`: the built-in parser on real shop phrases, a bare ok (in Hinglish, Devanagari, English, Kannada, Tamil or as 👍) read as an ack and a clear haan or a Haan button as a yes by both parsers, a model's yes to a bare ok turned into an ack, spoken numbers in Hindi, English, Kannada and Tamil, Kannada and Tamil sentences for every main intent in script and roman, a misread Kannada or Tamil model amount being dropped, paise, lakh and hazaar together, signs, exponents and numbers past the cap on both parsers, Devanagari, helper phrases and join codes, shop commands (and distributor names, orders, summaries and remarks about a shop never read as one), the LLM never keeping a helper number the owner did not say or a shop the number does not have, the model's prompt offering exactly the intents the parser accepts, and every Indian script Kaya answers in being recognised. Also: an undo naming a customer or a helper, साढ़े, सवा and पौने before hundreds and thousands, a date ("15 tarikh ko") never changing an entry's kind or amount, stock lines and questions about goods the shop does not keep ("maida ki 4 bori aa gayi", "how much maida is left?") never read as entries, "who all owe money?" as dues, reminder words leaving the pause words alone, and line separators and invisible characters never changing a message or a name. Which built-in readings skip the model: bare replies, greetings, undo, summary, dues, and entries, balances and stock lines with one known name and every number read; and the ones that never do: shared or new names, two people or numbers, negations, questions and "agar" in an entry, unread number words, prompt injections, Kannada and Tamil lines, setup, two shops and a model's own reading.
- `cmd/dukaan` (with `KD_TEST_DB`): the owner's undo taking their own entry and a helper's only when named; a flood getting one slow-down line and not being kept, a long message kept cut, and voice notes past the limit, over 2 MB, past the shop's 30 MB a day or sent with no speech to text never heard or kept; a message that failed before saving being tried again and one that failed after writing not; a member's STOP to another shop's reminder being their opt-out; a contact unable to break out of the quote, and a zero-width space never making a new khata; a customer's 6-digit reply reaching the shop; four first messages at once making one shop and all answered; a suspended or admin-paused shop's helper code joining nobody; and a helper code asking before dropping entries said during setup. Helpers over WhatsApp end to end: joining with a code, wrong, expired, used and rate-limited codes making no shop, another shop's owner joining and keeping their shop, a helper's entry landing in the owner's khata with who wrote it and never seeing another shop, owner-only actions refused, questions answered only by whom they were asked, removal and the removed number starting its own shop, and a suspended shop's helper getting the off line, and a helper's huge amounts never stopping the shop; and one number running several shops: adding, switching, saying an entry for one shop, labels, setup asking only the name, the 5-shop cap, a suspended shop still switching away, a helper in two shops, a voice note routed and saved in the shop it names, and one 9 pm summary per owner. Signing up and linking WhatsApp: the link line and Kaya's answer in each of the four languages, the code found whatever words surround it and everyday messages never taken for one, the same number linking with nothing stored, another number linking (the sign-in number told, messages, a helper joining and the 9 pm summary going there), a newer link replacing it and unlinking (both told), wrong, expired and used link codes changing nothing and running out, a number of another shop linked as one more shop and switching back, a helper of the shop refused, an owner of two shops getting each summary where that shop is read, a code sign-in from a number with two shops opening the active one, the old "KAYA <code>" message no longer signing in, the admin page seeing a signed-up shop at once, open mode still starting shops, and with `WHATSAPP_SIGNUP=code` a stranger's text or voice note getting one sign-up line a day (with the link hint) and saving nothing. Without a database: Groq turning on the parser-first reading, shutdown waiting for running requests, cutting those still open after five seconds, and ending open dashboard streams at once, and a `your_…` placeholder setting counting as unset.
- `internal/wa`: the WhatsApp link lifecycle against a fake session, including a stale QR timeout that must never undo a newer link, expired codes, logouts, reconnects and concurrent refreshes, a linked device's failed first connection retrying and logging while an unlinked one gets its error, a link started from a dashboard request outliving the request but ending with the client, and Kaya's own messages known by their id for ten minutes and by their device always. The per-chat queue: one chat in order and never two at once, chats in parallel, a waiting worker waking at once, a busy chat never holding up WhatsApp's event loop, groups and statuses kept out, and the flood cap, told once per flood with the chat masked. Also: a failed message tried again when nothing was saved, and answered when it keeps failing or failed after saving.
- `internal/groq` and `internal/voice`: the model chain falling through rate limits and outages, a model named twice tried once, a spoken line rendered twice at once cached once, and the voice cache staying under its byte limit. Flash as the default voice with no audio tag sent to it (v3 and v4 still get one), and fixed lines said again (or with different spacing) reaching ElevenLabs once, while another voice setting is rendered fresh. A hung Groq ending within the 8 s budget, a hung Whisper capped, three outages resting Groq for a minute (rate limits, bad requests and callers that gave up do not count), a hung ElevenLabs resting voice the same way, and silence (under half a second or below -45 dB) told from a tone.
- `internal/web` limits (with `KD_TEST_DB`): oversized JSON bodies and recordings refused with 413 before anything is saved, a long message kept only up to the length limit, only audio types stored and recordings served only as audio, each shop's daily audio quota and 30-day expiry (also over WhatsApp), `/healthz` failing while the database is down, 404 for a missing shop on `say` and `lang`, a suspended shop's recordings and dashboard settings refused, owners' numbers masked in open mode, admin answers' headers and `HEAD`, spoken text capped, live streams capped per client and in all, a database outage answered 503 with no error text, and who may link Kaya's WhatsApp in open mode.
- `internal/store` (with `KD_TEST_DB`): the admin table's statuses, counts, last active and entries in one query, and the audit log, which only the system role can add to or read. Also: one shop's shared transaction keeping all or nothing, the shop lock lease waiting for its holder, lapsing after a dead instance and staying behind row-level security, a helper code keeping a started shop's held entries until the number agrees to drop them, and a demo reset keeping the stage phones.
- `internal/web` (with `KD_TEST_DB` for the database parts): the admin page off without `ADMIN_PASSWORD`, login with a good and a wrong password, the cookie's flags and `__Host-` name, logout ending every session across a restart, a login needed on every admin route (forged, expired and re-signed cookies too), cross-site changes refused, escaped `/admin%2F…` paths never served, each action reaching the right billing change and the audit log (and saying so when the audit write fails), the demo shop refused, a new shop reaching the admin stream but not the shopkeeper one, the stream closing on logout and on expiry (and refused when a logout lands while it opens), every shop and admin stream closing when shutdown starts, a login when the clock is behind the last logout, a session stamped ahead of the clock ended by logout, the login refused when the last logout cannot be read, and the 12-hour stamp boundary. The login delay: 200 parallel wrong tries get exactly five checks, the delay doubling to a minute, the right password after the wait, loopback and IPv6 /64 grouping, the cap on clients and on audit lines, and `TRUST_PROXY` reading only the trusted hop.
- `internal/agent` signing up: Indian mobiles only, the code message in four languages with no link, one code a minute and 5 a day per number, the hourly cap, the cap on numbers waiting, expiry, 5 wrong tries then gone, a new code replacing the old, codes kept only as hashes, a new number getting a shop and a known one (owner or helper) its own, a failed session not using up the code; link codes: one live code per shop, 10 an hour, 15 minutes, only hashes kept, and the same code read in every language; and the stranger line once a day (with and without `SIGNUP_URL`, and its cap).
- `internal/web`: the sign-in endpoints (Kaya's WhatsApp missing or not linked, a failed send, the same answer for a known and an unknown number, the cooldown and daily cap with `Retry-After`, per-client caps, wrong codes with tries left, too many tries, an expired code, the app's token and the website's cookie, bad input, bodies over 1 KiB), the link-code and unlink endpoints (owner only, a helper refused), the old `/api/auth/whatsapp/start` gone, live updates (every page gets the WhatsApp status and a hello on connect, slow pages never block others, a page that falls behind is dropped so it reloads, closed pages are dropped, `Notify` racing server start, and every event type, admin action, audit line and error code the pages read still being handled by `app.js` and `admin.js`), a said message's origin kept to `web`, `typed`, `tap` or `whatsapp`, the WhatsApp endpoints, and listing and removing members.
- `internal/push`: the FCM HTTP v1 request against a fake server, signing in with a service account key (one access token reused), a gone token told apart from other errors (a bare 404 never drops tokens), the queue sending in each shop's language and dropping gone tokens, a full queue never waiting, a helper's entries once a minute, no customer names or amounts in any text, and nothing sent with push off.
- push tokens (with `KD_TEST_DB`): a token only for a live session of its own shop, never another shop's, a phone signed in by a new number leaving the old shop and one number's phone hearing each of its shops, the token gone on logout, on sign-out from another device, when a helper is removed or their number moves, and after expiry; the endpoints refusing another shop's id, cross-site cookies and ended sessions; only a helper's entry telling the owner; and the summary still going on WhatsApp, and also to the owner's app only while they are signed in there.
- `internal/store` and `internal/web` sessions (with `KD_TEST_DB`): a session only for a member of its own shop, expiry and staying signed in while used, ending one and never another shop's, a removed helper signed out; one session per right code, the app's token and the website's cookie (only from Kaya's own page), `/api/me` and logout, shops kept apart with `WEB_LOGIN=required` (state, members, writing, the shop list, New shop, text to speech), cookie changes from other sites refused, a helper's session writing as the helper and unable to remove helpers, signing out another device, and Kaya's QR code kept from shops in the config, the routes and live updates.

The browser tests drive the real dashboard in Chrome against a running app:

```bash
docker compose up -d --build --wait
cd e2e && npm ci
KD_URL=http://localhost:3000 KD_CONTAINER=kaya-dukaan-app-1 npm test
```

Set `CHROME_PATH` if Chrome is not at the default macOS path.

For the admin page tests, start the app with `ADMIN_PASSWORD` and pass the same password as `KD_ADMIN_PASSWORD`; without it they are skipped. `KD_DB_EXEC`, a `psql` command that reads SQL on stdin (like `docker compose -f ../docker-compose.yml exec -T db psql -U dukaan -d dukaan`), also seeds a shop name with markup to check it shows as text.

They check live updates from another source, two tabs staying in step, refresh keeping the shop, language and chat, catching up after a dropped connection, a real server restart, a reset from another tab, a stale saved shop, the WhatsApp tab matching the server, and on the admin page: the password, a new shop appearing live, marking it paid and suspending it with the result and audit line shown, the demo shop's disabled actions, and a 360px phone.

`state.test.mjs` checks the page's own state when things arrive out of order: an older khata load answering last never replacing the shop on screen, a failed catch-up not stopping the next one, the live stream coming back after an HTTP error, a phone link code going away when its QR session ends, the mic label and typed text surviving a busy moment, a reply staying with the shop it was sent from (also when the switch happens while its khata loads), a reply on a slow network still flashing its row and keeping its helper code, a reply made while the live stream was refused or could not connect showing once it is back, a second mic press never changing a note still being sent, letting go off the mic still sending, a refused quick tap not leaving the mic waiting for a second tap, only the newest reply being spoken with its audio freed, and on the admin page a live shop surviving a late reload, an older list answering last being dropped, a lost session leaving no "Saving…" line, a late answer or session check neither showing in nor ending the next session, and logging out hiding shown numbers.

`signin.test.mjs` checks the sign-in page with Kaya's WhatsApp played by the page's requests: every language having the same lines, a new number getting the code screen, the countdown, a wrong-code line that changes with the language, and then the WhatsApp step with its link; a known number going straight to the shop; errors in each language, change number and resend; and in the dashboard the owner's **Chat with Kaya on WhatsApp** (none for a helper) and the linked WhatsApp's **Unlink**.

`dashboard.test.mjs` checks the dashboard under strain: eight tabs in one browser all loading and showing a change made in one of them, the stream passing to another tab when its tab closes, a tab opened while the stream is down catching up and getting it retried at once, and without Web Locks a hidden tab letting go of its stream and catching up when shown; a khata load that fails while the stream stays up tried again, and catching up after a few seconds offline; with `WEB_LOGIN=required` the hidden WhatsApp tab out of reach of the keyboard and a shop never shown the linking controls; Get code and "Show a new QR code" sending one request per burst of clicks, a phone code from an ended QR session never shown, and quick language clicks saving the language on screen; number and kind fields in chat cards shown as text; a refused microphone explained in Hindi, Kannada and Tamil; and the status popover staying on screen from 320 to 414px in every language.

`multishop.test.mjs` (with `KD_DB_EXEC`, which makes its made-up shops and sessions) checks one sign-in across a number's shops: one shop opening without asking, the "which shop?" list with each role and the WhatsApp mark, the device opening the picked shop again, the switcher at the top with owner-only items following the role and WhatsApp staying put, the add-shop popup (closing makes nothing, an empty name, a new shop opening empty, the sixth refused in Hindi), a removed number moving to its other shop, and all of it fitting a 320px phone.

CI runs all of this on every pull request and push to `main`: lint, the Go tests against Postgres 16, govulncheck, `docker compose up` with no `.env`, the browser tests, and the Android app's tests, lint and debug build.

To run without Docker, start Postgres 16 or newer and run `go run ./cmd/dukaan` with Go 1.26 or newer. `DATABASE_URL` defaults to `postgres://dukaan:dukaan@localhost:5432/dukaan?sslmode=disable`, and the schema and demo shop are created on first start. Voice-note replies on WhatsApp also need `ffmpeg` (the Docker image includes it).

## 📄 License

[MIT](LICENSE)

<p align="center">
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/footer-dark.svg"/><source media="(prefers-color-scheme: light)" srcset="docs/footer-light.svg"/><img src="docs/footer-light.svg" width="100%" alt="Kaya Dukaan. Bas bolke."/></picture>
</p>
