# kaya dukaan

**Khata aur reorder, bas bolke.** A voice-first khata (credit ledger) and reorder assistant for India's kirana shops.

The owner speaks a sentence mid-sale, in Hindi, English or a mix, the way they would tell a helper:

> "Ramesh bhaiya ne do kilo chawal aur ek tel liya, 260 udhaar likh do."

Kaya writes the entry and reads the amount back:

> "Ramesh bhaiya ke khaate mein ₹260 likh diya. Ab total baaki ₹1,140 hai."

No forms, no menus, no typing. It works on a web page with a mic button, and over WhatsApp with plain voice notes.

![Kaya Dukaan dashboard](docs/dashboard.png)

## Run it

```bash
git clone https://github.com/dhananjay6561/kaya-dukaan.git
cd kaya-dukaan
docker compose up --build
```

Open **http://localhost:3000**. No keys and no `.env` are needed. The app starts with a seeded demo shop: 10 customers, 3 distributors, a few weeks of khata, and stock that is running low.

Hold the mic button (or the space bar), speak, and let go. Without keys this uses your browser's own speech recognition, so use **Chrome or Edge** and allow the microphone. If you can't use a mic, tap any "Try saying" line or type it instead.

## What it does

| Say | Kaya does |
| --- | --- |
| "Ramesh bhaiya ne 260 udhaar liya" | Writes ₹260 of credit and reads back the new total |
| "Sharma ji ne 500 de diye" | Records the payment and reads back what is still due |
| "Sharma ji ka kitna baaki hai?" | Gives the balance and the last three entries with dates |
| "Aata khatam hone wala hai, 10 bori order bhej do" | Drafts the order for the right distributor and asks first: "Gupta Traders ko 10 bori aata ka order bhejun?" |
| "Haan, bhej do" | Places the order (and sends it on WhatsApp when linked) |
| "Aaj ka hisaab sunao" | Today's credit, payments, total due, and who hasn't paid for 14 days, then "Inko yaad dilaun?" |
| "Galat hai, hata do" | Undoes the last entry or order (within 10 minutes) |
| "Ruk jao" / "Chalu karo" / "Status batao" | Pause, resume, read back the last five actions |
| "Namaste" (new shop) | Onboarding: "Apni dukaan ka naam aur apni bhasha boliye" |

Every 9 pm (IST, configurable) Kaya speaks the day's summary. The **Play today's summary** button runs it now.

## Built for noisy shops and real speech

- **Nothing saved on a bad hearing.** An empty or low-confidence transcript (traffic, TV, customers talking) gets "Awaaz saaf nahi aayi, ek baar phir boliye" and nothing is written.
- **Amounts are always read back.** If no amount was said, Kaya asks "Kitne rupaye likhun?". When the LLM is on, an amount that does not appear in what was actually said is dropped, so a made-up number is never saved.
- **Spoken numbers in Hindi and English:** "do sau saath" → 260, "dhai sau" → 250, "sade teen sau" → 350, "dedh hazaar" → 1,500, "two fifty" → 250, and Devanagari "पाँच सौ" → 500.
- **Names are fuzzy-matched** against each customer's aliases ("Sharma ji", "Ramesh bhaiya"). With two matches Kaya asks "Ramesh Yadav ya Ramesh Kumar?". An unknown name opens a new khata only after a "haan".
- **Replies come back in the language spoken.** Hinglish is shown in Roman script, and Hindi replies are spoken from Devanagari so the voice sounds natural.
- **Nothing goes to another person without a spoken yes.** Orders and payment reminders always wait for "haan".
- **Every entry keeps its source.** The transcript and the original voice note are stored with the entry and can be played back from the ledger, so a "kitna baaki hai" dispute can be settled.

## Works with no keys, gets better with keys

Each layer has a working default and an upgrade. The strip at the top of the dashboard shows which one is in use.

