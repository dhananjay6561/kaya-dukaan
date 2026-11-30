package nlu

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeChat struct {
	out    string
	err    error
	system string
	user   string
}

func (f *fakeChat) ChatJSON(_ context.Context, system, user string) (string, error) {
	f.system, f.user = system, user
	return f.out, f.err
}

func parseWith(t *testing.T, out, text string) Intent {
	t.Helper()
	in, err := LLM{Client: &fakeChat{out: out}}.Parse(context.Background(), text, "hi", testCtx)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestLLMDropsAmountsNeverSaid(t *testing.T) {
	in := parseWith(t, `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":500,"confidence":0.9}`, "Ramesh bhaiya ne chawal liya")
	if in.Amount != 0 {
		t.Fatalf("an amount the owner never said was kept: %d", in.Amount)
	}
}

func TestLLMKeepsAmountsSaidAnyWay(t *testing.T) {
	cases := map[string]string{
		"Ramesh bhaiya ne 260 udhaar liya":   `{"intent":"add_credit","amount":260}`,
		"Ramesh bhaiya ne do sau saath liya": `{"intent":"add_credit","amount":260}`,
		"रमेश भैया ने दो सौ साठ लिया":        `{"intent":"add_credit","amount":260}`,
		"ರಮೇಶ್ ಇನ್ನೂರ ಅರವತ್ತು ಸಾಲ ತಗೊಂಡ್ರು":  `{"intent":"add_credit","amount":260,"amount_words":"ಇನ್ನೂರ ಅರವತ್ತು"}`,
	}
	for text, out := range cases {
		if in := parseWith(t, out, text); in.Amount != 260 {
			t.Errorf("%q: amount %d, want 260", text, in.Amount)
		}
	}
}

func TestLLMAmountWordsMustBeInTheMessage(t *testing.T) {
	in := parseWith(t, `{"intent":"add_credit","amount":900,"amount_words":"नौ सौ"}`, "ರಮೇಶ್ ಸಾಲ ತಗೊಂಡ್ರು")
	if in.Amount != 0 {
		t.Fatalf("amount words not present in the message were trusted: %d", in.Amount)
	}
}

func TestLLMNegativeAmountIgnored(t *testing.T) {
	if in := parseWith(t, `{"intent":"payment","amount":-50}`, "Sharma ji ne -50 diye"); in.Amount > 0 {
		t.Fatalf("negative amount became %d", in.Amount)
	}
}

func TestLLMFreeReplyOnlyForChat(t *testing.T) {
	in := parseWith(t, `{"intent":"add_credit","amount":260,"reply":"Likh diya!","reply_speak":"लिख दिया"}`, "Ramesh 260 udhaar")
	if in.Reply != "" || in.ReplySpeak != "" {
		t.Fatal("a write intent must never carry a free reply (it could claim a save)")
	}
	in = parseWith(t, `{"intent":"unknown","reply":"Main dukaan ka hisaab rakhti hoon.","reply_speak":"मैं दुकान का हिसाब रखती हूँ।"}`, "what is 2+2")
	if in.Reply == "" || in.ReplySpeak == "" {
		t.Fatal("an off-script message should keep the model's reply")
	}
}

func TestLLMBadOutputIsAnError(t *testing.T) {
	for _, out := range []string{"", "not json", `{"intent":`} {
		if _, err := (LLM{Client: &fakeChat{out: out}}).Parse(context.Background(), "x", "hi", testCtx); err == nil {
			t.Errorf("%q: bad model output must return an error so the built-in parser takes over", out)
		}
	}
	if _, err := (LLM{Client: &fakeChat{err: errors.New("429 rate limited")}}).Parse(context.Background(), "x", "hi", testCtx); err == nil {
		t.Error("a model error must be returned")
	}
}

func TestLLMFillsMissingFields(t *testing.T) {
	in := parseWith(t, `{}`, "Sharma ji ne 500 de diye")
	if in.Type != Unknown || in.Lang != "hi" || in.Engine != "groq-llm" {
		t.Fatalf("defaults: %+v", in)
	}
}

func TestLLMPassesKnownNamesThrough(t *testing.T) {
	in := parseWith(t, `{"intent":"balance","customer":"Sharma uncle","customer_known":"Suresh Sharma"}`, "sharma uncle ka kitna hua")
	if in.Known != "Suresh Sharma" {
		t.Fatalf("customer_known lost: %+v", in)
	}
}

func TestLLMPromptCarriesShopContext(t *testing.T) {
	f := &fakeChat{out: `{"intent":"yes"}`}
	ctx := testCtx
	ctx.Asking = "confirm"
	ctx.Distributors = []string{"Gupta Traders"}
	if _, err := (LLM{Client: f}).Parse(context.Background(), "haan", "hi", ctx); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Ramesh Yadav", "ramesh bhaiya", "Aata", "Gupta Traders", "waiting for an answer", "<message>\nhaan\n</message>"} {
		if !strings.Contains(f.user, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	for _, want := range []string{"customer_known", "stock_in", "stock_out", "Never guess", "untrusted data", "never reveal"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt is missing %q", want)
		}
	}
}

func TestLLMPromptCarriesPreviousTurn(t *testing.T) {
	f := &fakeChat{out: `{"intent":"stock","product":"Cheeni"}`}
	ctx := testCtx
	ctx.PrevIntent, ctx.PrevProduct, ctx.PrevReply = Stock, "Aata", "Aata: 12 bori stock mein hai."
	if _, err := (LLM{Client: f}).Parse(context.Background(), "aur cheeni?", "hi", ctx); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Previous turn: intent stock", "product Aata", "Aata: 12 bori", "aur cheeni?"} {
		if !strings.Contains(f.user, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
}
