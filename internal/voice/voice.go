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
	"strings"
	"sync"
	"time"
)

// TTS speaks Kaya's replies. Fixed lines ("likh diya", "awaaz saaf nahi aayi") repeat all day, so
// every rendered line is cached and replayed instead of paying for it again.
type TTS struct {
	key, voiceID string
	opts         Options
	http         *http.Client

	mu    sync.Mutex
	cache map[string][]byte
	order []string
	bytes int
}

// Options shape how Kaya sounds. The defaults aim for a warm, friendly shopkeeper's helper rather
// than a crisp announcer: a less rigid delivery, no speaker boost (it sharpens the clone), and a
// soft EQ afterwards that tames the harsh highs.
type Options struct {
	Model        string
	Stability    float64
	Similarity   float64
	Style        float64
	Speed        float64
	SpeakerBoost bool
	Tag          string // audio tag for v3/v4 models, e.g. "[warm, friendly]"
	Warm         bool   // run the soft EQ (needs ffmpeg)
}

func DefaultOptions() Options {
	return Options{Model: "eleven_v4", Stability: 0.5, Similarity: 0.65, Style: 0.3, Speed: 1.05, Tag: "[warm, friendly]", Warm: true}
}

func NewElevenLabs(key, voiceID string, opts Options) *TTS {
	return &TTS{key: key, voiceID: voiceID, opts: opts, http: &http.Client{Timeout: 30 * time.Second}, cache: map[string][]byte{}}
}

// takesTags reports whether the model reads audio tags like "[warm]" as direction, not words.
func takesTags(model string) bool {
	return strings.HasPrefix(model, "eleven_v3") || strings.HasPrefix(model, "eleven_v4")
}

// body is the ElevenLabs request for text.
func (t *TTS) body(text string) map[string]any {
	o := t.opts
	if o.Tag != "" && takesTags(o.Model) {
		text = o.Tag + " " + text
	}
	settings := map[string]any{"stability": o.Stability, "similarity_boost": o.Similarity, "use_speaker_boost": o.SpeakerBoost}
	if o.Style > 0 && !takesTags(o.Model) {
		settings["style"] = o.Style
	}
	if o.Speed > 0 {
		settings["speed"] = o.Speed
	}
	return map[string]any{"text": text, "model_id": o.Model, "voice_settings": settings}
}

// WarmFilter softens a bright, sharp clone: less low rumble, a touch of body around 220 Hz,
// gentler highs, de-essing and light compression.
const WarmFilter = "highpass=f=70,equalizer=f=220:t=q:w=1:g=2,treble=g=-4:f=5500,deesser=i=0.4,acompressor=threshold=-18dB:ratio=2:attack=10:release=150"

func warm(ctx context.Context, mp3 []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-i", "pipe:0", "-af", WarmFilter, "-ar", "44100", "-b:a", "128k", "-f", "mp3", "pipe:1")
	cmd.Stdin = bytes.NewReader(mp3)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg warm: %v %s", err, errb.String())
	}
	return out.Bytes(), nil
}

// Speak returns MP3 audio for text.
func (t *TTS) Speak(ctx context.Context, text string) ([]byte, error) {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%+v|%s", t.voiceID, t.opts, text)))
	k := hex.EncodeToString(sum[:])
	t.mu.Lock()
	if b, ok := t.cache[k]; ok {
		t.mu.Unlock()
		return b, nil
	}
	t.mu.Unlock()

	body, _ := json.Marshal(t.body(text))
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
	if t.opts.Warm && FFmpegAvailable() {
		if soft, err := warm(ctx, audio); err == nil {
			audio = soft
		}
	}

	t.keep(k, audio)
	return audio, nil
}

const (
	cachedLines = 300
	cachedBytes = 32 << 20
	// cachedLine is the longest line kept: the fixed lines worth caching are short, and one long
	// line must not push them all out.
	cachedLine = 1 << 20
)

// keep caches one rendered line, dropping the oldest past cachedLines or cachedBytes. Two replies
// can render the same line at once; it is listed once, or its stale second listing would later
// evict it early.
func (t *TTS) keep(k string, audio []byte) {
	if len(audio) > cachedLine {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.cache[k]; ok {
		return
	}
	t.cache[k] = audio
	t.order = append(t.order, k)
	t.bytes += len(audio)
	for len(t.order) > cachedLines || t.bytes > cachedBytes {
		t.bytes -= len(t.cache[t.order[0]])
		delete(t.cache, t.order[0])
		t.order = t.order[1:]
	}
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
	if _, err := fmt.Sscanf(string(bytes.TrimSpace(out)), "%f", &secs); err != nil {
		return 0
	}
	return uint32(secs + 0.5)
}

// FFmpegAvailable reports whether ffmpeg is on PATH.
func FFmpegAvailable() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}
