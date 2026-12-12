package voice

import (
	"context"
	"os/exec"
	"testing"
)

func TestSilentReadsTheWholeRecordingsReport(t *testing.T) {
	const probe = "[Parsed_volumedetect_0 @ 0x1] n_samples: 0\n"
	for report, want := range map[string]bool{
		probe + "[Parsed_volumedetect_0 @ 0x2] n_samples: 16000\n[Parsed_volumedetect_0 @ 0x2] max_volume: -91.0 dB\n": true,
		probe + "[Parsed_volumedetect_0 @ 0x2] n_samples: 16000\n[Parsed_volumedetect_0 @ 0x2] max_volume: -48.5 dB\n": true,
		probe + "[Parsed_volumedetect_0 @ 0x2] n_samples: 16000\n[Parsed_volumedetect_0 @ 0x2] max_volume: -inf dB\n":  true,
		probe + "[Parsed_volumedetect_0 @ 0x2] n_samples: 4000\n[Parsed_volumedetect_0 @ 0x2] max_volume: -6.0 dB\n":   true,
		probe + "[Parsed_volumedetect_0 @ 0x2] n_samples: 48000\n[Parsed_volumedetect_0 @ 0x2] max_volume: -18.2 dB\n": false,
		probe + "[Parsed_volumedetect_0 @ 0x2] n_samples: 16000\n[Parsed_volumedetect_0 @ 0x2] max_volume: 0.0 dB\n":   false,
		"Invalid data found when processing input": false,
	} {
		if got := silent(report); got != want {
			t.Errorf("silent = %v, want %v for\n%s", got, want, report)
		}
	}
}

func TestSilenceIsToldFromSpeechLevelSound(t *testing.T) {
	if !FFmpegAvailable() {
		t.Skip("ffmpeg not installed")
	}
	ctx := context.Background()
	silence, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono",
		"-t", "1", "-c:a", "libopus", "-f", "ogg", "pipe:1").Output()
	if err != nil {
		t.Fatalf("make silence: %v", err)
	}
	if !Silent(ctx, silence) {
		t.Fatal("a second of silence was not called silent")
	}
	if Silent(ctx, sineMP3(t)) {
		t.Fatal("a clear tone was called silent")
	}
	if Silent(ctx, []byte("OggS not really audio")) {
		t.Fatal("audio ffmpeg cannot read was called silent")
	}
}
