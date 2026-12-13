package nlu

import (
	"context"
	"strings"
	"testing"
)

func TestLLMPromptCoversSharedNamesDatesAndStock(t *testing.T) {
	f := &fakeChat{out: `{"intent":"payment","customer":"Ramesh","amount":300,"amount_words":"300"}`}
	if _, err := (LLM{Client: f}).Parse(context.Background(), "Ramesh ne 15 tarikh ko 300 diye", "hi", testCtx); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"A name two known customers share", "15 tarikh ko", "also for a product not in the list", "who all owe money?"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt is missing %q", want)
		}
	}
}
