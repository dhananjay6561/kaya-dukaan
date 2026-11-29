package voice

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"sync"
	"time"
)

// TTS speaks Kaya's replies. Fixed lines ("likh diya", "awaaz saaf nahi aayi") repeat all day, so
// every rendered line is cached and replayed instead of paying for it again.
type TTS struct {
	key, voiceID, model string
	http                *http.Client

	mu    sync.Mutex
	cache map[string][]byte
	order []string
}

func NewElevenLabs(key, voiceID, model string) *TTS {
	return &TTS{key: key, voiceID: voiceID, model: model, http: &http.Client{Timeout: 30 * time.Second}, cache: map[string][]byte{}}
}

// Speak returns MP3 audio for text.
func (t *TTS) Speak(ctx context.Context, text string) ([]byte, error) {
	sum := sha1.Sum([]byte(t.voiceID + "|" + text))
	k := hex.EncodeToString(sum[:])
	t.mu.Lock()
	if b, ok := t.cache[k]; ok {
		t.mu.Unlock()
		return b, nil
	}
	t.mu.Unlock()

	body, _ := json.Marshal(map[string]any{
		"text":     text,
		"model_id": t.model,
		"voice_settings": map[string]any{
			"stability": 0.5, "similarity_boost": 0.8,
		},
	})
	url := fmt.Sprintf("https://api.elevenlabs.io/v1/text-to-speech/%s?output_format=mp3_44100_128", t.voiceID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("xi-api-key", t.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	audio, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		msg := string(audio)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("elevenlabs: %d %s", resp.StatusCode, msg)
	}

	t.mu.Lock()
	t.cache[k] = audio
	t.order = append(t.order, k)
	if len(t.order) > 300 {
		delete(t.cache, t.order[0])
		t.order = t.order[1:]
	}
	t.mu.Unlock()
	return audio, nil
}

// ToVoiceNote converts audio to the OGG/Opus format WhatsApp plays as a voice note, and returns its length in seconds.
func ToVoiceNote(ctx context.Context, audio []byte) ([]byte, uint32, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-i", "pipe:0",
		"-ac", "1", "-ar", "48000", "-c:a", "libopus", "-b:a", "32k", "-application", "voip", "-f", "ogg", "pipe:1")
	cmd.Stdin = bytes.NewReader(audio)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, 0, fmt.Errorf("ffmpeg: %v %s", err, errb.String())
	}
	return out.Bytes(), Duration(ctx, out.Bytes()), nil
}

// Duration asks ffprobe for the audio length in whole seconds; 0 if unknown.
func Duration(ctx context.Context, audio []byte) uint32 {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", "pipe:0")
	cmd.Stdin = bytes.NewReader(audio)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	var secs float64
	fmt.Sscanf(string(bytes.TrimSpace(out)), "%f", &secs)
	return uint32(secs + 0.5)
}

// FFmpegAvailable reports whether ffmpeg is on PATH.
func FFmpegAvailable() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}
