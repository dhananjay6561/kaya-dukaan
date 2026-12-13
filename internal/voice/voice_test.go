package voice

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestTagOnlyForModelsThatReadTags(t *testing.T) {
	o := DefaultOptions()
	o.Model = "eleven_v4"
	v4 := NewElevenLabs("k", "v", o)
	if got := v4.body("नमस्ते")["text"]; got != "[warm, friendly] नमस्ते" {
		t.Fatalf("v4 text: %q", got)
	}
	o.Model = "eleven_v3"
	if got := NewElevenLabs("k", "v", o).body("नमस्ते")["text"]; got != "[warm, friendly] नमस्ते" {
		t.Fatalf("v3 text: %q", got)
	}
	flash := NewElevenLabs("k", "v", DefaultOptions())
	if got := flash.body("नमस्ते")["text"]; got != "नमस्ते" {
		t.Fatalf("a model without tag support would read the tag aloud: %q", got)
	}
	if _, ok := flash.body("x")["voice_settings"].(map[string]any)["style"]; !ok {
		t.Fatal("non-tag models should get the style setting")
	}
	if _, ok := v4.body("x")["voice_settings"].(map[string]any)["style"]; ok {
		t.Fatal("tag models take direction from the tag, not style")
	}
}

func TestFlashIsTheDefaultVoice(t *testing.T) {
	o := DefaultOptions()
	if o.Model != "eleven_flash_v2_5" {
		t.Fatalf("default model %q, want Flash", o.Model)
	}
	b := NewElevenLabs("k", "v", o).body("likh diya")
	if b["model_id"] != "eleven_flash_v2_5" || b["text"] != "likh diya" {
		t.Fatalf("the default request is %v", b)
	}
}

func TestDefaultsAreSoft(t *testing.T) {
	o := DefaultOptions()
	if o.SpeakerBoost {
		t.Fatal("speaker boost sharpens the clone; keep it off by default")
	}
	if o.Similarity > 0.7 {
		t.Fatalf("high similarity copies the clone's harshness: %v", o.Similarity)
	}
	if !o.Warm {
		t.Fatal("the soft EQ should be on by default")
	}
}

func TestALineRenderedTwiceAtOnceIsCachedOnce(t *testing.T) {
	tts := NewElevenLabs("k", "v", DefaultOptions())
	tts.keep("likh diya", []byte("first"))
	tts.keep("likh diya", []byte("second"))
	for i := 0; i < cachedLines-1; i++ {
		tts.keep(fmt.Sprint("line ", i), []byte("x"))
	}
	if _, ok := tts.cache["likh diya"]; !ok {
		t.Fatal("a line among the last 300 was evicted early")
	}
	if len(tts.order) != len(tts.cache) {
		t.Fatalf("%d lines listed for %d cached", len(tts.order), len(tts.cache))
	}
}

func TestWarmFilterRuns(t *testing.T) {
	if !FFmpegAvailable() {
		t.Skip("ffmpeg not installed")
	}
	ctx := context.Background()
	tone, _, err := ToVoiceNote(ctx, sineMP3(t))
	if err != nil || len(tone) == 0 {
		t.Fatalf("voice note: %v", err)
	}
	soft, err := warm(ctx, sineMP3(t))
	if err != nil || len(soft) < 100 {
		t.Fatalf("warm filter failed: %v", err)
	}
	if !strings.HasPrefix(string(soft[:3]), "ID3") && soft[0] != 0xFF {
		t.Fatal("warm output is not mp3")
	}
}

func TestTheCacheIsBoundedByBytes(t *testing.T) {
	tts := NewElevenLabs("k", "v", DefaultOptions())
	for i := 0; i < 100; i++ {
		tts.keep(fmt.Sprint("line ", i), make([]byte, 1<<20))
	}
	total := 0
	for _, b := range tts.cache {
		total += len(b)
	}
	if total > 32<<20 {
		t.Fatalf("100 distinct 1 MB lines kept %d MB", total>>20)
	}
	if _, ok := tts.cache["line 99"]; !ok {
		t.Fatal("the newest line was not kept")
	}
	if len(tts.order) != len(tts.cache) {
		t.Fatalf("%d lines listed for %d cached", len(tts.order), len(tts.cache))
	}
	tts.keep("a very long line", make([]byte, 8<<20))
	if _, ok := tts.cache["a very long line"]; ok {
		t.Fatal("an 8 MB line was cached")
	}
	if _, ok := tts.cache["line 99"]; !ok {
		t.Fatal("a line too big to cache pushed out the others")
	}
}
