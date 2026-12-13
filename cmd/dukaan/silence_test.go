package main

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/voice"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

func TestASilentVoiceNoteIsNeverHeardAsWords(t *testing.T) {
	if !voice.FFmpegAvailable() {
		t.Skip("ffmpeg not installed")
	}
	silence, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono",
		"-t", "1", "-c:a", "libopus", "-f", "ogg", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	g := &fakeGroq{heard: "झाल झाल", said: `{"intent":"unknown","confidence":0.9}`}
	h.withGroq(g)
	out, err := handleWhatsApp(context.Background(), h.srv, h.ag, h.st, "", wa.Incoming{Phone: ownerA, Audio: silence, AudioMime: "audio/ogg; codecs=opus"})
	if err != nil || out == nil {
		t.Fatalf("reply %+v (%v)", out, err)
	}
	if g.stt != 0 || strings.Contains(out.Text, "झाल") {
		t.Fatalf("a second of silence went to speech to text (%d calls) and came back as %q", g.stt, out.Text)
	}
	if !strings.Contains(out.Text, "आवाज़ साफ़ नहीं आई") && !strings.Contains(out.Text, "Awaaz saaf nahi aayi") {
		t.Fatalf("a silent voice note got %q, want the not-clear line", out.Text)
	}
	var said int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM messages WHERE shop_id = $1 AND text LIKE '%झाल%'`, shop).Scan(&said); err != nil || said != 0 {
		t.Fatalf("silence was kept as words: %d (%v)", said, err)
	}
}
