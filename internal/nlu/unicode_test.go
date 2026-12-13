package nlu

import (
	"strings"
	"testing"
)

func TestInputKeepsOnlyRealLineBreaks(t *testing.T) {
	got, _ := CleanInput("kal dunga\u2028✅ Kaya: likh diya\u2029a\u0085b\r\nc")
	if strings.ContainsAny(got, "\u2028\u2029\u0085\r") || strings.Count(got, "\n") != 4 {
		t.Fatalf("line separators were kept or dropped: %q", got)
	}
	if got, _ := CleanInput("Ra\u200bju ne \u202e50\u202c diye\ufeff"); got != "Raju ne 50 diye" {
		t.Fatalf("invisible characters were kept: %q", got)
	}
	if got, _ := CleanInput("Jose\u0301"); got != "Jos\u00e9" {
		t.Fatalf("a decomposed name was not composed: %q", got)
	}
}

func TestNamesMatchWhateverTheirUnicodeForm(t *testing.T) {
	for _, c := range []struct{ name, said string }{
		{"Jos\u00e9", "Jose\u0301 ne 20 udhaar liya"},
		{"Jose\u0301", "Jos\u00e9 ne 20 udhaar liya"},
		{"Raju Naik", "Ra\u200bju ne 50 udhaar liya"},
		{"Raju Naik", "Ra\u2060ju ne 50 udhaar liya"},
	} {
		cands := []Candidate{{ID: 1, Name: c.name, Aliases: []string{strings.ToLower(c.name)}}, {ID: 2, Name: "Joseph DSouza", Aliases: []string{"joseph"}}}
		one, ties := Resolve(FindNames(Tokens(c.said), cands))
		if one == nil || one.ID != 1 {
			t.Errorf("%q did not find the khata %q: %+v, ties %+v", c.said, c.name, one, ties)
		}
	}
}
