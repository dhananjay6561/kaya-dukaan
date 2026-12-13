package voice

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeEleven struct {
	hang  atomic.Bool
	calls atomic.Int32
}

func (f *fakeEleven) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls.Add(1)
	if f.hang.Load() {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("mp3")), Header: http.Header{}}, nil
}

func TestAHungElevenLabsIsSkippedAfterAFewTries(t *testing.T) {
	if c := NewElevenLabs("k", "v", DefaultOptions()); c.http.Timeout > 10*time.Second {
		t.Fatalf("a hung ElevenLabs holds every reply for %s", c.http.Timeout)
	}
	o := DefaultOptions()
	o.Warm = false
	tts := NewElevenLabs("k", "v", o)
	fake := &fakeEleven{}
	fake.hang.Store(true)
	tts.http = &http.Client{Timeout: 50 * time.Millisecond, Transport: fake}
	tts.rest = 300 * time.Millisecond
	for i := 0; i < restAfter; i++ {
		if _, err := tts.Speak(context.Background(), "namaste"); err == nil || errors.Is(err, ErrResting) {
			t.Fatalf("call %d: err %v, want the timeout", i+1, err)
		}
	}
	start := time.Now()
	if _, err := tts.Speak(context.Background(), "namaste"); !errors.Is(err, ErrResting) {
		t.Fatalf("after %d timeouts in a row: err %v, want ElevenLabs skipped", restAfter, err)
	}
	if took := time.Since(start); took > 20*time.Millisecond || fake.calls.Load() != restAfter {
		t.Fatalf("a skipped line took %s and reached ElevenLabs (%d calls)", took, fake.calls.Load())
	}
	fake.hang.Store(false)
	time.Sleep(tts.rest)
	if mp3, err := tts.Speak(context.Background(), "namaste"); err != nil || string(mp3) != "mp3" {
		t.Fatalf("ElevenLabs back after the rest: %q, %v", mp3, err)
	}
}

type statusEleven int

func (s statusEleven) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(s), Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
}

func TestRateLimitsPassButServerErrorsRestTheVoice(t *testing.T) {
	o := DefaultOptions()
	o.Warm = false
	for code, rests := range map[int]bool{http.StatusTooManyRequests: false, http.StatusBadGateway: true} {
		tts := NewElevenLabs("k", "v", o)
		tts.http = &http.Client{Transport: statusEleven(code)}
		for i := 0; i < restAfter; i++ {
			_, _ = tts.Speak(context.Background(), "namaste")
		}
		_, err := tts.Speak(context.Background(), "namaste")
		if errors.Is(err, ErrResting) != rests {
			t.Fatalf("after %d answers of %d: %v; want resting %v", restAfter, code, err, rests)
		}
	}
}

func TestACancelledReplyIsNotAnOutage(t *testing.T) {
	o := DefaultOptions()
	o.Warm = false
	tts := NewElevenLabs("k", "v", o)
	fake := &fakeEleven{}
	fake.hang.Store(true)
	tts.http = &http.Client{Transport: fake}
	for i := 0; i < restAfter+1; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		_, err := tts.Speak(ctx, "namaste")
		cancel()
		if errors.Is(err, ErrResting) {
			t.Fatal("replies that gave up themselves were counted as ElevenLabs outages")
		}
	}
}

func TestASpokenLineIsPaidForOnce(t *testing.T) {
	o := DefaultOptions()
	o.Warm = false
	tts := NewElevenLabs("k", "v", o)
	fake := &fakeEleven{}
	tts.http = &http.Client{Transport: fake}
	lines := []string{"ठीक है।", "आवाज़ साफ़ नहीं आई, एक बार फिर बोलिए।", "नमस्ते! बोलिए, क्या लिखना है?", "Theek hai, kuch nahi bheja."}
	for range 3 {
		for _, l := range lines {
			if _, err := tts.Speak(context.Background(), l); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := tts.Speak(context.Background(), "  ठीक  है। "); err != nil {
		t.Fatal(err)
	}
	if got := int(fake.calls.Load()); got != len(lines) {
		t.Fatalf("%d fixed lines said 3 times each reached ElevenLabs %d times", len(lines), got)
	}
	o.Speed = 1.2
	other := NewElevenLabs("k", "v", o)
	other.http = tts.http
	if _, err := other.Speak(context.Background(), lines[0]); err != nil || int(fake.calls.Load()) != len(lines)+1 {
		t.Fatalf("a line in another voice setting came from the cache (%d calls, err %v)", fake.calls.Load(), err)
	}
}
