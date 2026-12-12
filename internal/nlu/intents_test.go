package nlu

import (
	"slices"
	"strings"
	"testing"
)

func TestTheModelIsOfferedEveryIntent(t *testing.T) {
	_, rest, ok := strings.Cut(systemPrompt, `"intent": one of `)
	if !ok {
		t.Fatal("the prompt lists no intents")
	}
	list, _, _ := strings.Cut(rest, "\n")
	offered := strings.Split(list, ", ")
	slices.Sort(offered)
	if !slices.Equal(offered, Intents()) {
		t.Fatalf("the prompt offers %v\nthe parser accepts %v", offered, Intents())
	}
}
