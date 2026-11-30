package agent

import (
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

func TestStockStatusIsAlwaysSaid(t *testing.T) {
	tr := &turn{lang: "hi"}
	cases := []struct {
		p    store.Product
		want string
	}{
		{store.Product{Name: "Cheeni", Unit: "bori", Stock: 0, ReorderLevel: 3}, "Cheeni का स्टॉक खत्म हो गया है।"},
		{store.Product{Name: "Aata", Unit: "bori", Stock: 2, ReorderLevel: 5}, "Aata का स्टॉक कम है, सिर्फ़ 2 bori।"},
		{store.Product{Name: "Chawal", Unit: "bori", Stock: 6, ReorderLevel: 4}, "Chawal अभी 6 bori स्टॉक में है।"},
	}
	for _, c := range cases {
		p := c.p
		text, _ := tr.stockStatus(&p).in("hi")
		if text != c.want {
			t.Errorf("%s at %d: got %q want %q", p.Name, p.Stock, text, c.want)
		}
	}
	en, _ := tr.stockStatus(&store.Product{Name: "Cheeni", Stock: 0, ReorderLevel: 3}).in("en")
	if !strings.Contains(en, "out of stock") {
		t.Errorf("English out of stock: %q", en)
	}
}

func TestOutOfStockLinesNameTheProblem(t *testing.T) {
	for _, l := range []line{lStockOutAsk.f("Cheeni", "Shree Balaji Agencies", 5, "bori"), lStockNowOut.f("Cheeni", 2, "bori", "Cheeni")} {
		text, speak := l.in("hi")
		if !strings.Contains(text, "खत्म") || !strings.Contains(speak, "खत्म") {
			t.Errorf("out of stock not said plainly: %q", text)
		}
	}
}

func TestEmptiedStockIsNotAlsoCalledLow(t *testing.T) {
	l := lStockNowOut.f("Cheeni", 2, "bori", "Cheeni").join(lOrderAskShort.f("Shree Balaji Agencies", 5, "bori"))
	text, _ := l.in("hi")
	if strings.Contains(text, "कम है") {
		t.Fatalf("out of stock should not also say low: %q", text)
	}
}
