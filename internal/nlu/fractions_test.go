package nlu

import (
	"context"
	"testing"
)

func TestHalvesAndQuartersInDevanagari(t *testing.T) {
	for text, want := range map[string]int64{
		"साढ़े तीन सौ": 350, "साढे चार सौ": 450, "सवा दो सौ": 225, "पौने पाँच सौ": 475,
		"साढ़े छह हज़ार": 6500, "सवा दो हज़ार": 2250, "पौने तीन हज़ार": 2750,
		"सवा सौ": 125, "सवा हज़ार": 1250, "पौने हज़ार": 750, "sava sau": 125, "sawa hazaar": 1250,
	} {
		nums := Numbers(Tokens(text))
		if len(nums) != 1 || nums[0].Int() != want {
			t.Errorf("%q: got %+v, want %d", text, nums, want)
		}
	}
	in, _ := Rules{}.Parse(context.Background(), "शर्मा जी ने साढ़े सात सौ जमा किए", "hi", testCtx)
	if in.Type != Payment || in.Amount != 750 {
		t.Fatalf("got %s %d, want a payment of 750", in.Type, in.Amount)
	}
}
