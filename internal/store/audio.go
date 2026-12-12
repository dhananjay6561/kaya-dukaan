package store

import (
	"errors"
	"strings"
	"time"
)

var (
	// ErrNotAudio means a recording was sent as something other than audio, like a web page.
	ErrNotAudio = errors.New("not an audio recording")
	// ErrAudioQuota means the shop stored its day's worth of recordings; the message still counts.
	ErrAudioQuota = errors.New("the shop's recordings for today are used up")
)

// AudioQuota bounds what recordings can take on disk: Day is the bytes one shop may store in 24
// hours, and a recording is kept for Keep.
type AudioQuota struct {
	Day  int64
	Keep time.Duration
}

func DefaultAudioQuota() AudioQuota { return AudioQuota{Day: 30 << 20, Keep: 30 * 24 * time.Hour} }

var audioTypes = map[string]bool{
	"audio/webm": true, "audio/ogg": true, "audio/mpeg": true, "audio/mp4": true, "audio/aac": true,
	"audio/wav": true, "audio/x-wav": true, "audio/wave": true, "audio/x-m4a": true, "audio/opus": true,
	"audio/flac": true, "audio/x-flac": true,
}

// AudioType is mime without its parameters when it is a known audio type, so a recording is only
// ever stored and served as audio.
func AudioType(mime string) (string, bool) {
	base, _, _ := strings.Cut(mime, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	return base, audioTypes[base]
}
