package voice

import (
	"os/exec"
	"testing"
)

func sineMP3(t *testing.T) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "sine=f=440:d=1", "-f", "mp3", "pipe:1").Output()
	if err != nil {
		t.Fatalf("make test tone: %v", err)
	}
	return out
}
