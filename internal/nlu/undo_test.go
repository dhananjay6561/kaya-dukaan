package nlu

import (
	"context"
	"strings"
	"testing"
)

func TestReminderWordsLeaveThePauseWordsAlone(t *testing.T) {
	for text, want := range map[string]string{
		"STOP":               WantStop,
		"stop.":              WantStop,
		"unsubscribe":        WantStop,
		"mat bhejo":          WantStop,
		"START":              WantStart,
		"band karo":          "",
		"chalu karo":         "",
		"ruk jao":            "",
		"Ramesh ne 500 diye": "",
	} {
		if got := ReminderWord(text); got != want {
			t.Errorf("ReminderWord(%q) = %q, want %q", text, got, want)
		}
	}
}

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
		{"Mahesh wali entry hata do", "Mahesh", false},
		{"ye wali entry hata do", "", false},
		{"pichhli entry hata do", "", false},
		{"aaj wali entry hata do", "", false},
		{"abhi wali entry hata do", "", false},
		{"upar wali entry hata do", "", false},
		{"neeche wali entry hata do", "", false},
		{"pehli wali entry hata do", "", false},
		{"doosri wali entry hata do", "", false},
		{"kal wali entry hata do", "", false},
		{"260.50 wali entry hata do", "", false},
		{"500 wali entry hata do", "", false},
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
