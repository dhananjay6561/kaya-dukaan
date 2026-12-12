package nlu

import (
	"context"
	"strings"
	"testing"
)

func TestRulesHelperIntents(t *testing.T) {
	for _, c := range []struct{ text, intent, helper string }{
		{"Helper add karo", AddHelper, ""},
		{"ek helper jodo", AddHelper, ""},
		{"add a helper", AddHelper, ""},
		{"हेल्पर ऐड करो", AddHelper, ""},
		{"हेल्पर जोड़ो", AddHelper, ""},
		{"हेल्पर हटाओ", RemoveHelper, ""},
		{"Helpers dikhao", ListHelpers, ""},
		{"mere helper kaun kaun hain?", ListHelpers, ""},
		{"show my helpers", ListHelpers, ""},
		{"helper hatao", RemoveHelper, ""},
		{"98xxxx12 ko hatao", RemoveHelper, "98xxxx12"},
		{"last helper hatao", RemoveHelper, ""},
		{"pichhla helper hata do", RemoveHelper, ""},
		{"remove last helper", RemoveHelper, ""},
		{"helper 2 ko hatao", RemoveHelper, ""},
		{"jama karne wala helper hatao", RemoveHelper, ""},
		{"98XXXX12 wale helper ko hata do", RemoveHelper, "98xxxx12"},
		{"remove helper 98****12", RemoveHelper, "98xxxx12"},
		{"9812345612 ko hata do", RemoveHelper, "9812345612"},
		{"+91 98123 45612 ko nikalo", RemoveHelper, "919812345612"},
		{"galat hai, hata do", Undo, ""},
		{"Ramesh ke 200 hata do", Undo, ""},
		{"help", Help, ""},
		{"Ramesh ne 200 udhaar liya", AddCredit, ""},
	} {
		in, _ := Rules{}.Parse(context.Background(), c.text, "hi", testCtx)
		if in.Type != c.intent || in.Helper != c.helper {
			t.Errorf("%q: got %s %q, want %s %q", c.text, in.Type, in.Helper, c.intent, c.helper)
		}
	}
}

func TestJoinCode(t *testing.T) {
	for text, want := range map[string]string{
		"482913":        "482913",
		" 482913 ":      "482913",
		"482 913":       "482913",
		"482-913":       "482913",
		"Code: 482913":  "482913",
		"code 482 913.": "482913",
		"कोड ४८२९१३":    "482913",
		"4829135":       "",
		"48291":         "",
		"Ramesh 482913": "",
		"482913 udhaar": "",
		"9812345612":    "",
		"":              "",
	} {
		if got := JoinCode(text); got != want {
			t.Errorf("JoinCode(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestLLMHelperNumberComesFromTheMessage(t *testing.T) {
	in := parseWith(t, `{"intent":"remove_helper","helper":"9999999999","confidence":0.9}`, "98xxxx12 ko hatao")
	if in.Type != RemoveHelper || in.Helper != "98xxxx12" {
		t.Fatalf("got %s %q, want remove_helper with the number said", in.Type, in.Helper)
	}
	in = parseWith(t, `{"intent":"remove_helper","helper":"9812345612"}`, "helper hatao")
	if in.Helper != "" {
		t.Fatalf("a number the owner never said was kept: %q", in.Helper)
	}
	in = parseWith(t, `{"intent":"add_helper","helper":"9812345612"}`, "helper add karo")
	if in.Type != AddHelper || in.Helper != "" {
		t.Fatalf("got %s %q", in.Type, in.Helper)
	}
	f := &fakeChat{out: `{"intent":"list_helpers"}`}
	if in, err := (LLM{Client: f}).Parse(context.Background(), "helpers dikhao", "hi", testCtx); err != nil || in.Type != ListHelpers {
		t.Fatalf("got %+v (err %v)", in, err)
	}
	for _, want := range []string{"add_helper", "list_helpers", "remove_helper", "removing the last entry is undo", "helper ne galat likha, hata do"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt is missing %q", want)
		}
	}
}

func TestHelperWordsInEntriesStayEntries(t *testing.T) {
	ctx := testCtx
	ctx.Customers = append(ctx.Customers, Candidate{ID: 9, Name: "Raju Naik", Aliases: []string{"raju"}})
	for _, c := range []struct{ text, intent string }{
		{"helper ne galat likha, hata do", Undo},
		{"helper wali entry hata do", Undo},
		{"helper ki last entry hatao", Undo},
		{"delete helper entry", Unknown},
		{"Raju helper ko 500 udhaar diya", AddCredit},
		{"helper ko 200 diye", AddCredit},
		{"staff ka hisaab sunao", Summary},
		{"helper ko paanch sau diye", AddCredit},
		{"हेल्पर को पाँच सौ दिए", AddCredit},
		{"helper ne do sau ka saman liya", AddCredit},
		{"Raju helper ka?", Balance},
	} {
		in, _ := Rules{}.Parse(context.Background(), c.text, "hi", ctx)
		if in.Type != c.intent {
			t.Errorf("%q: got %s, want %s", c.text, in.Type, c.intent)
		}
	}
}

func TestJoinCodeInAShortMessageThatNamesIt(t *testing.T) {
	for text, want := range map[string]string{
		"mera code 268271 hai": "268271",
		"हेल्पर के फ़ोन से मुझे ये कोड भेजिए: 268271। ये दस मिनट चलेगा।": "268271",
		"code 268271, Ramesh ne 200 liya":                                               "",
		"From your helper's phone, send me this code: 268271. It works for 10 minutes.": "268271",
		"Helper ke phone se mujhe ye code bhejiye: 268271. Ye 10 minute chalega.":       "268271",
		"mera pin code 560001 hai":                                                      "",
		"Ramesh ne 268271 liya":                                                         "",
	} {
		if got := JoinCode(text); got != want {
			t.Errorf("JoinCode(%q) = %q, want %q", text, got, want)
		}
	}
}
