package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const tooBigHi = "एक बार में ₹10,00,000 से ज़्यादा नहीं लिखती"

func (r *rig) entries() []store.Entry {
	r.t.Helper()
	list, err := r.st.Entries(context.Background(), r.shop, 1000)
	if err != nil {
		r.t.Fatal(err)
	}
	return list
}

func TestAHugeAmountIsRefusedAndTheShopKeepsWorking(t *testing.T) {
	r := newRig(t)
	before := len(r.entries())
	for range 2 {
		r.expect("Ramesh bhaiya ne 5000000000000000000 udhaar liya", tooBigHi)
		r.expect("9223372036854775807", tooBigHi)
	}
	if rep := r.expect("Ramesh bhaiya ne 99999 lakh udhaar liya", "कितने रुपये लिखूँ"); !strings.Contains(rep.Text, tooBigHi) {
		t.Fatalf("99999 lakh was not refused: %q", rep.Text)
	}
	if n := len(r.entries()); n != before {
		t.Fatalf("%d entries were saved above the cap", n-before)
	}
	r.expect("500", "₹500")
	r.expect("Sharma ji ne 100 udhaar liya", "₹100")
	r.expect("Ramesh bhaiya ka kitna baaki hai?", "₹1,380")
	r.expect("galat hai hata do", "हटा")
	if _, err := r.a.DailySummary(context.Background(), r.shop, "scheduled"); err != nil {
		t.Fatalf("the summary failed: %v", err)
	}
	r.expect("Naye Babu ne 5000000000 udhaar liya", tooBigHi)
}

func TestAmountsInEnglishAndForAnUnknownName(t *testing.T) {
	r := newRig(t)
	rep := r.say("Ramesh bhaiya took 2000000 on credit")
	if !strings.Contains(rep.Text, "₹10,00,000") {
		t.Fatalf("no cap in the reply: %q", rep.Text)
	}
	if rep := r.say("5000000000 udhaar likh do"); !strings.Contains(rep.Text, "₹10,00,000") {
		t.Fatalf("an amount above the cap with no name: %q", rep.Text)
	}
}

func TestPaiseAreRoundedNeverSavedAsRupees(t *testing.T) {
	r := newRig(t)
	for text, want := range map[string]int64{
		"Ramesh bhaiya ne 300.50 udhaar liya": 301,
		"Ramesh bhaiya ne 12.40 jama kiye":    12,
		"Sharma ji ne 1.5 lakh udhaar liya":   150000,
		"Sharma ji ne 2 lakh 50 hazaar diye":  250000,
	} {
		r.say(text)
		if got := r.entries()[0].Amount; got != want {
			t.Errorf("%q saved %d, want %d", text, got, want)
		}
	}
}

func TestAnUnclearAmountIsAskedAgain(t *testing.T) {
	r := newRig(t)
	before := len(r.entries())
	r.expect("Ramesh bhaiya ne -500 udhaar liya", "कितने रुपये लिखूँ")
	r.expect("-500", "कितने रुपये लिखूँ")
	r.expect("1e9", "कितने रुपये लिखूँ")
	r.expect("100 lakh lakh", "कितने रुपये लिखूँ")
	if n := len(r.entries()); n != before {
		t.Fatalf("an unclear amount was saved")
	}
	r.expect("260.50", "₹261")
	if got := r.entries()[0].Amount; got != 261 {
		t.Fatalf("saved %d, want 261", got)
	}
}

func TestAnOrderSaidWhileAskedForAnAmountIsNotSavedAsRupees(t *testing.T) {
	r := newRig(t)
	for _, text := range []string{"aata 10 bori order bhej do", "aata 5000000000 bori order bhej do", "aata kitna bacha hai?", "aaj ka hisaab sunao"} {
		r.expect("Ramesh bhaiya ne udhaar liya", "कितने रुपये लिखूँ")
		before := len(r.entries())
		if rep := r.say(text); strings.Contains(rep.Text, "कितने रुपये लिखूँ") || len(r.entries()) != before {
			t.Fatalf("%q while asked for an amount: %q, %d entries saved", text, rep.Text, len(r.entries())-before)
		}
		r.say("nahi")
	}
	for _, text := range []string{"2 kilo", "do packet", "3 din pehle"} {
		r.expect("Ramesh bhaiya ne udhaar liya", "कितने रुपये लिखूँ")
		before := len(r.entries())
		if r.say(text); len(r.entries()) != before {
			t.Fatalf("%q in answer to how much was saved as rupees: ₹%d", text, r.entries()[0].Amount)
		}
	}
	r.expect("Ramesh bhaiya ne udhaar liya", "कितने रुपये लिखूँ")
	r.expect("300 likh do", "₹300")
	r.expect("Ramesh bhaiya ne udhaar liya", "कितने रुपये लिखूँ")
	r.expect("paanch sau", "₹500")
}

func TestHugeQuantitiesAreRefused(t *testing.T) {
	r := newRig(t)
	stock := func() int {
		t.Helper()
		list, err := r.st.Products(context.Background(), r.shop)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range list {
			if p.Name == "Aata" {
				return p.Stock
			}
		}
		t.Fatal("no aata")
		return 0
	}
	was := stock()
	r.expect("aata 5000000000 bori order bhej do", "10000 से ज़्यादा नहीं")
	if p, err := r.st.GetPending(context.Background(), r.shop); err != nil || p != nil {
		t.Fatalf("a huge order was left waiting: %+v (err %v)", p, err)
	}
	r.expect("aata ki 50000 bori aa gayi", "10000 से ज़्यादा नहीं")
	r.expect("aata ki 2147483647 bori bik gayi", "10000 से ज़्यादा नहीं")
	if now := stock(); now != was {
		t.Fatalf("stock moved from %d to %d", was, now)
	}
	if len(r.orders()) != 0 {
		t.Fatalf("an order was saved: %+v", r.orders())
	}
}

func TestTheCapLinesHaveEveryLanguage(t *testing.T) {
	for _, l := range []line{amountTooBig(), qtyTooBig()} {
		text, speak := l.in("hi")
		if !hasDevanagari(text) || l.en == "" || l.hi == "" || strings.ContainsAny(speak, "%!") {
			t.Errorf("%+v", l)
		}
	}
}
