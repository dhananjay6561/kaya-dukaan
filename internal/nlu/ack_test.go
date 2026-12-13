package nlu

import (
	"context"
	"strings"
	"testing"
)

var (
	bareAcks = []string{"ok", "Ok", "okay", "k", "theek", "theek hai", "thik", "sahi", "achha", "accha", "done", "noted", "hmm", "👍", "👍🏽", "👌",
		"ठीक है", "ओके", "अच्छा", "सही", "Okay.", "fine", "ಸರಿ", "சரி"}
	clearYeses = []string{"haan", "haan ji", "ha", "yes", "haan bhej do", "bhej do", "kar do", "yes send", "ok bhej do", "theek hai, bhej do",
		"हाँ", "हां जी", "Haan", "Haan, bhej do", "Haan, yaad dilao", "हाँ, भेज दो", "हाँ, याद दिलाओ", "Yes", "Yes, send it", "Yes, remind them",
		"ಹೌದು", "ஆமா"}
	clearNos = []string{"nahi", "नहीं", "no", "Nahi", "ok nahi", "mat bhejo", "ಇಲ್ಲ", "இல்லை"}
)

func TestABareOkIsAnAckNotAYes(t *testing.T) {
	for _, asking := range []string{"", "confirm"} {
		for _, text := range bareAcks {
			in, _ := Rules{}.Parse(context.Background(), text, "hi", Context{Asking: asking})
			if in.Type != Ack {
				t.Errorf("asking %q, %q: got %s, want ack", asking, text, in.Type)
			}
		}
	}
}

func TestAClearYesConfirms(t *testing.T) {
	for _, text := range clearYeses {
		in, _ := Rules{}.Parse(context.Background(), text, "hi", Context{Asking: "confirm"})
		if in.Type != Yes {
			t.Errorf("%q: got %s, want yes", text, in.Type)
		}
	}
}

func TestANoStaysANo(t *testing.T) {
	for _, asking := range []string{"", "confirm"} {
		for _, text := range clearNos {
			in, _ := Rules{}.Parse(context.Background(), text, "hi", Context{Asking: asking})
			if in.Type != No {
				t.Errorf("asking %q, %q: got %s, want no", asking, text, in.Type)
			}
		}
	}
}

func TestAnOkIsNeverANameInSetup(t *testing.T) {
	for _, text := range []string{"theek hai", "👍", "achha", "ठीक है", "hmm"} {
		for _, step := range []string{SetupShop, SetupOwner} {
			if in := setupParse(t, text, step); in.ShopName != "" || in.OwnerName != "" {
				t.Errorf("%s, %q was taken as a name: %+v", step, text, in)
			}
		}
	}
}

func TestTheModelsYesToABareOkIsAnAck(t *testing.T) {
	for _, text := range bareAcks {
		if in := parseWith(t, `{"intent":"yes","confidence":0.95}`, text); in.Type != Ack {
			t.Errorf("%q: the model's yes was kept as %s, want ack", text, in.Type)
		}
		if in := parseWith(t, `{"intent":"ack","confidence":0.95}`, text); in.Type != Ack {
			t.Errorf("%q: the model's ack came back as %s", text, in.Type)
		}
	}
	for _, text := range clearYeses {
		if in := parseWith(t, `{"intent":"yes","confidence":0.95}`, text); in.Type != Yes {
			t.Errorf("%q: the model's clear yes came back as %s", text, in.Type)
		}
	}
}

func TestThePromptTellsAckFromYes(t *testing.T) {
	for _, want := range []string{`ack = a bare acknowledgement`, `Use ack, never yes`, `"bhej do"`} {
		if !strings.Contains(systemPrompt, want) {
			t.Errorf("the prompt is missing %q", want)
		}
	}
}
