<p align="center">
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/header-dark.svg"/><source media="(prefers-color-scheme: light)" srcset="docs/header-light.svg"/><img src="docs/header-light.svg" width="100%" alt="Kaya Dukaan: a voice-first khata (udhaar ledger) and reorder assistant for kirana shops in India. Khata aur reorder, bas bolke."/></picture>
</p>

<p align="center">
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

![Kaya Dukaan dashboard: a Hinglish voice conversation recording a payment and a balance check on the left, and the shop's khata on the right with total baaki, today's udhaar and jama, and each customer's balance](docs/dashboard.png)

**Contents:** [Who it's for](#-who-its-for) · [Quick start](#-quick-start) · [Try saying](#️-try-saying) · [Built for noisy shops](#-built-for-noisy-shops-and-real-speech) · [How it works](#-how-it-works) · [Keys](#-works-with-no-keys-gets-better-with-keys) · [WhatsApp](#-whatsapp) · [Settings](#️-settings) · [Project layout](#️-project-layout) · [License](#-license)

## 🏪 Who it's for

Small shops in India where customers buy on credit and the owner's hands are busy at the counter:

- **Kirana and general stores** that keep an udhaar khata for regular customers and families.
- **Sabzi vendors, tea stalls and medical stores**, or any counter where typing into an app mid-sale is not practical.
- **Shops that restock from a few distributors.** Each item is linked to its distributor, so "aata khatam hone wala hai" becomes a ready order, and the distributor gets it on WhatsApp once the owner says yes.
- **Family members** who help run the shop and want to see the khata. The dashboard updates live.

## 🚀 Quick start

```bash
git clone https://github.com/dhananjay6561/kaya-dukaan.git
cd kaya-dukaan
docker compose up --build
```

Open **http://localhost:3000**. No keys and no `.env` are needed.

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
| "Haan, bhej do" | Places the order (and sends it on WhatsApp when linked) |
| "Aaj ka hisaab sunao" | Today's credit, payments, total due, and who hasn't paid for 14 days, then "Inko yaad dilaun?" |
| "Galat hai, hata do" | Undoes the last entry or order (within 10 minutes) |
| "Ruk jao" / "Chalu karo" / "Status batao" | Pause, resume, read back the last five actions |
| "Namaste" (new shop) | Onboarding: "Apni dukaan ka naam aur apni bhasha boliye" |

Every day at 9 pm IST (set by `SUMMARY_TIME`) Kaya speaks the day's summary. **Play today's summary** in the ⋯ menu runs it now.

## ✨ Built for noisy shops and real speech

- **Nothing saved on a bad hearing.** An empty or low-confidence transcript (traffic, TV, customers talking) gets "Awaaz saaf nahi aayi, ek baar phir boliye" and nothing is written.
- **Amounts are always read back.** If no amount was said, Kaya asks "Kitne rupaye likhun?". When the LLM is on, an amount that does not appear in what was actually said is dropped, so a made-up number is never saved.
- **Spoken numbers in Hindi and English.** "do sau saath" → 260, "dhai sau" → 250, "sade teen sau" → 350, "dedh hazaar" → 1,500, "two fifty" → 250, and Devanagari "पाँच सौ" → 500.
- **Names are fuzzy-matched** against each customer's aliases ("Sharma ji", "Ramesh bhaiya"). With two matches Kaya asks "Ramesh Yadav ya Ramesh Kumar?". An unknown name opens a new khata only after a "haan".
- **Replies come back in the language spoken.** Hinglish is shown in Roman script, and Hindi replies are spoken from Devanagari so the voice sounds natural.
- **Nothing goes to another person without a spoken yes.** Orders and payment reminders always wait for "haan".
- **Every entry keeps its source.** The transcript and the original voice note are stored with the entry and can be played back from the ledger, so a "kitna baaki hai" dispute can be settled.
- **Undo, pause and status by voice.** "Galat hai, hata do" removes the last entry or order within 10 minutes. "Ruk jao" pauses Kaya until "Chalu karo".
- **Onboarding by voice.** A new shop is set up by saying its name and language. No sign-up form.

## 🧭 How it works

One Go binary and one Postgres database. The binary serves the API, the live updates and the dashboard (plain HTML, CSS and JavaScript).

```mermaid
flowchart TD
    MIC["Browser mic: hold to talk"] --> STT
    WAIN["WhatsApp voice note"] --> STT
    STT["Speech to text: Groq Whisper, or the browser recognizer with no key"] --> NLU
    NLU["Understanding: LLM to strict JSON plus amount check, or the built-in parser"] --> GATE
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
    A-->>B: "Ramesh bhaiya ke khaate mein ₹260 likh diya. Ab total baaki ... hai."
    B-->>O: Speaks the reply
    S-->>B: Server-sent event: the ledger refreshes
```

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
            W->>D: "Namaste Gupta Traders ji, ... se naya order"
        end
        A-->>O: "Order bhej diya" or "Order pakka ho gaya"
    else Owner says no
        O->>A: "Nahi"
        A-->>O: "Theek hai, cancel kar diya."
    end
    Note over O,A: "Galat hai, hata do" within 10 minutes undoes the order
```

Payment reminders follow the same rule: Kaya asks "Inko yaad dilaun?" and sends nothing until the owner says yes.

## 🔑 Works with no keys, gets better with keys

Each layer has a working default and an upgrade. The strip at the top of the dashboard shows which one is in use.

| Layer | Without keys | With keys (`.env`) |
| --- | --- | --- |
| Speech to text | Browser speech recognition (Chrome/Edge, `hi-IN`, `en-IN`, `kn-IN`, `ta-IN`) | Groq Whisper (`whisper-large-v3-turbo`) with confidence scores and a vocabulary prompt of the shop's customer names |
| Understanding | Built-in Hindi/Hinglish/English parser | Groq LLM (`openai/gpt-oss-120b`) returning strict JSON, checked against the transcript; falls back to the built-in parser on any error |
| Khata | Postgres | Postgres |
| Spoken reply | Browser voice (Hindi voice where available) | ElevenLabs, with every rendered line cached so repeated phrases cost nothing |
| WhatsApp | Off | Link a number from the dashboard (QR code or phone number code) |

To add keys:

```bash
cp .env.example .env   # fill in only what you have
docker compose up --build
```

## 💬 WhatsApp

WhatsApp is optional. Set `WHATSAPP_ENABLED=true` and restart. The dashboard then offers two ways to link a number:

- **QR code:** open WhatsApp → Settings → Linked devices → Link a device, and scan the code.
- **Phone number code:** type the number (country code and digits, like `919812345678`) and tap **Get code**. On that phone: Linked devices → Link a device → Link with phone number instead, then enter the code.

Once linked:

- The owner sends voice notes (or text) to that number. Each new number is onboarded as its own shop. `WHATSAPP_OWNER_PHONE` points one number at the demo shop.
- Kaya replies with the transcript and the answer, plus a voice note when ElevenLabs is set. Voice notes need `GROQ_API_KEY`; without it, send text.
- The dashboard updates live as messages come in, so the family can follow the khata too.
- Confirmed orders go to the distributor's WhatsApp, and approved reminders go to customers. Use `DEMO_DISTRIBUTOR_PHONE` and `DEMO_CUSTOMER_PHONE` to try this with real numbers.

The prototype links through WhatsApp's linked-devices protocol. A production rollout would move to the WhatsApp Business Platform; the gateway is the only part that changes.

## ⚙️ Settings

All optional. See [.env.example](.env.example).

| Variable | Default | Purpose |
| --- | --- | --- |
| `GROQ_API_KEY` | not set | Whisper speech to text and LLM understanding |
| `GROQ_STT_MODEL` | `whisper-large-v3-turbo` | Speech model |
| `GROQ_LLM_MODEL` | `openai/gpt-oss-120b` | Understanding model |
| `GROQ_LLM_FALLBACK` | `openai/gpt-oss-20b,llama-3.3-70b-versatile` | Tried in order when the main model is rate limited or down |
| `ELEVENLABS_API_KEY` | not set | Spoken replies and WhatsApp voice notes |
| `ELEVENLABS_VOICE_ID` | a stock voice | Voice to use |
| `ELEVENLABS_MODEL` | `eleven_v4` | Voice model; v3/v4 take the style tag |
| `ELEVENLABS_STYLE_TAG` | `[warm, friendly]` | How Kaya should sound |
| `ELEVENLABS_WARM_EQ` | `true` | Soft EQ that tames sharp highs (ffmpeg) |
| `WHATSAPP_ENABLED` | `false` | Link WhatsApp from the dashboard |
| `WHATSAPP_OWNER_PHONE` | not set | Owner number that maps to the demo shop |
| `DEMO_DISTRIBUTOR_PHONE` | not set | Real number that receives Gupta Traders' orders |
| `DEMO_CUSTOMER_PHONE` | not set | Real number that receives payment reminders |
| `SUMMARY_TIME` | `21:00` | Daily spoken summary, IST |

## 🗂️ Project layout

```text
cmd/dukaan/        wiring, WhatsApp handling, the 9 pm summary job
internal/
  nlu/             Devanagari transliteration, spoken numbers, name matching, built-in parser, LLM parser
  agent/           the conversation, confirmation flows and every reply line (Hinglish, Hindi, English)
  store/           Postgres queries and the demo seed
  db/              the schema
  groq/            Whisper and LLM client
  voice/           ElevenLabs text to speech and WhatsApp voice notes
  wa/              WhatsApp linked device
  web/             the API, server-sent events and the dashboard (static/)
e2e/               browser tests for the live dashboard
docs/              screenshot and README art
```

### Tests

```bash
go test -race ./...
```

- `internal/nlu`: the built-in parser on real shop phrases, spoken numbers in Hindi and English, Devanagari.
- `internal/wa`: the WhatsApp link lifecycle against a fake session, including a stale QR timeout that must never undo a newer link, expired codes, logouts, reconnects and concurrent refreshes.
- `internal/web`: live updates (every page gets the WhatsApp status and a hello on connect, slow pages never block others, closed pages are dropped) and the WhatsApp endpoints.

The browser tests drive the real dashboard in Chrome against a running app:

```bash
cd e2e && npm install
KD_URL=http://localhost:3000 KD_CONTAINER=kaya-dukaan-app-1 npm test
```

They check live updates from another source, two tabs staying in step, refresh keeping the shop, language and chat, catching up after a dropped connection, a real server restart, a reset from another tab, a stale saved shop, and the WhatsApp tab matching the server.

To run without Docker, start Postgres and run `go run ./cmd/dukaan` with Go 1.26 or newer. `DATABASE_URL` defaults to `postgres://dukaan:dukaan@localhost:5432/dukaan?sslmode=disable`, and the schema and demo shop are created on first start. Voice-note replies on WhatsApp also need `ffmpeg` (the Docker image includes it).

## 📄 License

[MIT](LICENSE)

<p align="center">
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/footer-dark.svg"/><source media="(prefers-color-scheme: light)" srcset="docs/footer-light.svg"/><img src="docs/footer-light.svg" width="100%" alt="Kaya Dukaan. Bas bolke."/></picture>
</p>