| Layer | Without keys | With keys (`.env`) |
| --- | --- | --- |
| Speech to text | Browser speech recognition (Chrome/Edge, `hi-IN`, `en-IN`, `kn-IN`, `ta-IN`) | Groq Whisper (`whisper-large-v3-turbo`) with confidence scores and a vocabulary prompt of the shop's customer names |
| Understanding | Built-in Hindi/Hinglish/English parser | Groq LLM (`openai/gpt-oss-120b`) returning strict JSON, checked against the transcript; falls back to the built-in parser on any error |
| Khata | Postgres | Postgres |
| Spoken reply | Browser voice (Hindi voice where available) | ElevenLabs, with every rendered line cached so repeated phrases cost nothing |
| WhatsApp | Off | Link a number by scanning a QR code on the dashboard |

To add keys:

```bash
cp .env.example .env   # fill in only what you have
docker compose up --build
```

## WhatsApp

Set `WHATSAPP_ENABLED=true` and restart. A QR code appears on the dashboard: open WhatsApp → Settings → Linked devices → Link a device. Then:

- The owner sends voice notes (or text) to that number. Each new number is onboarded as its own shop. `WHATSAPP_OWNER_PHONE` points one number at the demo shop.
- Kaya replies with the transcript and the answer, plus a voice note when ElevenLabs is set.
- The dashboard updates live as messages come in, so the family can follow the khata too.
- Confirmed orders go to the distributor's WhatsApp, and approved reminders go to customers. Use `DEMO_DISTRIBUTOR_PHONE` and `DEMO_CUSTOMER_PHONE` to try this with real numbers.

The prototype links through WhatsApp's linked-devices protocol. A production rollout would move to the WhatsApp Business Platform; the gateway is the only part that changes.

## How it works

```
voice note (browser mic or WhatsApp)
  → speech to text        Groq Whisper, or the browser's recognizer
  → understanding         LLM to strict JSON + checks, or the built-in parser
  → agent                 confirmations, undo window, pause, onboarding, safety rules
  → khata                 Postgres: shops, customers + aliases, entries + source audio,
                          products + reorder levels, distributors, orders, reminders, actions
  → reply                 text + spoken voice, in the owner's language
  → dashboard             live over server-sent events
```

- `cmd/dukaan`: wiring, WhatsApp handling, the 9 pm summary job
- `internal/nlu`: Devanagari transliteration, spoken numbers, name matching, the built-in parser, the LLM parser
- `internal/agent`: the conversation, the confirmation flows and every reply line (Hinglish, Hindi, English)
- `internal/store`: Postgres queries and the demo seed
- `internal/groq`, `internal/voice`, `internal/wa`: Whisper/LLM, text to speech and voice notes, WhatsApp
- `internal/web`: the API and the dashboard (plain HTML, CSS and JavaScript, served from the Go binary)

One Go binary and one Postgres container. `go test ./...` runs the parser tests.

## Settings

All optional. See [.env.example](.env.example).

| Variable | Default | Purpose |
| --- | --- | --- |
| `GROQ_API_KEY` | not set | Whisper speech to text and LLM understanding |
| `GROQ_STT_MODEL` | `whisper-large-v3-turbo` | Speech model |
| `GROQ_LLM_MODEL` | `openai/gpt-oss-120b` | Understanding model |
| `ELEVENLABS_API_KEY` | not set | Spoken replies and WhatsApp voice notes |
| `ELEVENLABS_VOICE_ID` | a stock voice | Voice to use |
| `ELEVENLABS_MODEL` | `eleven_flash_v2_5` | Multilingual, low-latency model |
| `WHATSAPP_ENABLED` | `false` | Link WhatsApp with a QR code |
| `WHATSAPP_OWNER_PHONE` | not set | Owner number that maps to the demo shop |
| `DEMO_DISTRIBUTOR_PHONE` | not set | Real number that receives Gupta Traders' orders |
| `DEMO_CUSTOMER_PHONE` | not set | Real number that receives payment reminders |
| `SUMMARY_TIME` | `21:00` | Daily spoken summary, IST |

## License

MIT
