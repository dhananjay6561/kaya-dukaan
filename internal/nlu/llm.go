package nlu

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type ChatJSON interface {
	ChatJSON(ctx context.Context, system, user string) (string, error)
}

// LLM parses with a chat model and then checks its work: an amount that was never spoken is dropped,
// so Kaya asks for it instead of saving a made-up number.
type LLM struct {
	Client ChatJSON
}

func (LLM) Name() string { return "groq-llm" }

const systemPrompt = `You turn a kirana shop owner's spoken message into JSON for "Kaya", a voice khata (credit ledger) assistant in India.
The owner may speak Hindi, English, Kannada, Tamil, Telugu, Marathi, Bengali or a code-mixed mix. The text is a speech-to-text transcript and may have small errors.

Return ONLY one JSON object with these keys:
"intent": one of add_credit, payment, balance, reorder, summary, dues, remind, undo, pause, resume, status, yes, no, greeting, help, onboard, unknown
"customer": the person's name exactly as spoken, written in Latin letters, keeping honorifics (ji, bhaiya, didi, akka, uncle). "" if none.
"amount": integer rupees ONLY if the owner clearly said a money amount; otherwise 0. Never guess. Quantities of goods (2 kilo, 10 bori, ek tel) are NOT the amount.
"amount_words": the exact words or digits from the transcript that state the amount, "" if none.
"items": goods mentioned for a credit sale, short, in Latin letters, "" if none.
"product": for reorder, the product name (match the shop's product list if possible), "" if none.
"qty": for reorder, the quantity as an integer, 0 if not said.
"unit": for reorder, the unit (bori, kilo, peti, dibba...), "" if not said.
"lang": ISO 639-1 code of the language spoken (Hinglish or Hindi in any script = "hi").
"confidence": 0 to 1, how sure you are about intent, customer and amount together.
"shop_name": only for onboard, the shop's name.
"choice": 1 or 2 when the owner picks the first or second option Kaya offered, else 0.

Meanings:
add_credit = a customer took goods on credit / udhaar / "likh do" / "khaate mein daal do".
payment = a customer paid money back ("de diye", "jama", "chuka diya", "paid").
balance = how much one customer owes ("kitna baaki hai").
reorder = order stock from a distributor or stock is running out.
summary = today's summary / "aaj ka hisaab".
dues = who all owe money.
remind = send payment reminders.
undo = the last entry was wrong, remove it ("galat hai, hata do").
pause = stop for now ("ruk jao"). resume = start again. status = what did you do recently.
yes / no = answering Kaya's question. onboard = the owner telling the shop name and language.`

func (l LLM) Parse(ctx context.Context, text, langHint string, c Context) (Intent, error) {
	var b strings.Builder
	if c.Onboarding {
		b.WriteString("Kaya just asked the owner for the shop's name and language. Use intent onboard.\n")
	}
	if c.Asking != "" {
		fmt.Fprintf(&b, "Kaya is waiting for an answer to: %s\n", c.Asking)
	}
	if len(c.Customers) > 0 {
		b.WriteString("Known customers: ")
		for i, cu := range c.Customers {
			if i > 0 {
				b.WriteString("; ")
			}
			b.WriteString(cu.Name)
			if len(cu.Aliases) > 0 {
				fmt.Fprintf(&b, " (%s)", strings.Join(cu.Aliases, ", "))
			}
		}
		b.WriteString("\n")
	}
	if len(c.Products) > 0 {
		b.WriteString("Products: ")
		for i, p := range c.Products {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(p.Name)
		}
		b.WriteString("\n")
	}
	if len(c.Distributors) > 0 {
		fmt.Fprintf(&b, "Distributors: %s\n", strings.Join(c.Distributors, ", "))
	}
	if langHint != "" {
		fmt.Fprintf(&b, "Speech-to-text detected language: %s\n", langHint)
	}
	fmt.Fprintf(&b, "\nTranscript: %q", text)

	raw, err := l.Client.ChatJSON(ctx, systemPrompt, b.String())
	if err != nil {
		return Intent{}, err
	}
	var in Intent
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return Intent{}, fmt.Errorf("llm returned bad json: %w", err)
	}
	in.Engine = "groq-llm"
	if in.Type == "" {
		in.Type = Unknown
	}
	if in.Lang == "" {
		in.Lang = LangOr(text, langHint)
	}
	if in.Amount > 0 && !amountSpoken(text, in.Amount, in.AmountSaid) {
		in.Amount, in.AmountSaid = 0, ""
	}
	if in.Amount < 0 {
		in.Amount = 0
	}
	return in, nil
}

func amountSpoken(text string, amount int64, said string) bool {
	for _, n := range Numbers(Tokens(text)) {
		if n.Int() == amount {
			return true
		}
	}
	return said != "" && strings.Contains(strings.ToLower(text), strings.ToLower(said))
}
