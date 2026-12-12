package store

import (
	"errors"
	"strings"
)

// ErrNotAudio means a recording was sent as something other than audio, like a web page.
var ErrNotAudio = errors.New("not an audio recording")

var audioTypes = map[string]bool{
	"audio/webm": true, "audio/ogg": true, "audio/mpeg": true, "audio/mp4": true, "audio/aac": true,
	"audio/wav": true, "audio/x-wav": true, "audio/wave": true, "audio/x-m4a": true,
}

// AudioType is mime without its parameters when it is a known audio type, so a recording is only
// ever stored and served as audio.
func AudioType(mime string) (string, bool) {
	base, _, _ := strings.Cut(mime, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	return base, audioTypes[base]
}
