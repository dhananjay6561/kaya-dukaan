package nlu

import (
	"context"
	"strings"
	"testing"
)

func TestAnUndoCanNameWhoseEntry(t *testing.T) {
	for _, c := range []struct {
		text, customer string
		helper         bool
	}{
		{"galat hai, hata do", "", false},
		{"Sharma ji wali entry hata do", "Sharma ji", false},
		{"helper wali entry hata do", "", true},
		{"हेल्पर वाली एंट्री हटा दो", "", true},
		{"undo the helper's entry", "", true},
	} {
		in, _ := Rules{}.Parse(context.Background(), c.text, "hi", testCtx)
		if in.Type != Undo || !strings.EqualFold(in.Customer, c.customer) || MentionsHelper(c.text) != c.helper {
			t.Errorf("%q: got %s %q helper %v, want undo %q helper %v", c.text, in.Type, in.Customer, MentionsHelper(c.text), c.customer, c.helper)
		}
	}
	f := &fakeChat{out: `{"intent":"undo","customer":"Sharma ji","confidence":0.9}`}
	in, err := (LLM{Client: f}).Parse(context.Background(), "Sharma ji wali entry hata do", "hi", testCtx)
	if err != nil || in.Type != Undo || in.Customer != "Sharma ji" {
		t.Fatalf("got %+v (err %v)", in, err)
	}
	if !strings.Contains(f.system, `"Ramesh wali entry hata do"), set customer`) {
		t.Error("the prompt does not say an undo may name the customer")
	}
}
