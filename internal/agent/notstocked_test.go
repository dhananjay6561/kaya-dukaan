package agent

import (
	"context"
	"testing"
)

func TestGoodsTheShopDoesNotKeepAreSaidSo(t *testing.T) {
	ctx := context.Background()
	for text, want := range map[string]string{
		"maggi ke kitne packet bache hain?": "Maggi आपके स्टॉक में नहीं है।",
		"maida ki 4 bori aa gayi":           "Maida आपके स्टॉक में नहीं है।",
		"surf ke 2 dibbe bik gaye":          "Surf आपके स्टॉक में नहीं है।",
	} {
		r := newRig(t)
		before, err := r.st.EntriesEver(ctx, r.shop)
		if err != nil {
			t.Fatal(err)
		}
		if rep := r.say(text); rep.Text != want {
			t.Errorf("%q: got %q, want %q", text, rep.Text, want)
		}
		if after, err := r.st.EntriesEver(ctx, r.shop); err != nil || after != before {
			t.Errorf("%q wrote an entry: %d to %d (err %v)", text, before, after, err)
		}
		if p, err := r.st.GetPending(ctx, r.shop); err != nil || p != nil {
			t.Errorf("%q left a question waiting: %+v (err %v)", text, p, err)
		}
	}
}

func TestStockLinesForKnownGoodsStillMoveStock(t *testing.T) {
	r := newRig(t)
	r.expect("cheeni ki 3 bori aa gayi", "Cheeni की 3 bori जोड़ दी")
	r.expect("we got 2 bags of rice", "2 bori")
	r.expect("who all owe money?", "Most due:")
}
