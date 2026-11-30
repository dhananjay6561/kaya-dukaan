package agent

import (
	"context"
	"strings"
	"testing"
	"unicode"
)

func hasDevanagari(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Devanagari) {
			return true
		}
	}
	return false
}

func TestHindiRepliesAreShownInDevanagari(t *testing.T) {
	a := &Agent{}
	r := say(lCredited.f("Ramesh bhaiya", rupees(260), rupees(1140)), "hi")
	r.Options = []string{"Galat hai, hata do"}
	a.finish(context.Background(), r)
	if !hasDevanagari(r.Text) {
		t.Fatalf("Hindi reply shown in Roman: %q", r.Text)
	}
	if want := "Ramesh bhaiya के खाते में ₹260 लिख दिए। अब कुल बाकी ₹1,140 है।"; r.Text != want {
		t.Fatalf("shown  %q\nwant   %q", r.Text, want)
	}
	if strings.Contains(r.Text, "रुपये") {
		t.Fatalf("shown text should keep ₹ figures without the word: %q", r.Text)
	}
	if !strings.Contains(r.Speak, "दो सौ साठ रुपये") {
		t.Fatalf("spoken text should say the amount in words: %q", r.Speak)
	}
	if len(r.Options) != 1 || r.Options[0] != "गलत है, हटा दो" {
		t.Fatalf("options not in Devanagari: %v", r.Options)
	}
}

func TestEveryHindiLineHasDevanagari(t *testing.T) {
	for i, l := range []line{lUnclear, lNotSure, lAskAmount, lAskCustomer, lNewCustomer, lCredited, lPaid, lPaidClear, lBalance, lOrderAsk, lOrderSaved, lLowStock, lStockFine, lStockAdded, lStockRemoved, lSummary, lUndone, lNothingUndo, lPaused, lResumed, lGreeting, lHelp, lUnknown, lCancelled, lWelcome, lOnboarded, lTooLong, lSlowDown} {
		text, _ := l.in("hi")
		if !hasDevanagari(text) {
			t.Errorf("line %d has no Devanagari for Hindi: %q", i, text)
		}
	}
}

func TestOptionsFollowReplyLanguage(t *testing.T) {
	in := []string{"Haan", "Nahi", "Haan, bhej do", "Udhaar", "Jama", "Ramesh Kumar"}
	en := localOptions(in, "en")
	if en[0] != "Yes" || en[2] != "Yes, send it" || en[3] != "Credit" || en[5] != "Ramesh Kumar" {
		t.Fatalf("English options: %v", en)
	}
	hi := localOptions(in, "hi")
	if hi[0] != "हाँ" || hi[1] != "नहीं" || hi[4] != "जमा" || hi[5] != "Ramesh Kumar" {
		t.Fatalf("Hindi options: %v", hi)
	}
}
