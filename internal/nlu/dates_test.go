package nlu

import (
	"context"
	"testing"
)

func TestADateNeverChangesAnEntry(t *testing.T) {
	for _, c := range []struct {
		text, intent string
		amount       int64
	}{
		{"Lakshmi ne 12 tarikh ko 450 diye", Payment, 450},
		{"Lakshmi ne 12 date ko 450 diye", Payment, 450},
		{"Lakshmi ne 12th ko 450 diye", Payment, 450},
		{"Lakshmi ne kal ko 450 diye", Payment, 450},
		{"Lakshmi ne somvar ko 450 diye", Payment, 450},
		{"Lakshmi ne kal 450 diye", Payment, 450},
		{"Lakshmi ne 450 diye 12 tarikh ko", Payment, 450},
		{"लक्ष्मी ने 12 तारीख को 450 दिए", Payment, 450},
		{"Lakshmi ko 12 tarikh ko 450 diye", AddCredit, 450},
		{"Lakshmi ko 450 diye", AddCredit, 450},
	} {
		in, _ := Rules{}.Parse(context.Background(), c.text, "hi", testCtx)
		if in.Type != c.intent || in.Amount != c.amount || in.Customer == "" {
			t.Errorf("%q: got %s %d for %q, want %s %d", c.text, in.Type, in.Amount, in.Customer, c.intent, c.amount)
		}
	}
}
