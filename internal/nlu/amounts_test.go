package nlu

import (
	"context"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/limits"
)

func TestAmountsAreReadWholeOrNotAtAll(t *testing.T) {
	for text, want := range map[string]int64{
		"Ramesh bhaiya ne Rs 260.50 udhaar liya":         261,
		"Ramesh bhaiya ne ₹1,140.50 udhaar liya":         1141,
		"Ramesh bhaiya ne 300.50 udhaar liya":            301,
		"Ramesh bhaiya ne 12.75 jama kiye":               13,
		"Ramesh bhaiya ne 99.99 udhaar liya":             100,
		"Ramesh bhaiya ne 12.40 udhaar liya":             12,
		"Ramesh bhaiya ne ₹1,250.00 udhaar liya":         1250,
		"Ramesh bhaiya ne 500.00 udhaar liya":            500,
		"Ramesh bhaiya ne 1.5 lakh udhaar liya":          150000,
		"Ramesh bhaiya ne 2 lakh 50 hazaar udhaar liya":  250000,
		"Ramesh bhaiya ne 1 hazaar 500 udhaar liya":      1500,
		"Ramesh bhaiya ne do lakh pachaas hazaar diye":   250000,
		"Sharma ji ne 5 hazaar 15 tarikh ko diye":        5000,
		"Ramesh bhaiya ne .5 lakh udhaar liya":           0,
		"Ramesh bhaiya ne Rs.500 udhaar liya":            500,
		"Ramesh bhaiya ne 2 hazaar 3 din pehle udhaar":   2000,
		"Ramesh bhaiya ne 1 hazaar 500 ka udhaar liya":   1500,
		"Ramesh bhaiya ne 1,00,000 udhaar liya":          100000,
		"Ramesh bhaiya ne 260 udhaar liya.":              260,
		"Ramesh bhaiya ne 260. Sharma ji ka baad mein":   260,
		"Ramesh bhaiya ne 100 lakh lakh udhaar liya":     0,
		"Ramesh bhaiya ne 5 hazaar lakh udhaar liya":     0,
		"Ramesh bhaiya ne -500 udhaar liya":              0,
		"Ramesh bhaiya ne ₹-500 udhaar liya":             0,
		"Ramesh bhaiya ne 1e9 udhaar liya":               0,
		"Ramesh bhaiya ne 1e18 udhaar liya":              0,
		"Ramesh bhaiya ne 1.234 udhaar liya":             0,
		"Ramesh bhaiya ne 1.2.3 udhaar liya":             0,
		"Ramesh bhaiya ne 10,00,000 udhaar liya":         limits.Amount,
		"Ramesh bhaiya ne 99999 lakh udhaar liya":        0,
		"Ramesh bhaiya ne 9223372036854775807 udhaar":    0,
		"Ramesh bhaiya ne 5000000000000000000 udhaar":    0,
		"Ramesh bhaiya ne 1" + zeros(400) + " udhaar li": 0,
	} {
		in, _ := Rules{}.Parse(context.Background(), text, "", testCtx)
		if in.Amount != want {
			t.Errorf("%q: amount %d, want %d", text, in.Amount, want)
		}
	}
}

func zeros(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = '0'
	}
	return string(b)
}

func TestAmountsAboveTheCapAreMarkedTooBig(t *testing.T) {
	for text, tooBig := range map[string]bool{
		"Ramesh bhaiya ne 1000001 udhaar liya":             true,
		"Ramesh bhaiya ne 9223372036854775807 udhaar liya": true,
		"Ramesh bhaiya ne 99999 lakh udhaar liya":          true,
		"Ramesh bhaiya ne 10,00,000 udhaar liya":           false,
		"Ramesh bhaiya ne 1e18 udhaar liya":                false,
		"Ramesh bhaiya ne 100 lakh lakh udhaar liya":       false,
	} {
		in, _ := Rules{}.Parse(context.Background(), text, "", testCtx)
		if in.AmountTooBig != tooBig || in.Type != AddCredit {
			t.Errorf("%q: %s TooBig %v, want add_credit TooBig %v", text, in.Type, in.AmountTooBig, tooBig)
		}
	}
}

func TestQuantitiesAboveTheCapAreDropped(t *testing.T) {
	for text, want := range map[string]int{
		"aata 5000000000 bori order bhej do": 0,
		"aata 2147483647 bori order bhej do": 0,
		"aata 10000 bori order bhej do":      limits.Qty,
		"aata ki 10001 bori aa gayi":         0,
		"aata ki -5 bori aa gayi":            0,
	} {
		in, _ := Rules{}.Parse(context.Background(), text, "", testCtx)
		if in.Qty != want || in.Product != "Aata" {
			t.Errorf("%q: %s qty %d, want %d", text, in.Product, in.Qty, want)
		}
		if want == 0 && in.QtyTooBig != !UnclearNumber(text) {
			t.Errorf("%q: TooBig %v", text, in.QtyTooBig)
		}
	}
}

func TestAHugeEntryDuringSetupIsNotAShopName(t *testing.T) {
	in, _ := Rules{}.Parse(context.Background(), "Ramesh ne 5000000000 udhaar liya", "", Context{Onboarding: SetupShop})
	if in.ShopName != "" || in.Type == AddCredit {
		t.Fatalf("a huge entry during setup became %s, shop name %q", in.Type, in.ShopName)
	}
}

func TestLLMAmountsKeepTheSameCaps(t *testing.T) {
	for text, out := range map[string]string{
		"Ramesh bhaiya ne 5000000 udhaar liya": `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":5000000}`,
		"Ramesh bhaiya ne -500 udhaar liya":    `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":500}`,
		"Ramesh bhaiya ne 1e9 udhaar liya":     `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":9}`,
		"aata 50000 bori order bhej do":        `{"intent":"reorder","product":"Aata","qty":50000}`,
	} {
		in := parseWith(t, out, text)
		if in.Amount != 0 || in.Qty != 0 {
			t.Errorf("%q: amount %d qty %d were kept", text, in.Amount, in.Qty)
		}
	}
	if in := parseWith(t, `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":5000000}`, "Ramesh bhaiya ne 5000000 udhaar liya"); !in.AmountTooBig {
		t.Errorf("a model amount above the cap was not marked too big")
	}
	for _, out := range []string{
		`{"intent":"add_credit","customer":"Ramesh bhaiya","amount":26050,"amount_words":"260.50"}`,
		`{"intent":"add_credit","customer":"Ramesh bhaiya","amount":260,"amount_words":"260.50"}`,
	} {
		if in := parseWith(t, out, "Ramesh bhaiya ne 260.50 udhaar liya"); in.Amount != 0 {
			t.Errorf("%s: the model's %d for 260.50 was kept", out, in.Amount)
		}
	}
	if in := parseWith(t, `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":5000000}`, "Ramesh bhaiya ne udhaar liya"); in.AmountTooBig || in.Amount != 0 {
		t.Errorf("a huge amount the owner never said was called too big: %+v", in)
	}
	if in := parseWith(t, `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":500,"qty":50000}`, "Ramesh bhaiya ne 500 udhaar liya"); in.AmountTooBig || !in.QtyTooBig || in.Amount != 500 {
		t.Errorf("a huge count marked the amount: %+v", in)
	}
	if in := parseWith(t, `{"intent":"add_credit","customer":"Ramesh bhaiya","amount":261}`, "Ramesh bhaiya ne 260.50 udhaar liya"); in.Amount != 261 {
		t.Errorf("260.50 read by the model as 261 was dropped: %d", in.Amount)
	}
}
