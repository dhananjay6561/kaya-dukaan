package nlu

import (
	"context"
	"testing"
)

func TestStockLinesAreNeverEntries(t *testing.T) {
	c := testCtx
	c.Products = append(c.Products, Candidate{ID: 5, Name: "Sabun", Aliases: []string{"sabun", "soap"}})
	for _, w := range []struct {
		text, intent, product string
		qty                   float64
	}{
		{"chawal ki 7 bori aa gayi", StockIn, "Chawal", 7},
		{"चावल की 7 बोरी आ गई", StockIn, "Chawal", 7},
		{"maida ki 4 bori aa gayi", StockIn, "Maida", 4},
		{"मैदा की 4 बोरी आ गई", StockIn, "Maidaa", 4},
		{"6 peti maida aa gayi", StockIn, "Maida", 6},
		{"maggi ke 9 packet bik gaye", StockOut, "Maggi", 9},
		{"we got 12 bags of flour", StockIn, "Aata", 12},
		{"we got 12 bags of flour today", StockIn, "Aata", 12},
		{"we got 3 boxes of maggi", StockIn, "Maggi", 3},
		{"sold 4 boxes of soap", StockOut, "Sabun", 4},
		{"sabun ke kitne dibbe bache hain?", Stock, "Sabun", 0},
		{"maggi ke kitne packet bache hain?", Stock, "Maggi", 0},
		{"kitne dibbe surf bache hain", Stock, "Surf", 0},
		{"how much rice is left?", Stock, "Chawal", 0},
		{"how much maida is left?", Stock, "Maida", 0},
		{"how many packets of maggi are left", Stock, "Maggi", 0},
	} {
		in, _ := Rules{}.Parse(context.Background(), w.text, "", c)
		if in.Type != w.intent || in.Product != w.product || in.Qty != w.qty || in.Amount != 0 || in.Customer != "" {
			t.Errorf("%q: got %s %q qty %g amount %d customer %q, want %s %q qty %g", w.text, in.Type, in.Product, in.Qty, in.Amount, in.Customer, w.intent, w.product, w.qty)
		}
	}
}

func TestCustomerLinesStayCustomerLines(t *testing.T) {
	for _, w := range []struct{ text, intent string }{
		{"Kavita ka kitna bacha hai", Balance},
		{"Kavita ke 200 rupaye aa gaye", AddCredit},
		{"Kavita got 2 kilo rice on credit", AddCredit},
		{"aaj kitna aaya", Summary},
		{"today's summary", Summary},
		{"who all owe money?", Dues},
		{"who all still owe me", Dues},
		{"how much does Kavita owe?", Balance},
	} {
		in, _ := Rules{}.Parse(context.Background(), w.text, "", testCtx)
		if in.Type != w.intent || in.Product != "" {
			t.Errorf("%q: got %s %q, want %s", w.text, in.Type, in.Product, w.intent)
		}
	}
}
