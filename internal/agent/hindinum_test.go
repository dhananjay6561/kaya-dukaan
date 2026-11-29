package agent

import (
	"context"
	"strings"
	"testing"
)

func TestHindiNumberTable(t *testing.T) {
	if len(hindiUpTo99) != 99 {
		t.Fatalf("want 99 words for 1 to 99, have %d", len(hindiUpTo99))
	}
	for i, want := range map[int]string{1: "एक", 10: "दस", 29: "उनतीस", 40: "चालीस", 50: "पचास", 60: "साठ", 99: "निन्यानवे"} {
		if got := hindiUpTo99[i-1]; got != want {
			t.Errorf("%d: got %s want %s", i, got, want)
		}
	}
}

func TestHindiNumber(t *testing.T) {
	cases := map[int64]string{
		0:        "शून्य",
		7:        "सात",
		100:      "एक सौ",
		260:      "दो सौ साठ",
		500:      "पाँच सौ",
		1000:     "एक हज़ार",
		1140:     "एक हज़ार एक सौ चालीस",
		1250:     "एक हज़ार दो सौ पचास",
		1400:     "एक हज़ार चार सौ",
		2005:     "दो हज़ार पाँच",
		15000:    "पंद्रह हज़ार",
		99999:    "निन्यानवे हज़ार नौ सौ निन्यानवे",
		100000:   "एक लाख",
		125000:   "एक लाख पच्चीस हज़ार",
		10000000: "एक करोड़",
		12345678: "एक करोड़ तेईस लाख पैंतालीस हज़ार छह सौ अठहत्तर",
	}
	for n, want := range cases {
		if got := hindiNumber(n); got != want {
			t.Errorf("%d: got %q want %q", n, got, want)
		}
	}
}

func TestSpellNumbersHindi(t *testing.T) {
	in := "रमेश भैया के खाते में 260 रुपये लिख दिए। अब कुल बाकी 1,400 रुपये है।"
	want := "रमेश भैया के खाते में दो सौ साठ रुपये लिख दिए। अब कुल बाकी एक हज़ार चार सौ रुपये है।"
	if got := spellNumbersHindi(in); got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestSpokenRepliesNeverCarryDigits(t *testing.T) {
	a := &Agent{}
	for _, l := range []line{
		lCredited.f("Ramesh bhaiya", rupees(260), rupees(1400)),
		lPaid.f("Sharma ji", rupees(500), rupees(1250)),
		lSummary.f(rupees(840), rupees(1110), rupees(125000), 10),
		lReminded.f(5),
	} {
		r := say(l, "hi")
		a.finish(context.Background(), r)
		if strings.ContainsAny(r.Speak, "0123456789₹,") && strings.ContainsAny(r.Speak, "0123456789") {
			t.Errorf("digits left in spoken Hindi: %q", r.Speak)
		}
		if !strings.Contains(r.Text, "₹") && strings.Contains(l.hi, "₹") {
			t.Errorf("shown text lost the ₹ amount: %q", r.Text)
		}
	}
	r := say(lCredited.f("Ramesh bhaiya", rupees(260), rupees(1400)), "hi")
	a.finish(context.Background(), r)
	if !strings.Contains(r.Speak, "एक हज़ार चार सौ रुपये") {
		t.Fatalf("1,400 should be spoken as एक हज़ार चार सौ: %q", r.Speak)
	}
	if !strings.Contains(r.Text, "₹1,400") {
		t.Fatalf("the shown text should keep ₹1,400: %q", r.Text)
	}
}

func TestEnglishSpeechKeepsRupees(t *testing.T) {
	a := &Agent{}
	r := say(lCredited.f("Ramesh", rupees(260), rupees(1400)), "en")
	a.finish(context.Background(), r)
	if !strings.Contains(r.Speak, "1,400 rupees") {
		t.Fatalf("English speech: %q", r.Speak)
	}
}
