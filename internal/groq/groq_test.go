package groq

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeGroq answers chat requests per model with a status code.
func fakeGroq(t *testing.T, status map[string]int) (*[]string, func()) {
	t.Helper()
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		calls = append(calls, body.Model)
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		code := status[body.Model]
		if code == 0 {
			code = 200
		}
		w.WriteHeader(code)
		if code == 200 {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"intent\":\"yes\",\"by\":\"` + body.Model + `\"}"}}]}`))
		} else {
			_, _ = w.Write([]byte(`{"error":{"message":"nope"}}`))
		}
	}))
	old := BaseURL
	BaseURL = srv.URL
	return &calls, func() { BaseURL = old; srv.Close() }
}

func TestFallsThroughRateLimitedModels(t *testing.T) {
	calls, done := fakeGroq(t, map[string]int{"big": 429, "mid": 503})
	defer done()
	out, err := New("k", "whisper", "big", "mid", "small").ChatJSON(context.Background(), "s", "u")
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"intent":"yes","by":"small"}` {
		t.Fatalf("answer %s", out)
	}
	if got := *calls; len(got) != 3 || got[0] != "big" || got[1] != "mid" || got[2] != "small" {
		t.Fatalf("models tried %v, want big, mid, small in order", got)
	}
}

func TestFirstHealthyModelWins(t *testing.T) {
	calls, done := fakeGroq(t, nil)
	defer done()
	if _, err := New("k", "w", "big", "small").ChatJSON(context.Background(), "s", "u"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("a healthy first model should be the only call, got %v", *calls)
	}
}

func TestBadKeyStopsAtOnce(t *testing.T) {
	calls, done := fakeGroq(t, nil)
	defer done()
	if _, err := New("wrong", "w", "big", "small").ChatJSON(context.Background(), "s", "u"); err == nil {
		t.Fatal("a bad key must be an error")
	}
	if len(*calls) != 1 {
		t.Fatalf("a bad key is not fixed by another model; got %d calls", len(*calls))
	}
}

func TestAllModelsDownIsAnError(t *testing.T) {
	_, done := fakeGroq(t, map[string]int{"a": 429, "b": 429})
	defer done()
	if _, err := New("k", "w", "a", "b").ChatJSON(context.Background(), "s", "u"); err == nil {
		t.Fatal("every model failing must return an error so the built-in parser takes over")
	}
}

func TestAModelNamedTwiceIsTriedOnce(t *testing.T) {
	calls, done := fakeGroq(t, map[string]int{"small": 429, "big": 429})
	defer done()
	_, _ = New("k", "w", "small", "small", " big", "big").ChatJSON(context.Background(), "s", "u")
	if got := *calls; len(got) != 2 || got[0] != "small" || got[1] != "big" {
		t.Fatalf("models tried %v, want small then big", got)
	}
}

// hungGroq never answers a model while hang is set, and answers like fakeGroq otherwise.
func hungGroq(t *testing.T, hang *atomic.Bool) *atomic.Int32 {
	t.Helper()
	var calls atomic.Int32
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		if hang.Load() {
			select {
			case <-r.Context().Done():
			case <-stop:
			}
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"intent\":\"yes\"}"}}]}`))
	}))
	old := BaseURL
	BaseURL = srv.URL
	t.Cleanup(func() { BaseURL = old; close(stop); srv.Close() })
	return &calls
}

func TestAHungGroqEndsWithinTheBudget(t *testing.T) {
	if c := New("k", "w", "a"); c.budget > 10*time.Second || c.attempt >= c.budget {
		t.Fatalf("budget %s, per model %s: a hung Groq must not hold a message for long", c.budget, c.attempt)
	}
	var hang atomic.Bool
	hang.Store(true)
	calls := hungGroq(t, &hang)
	c := New("k", "w", "big", "mid", "small")
	c.budget, c.attempt = 300*time.Millisecond, 200*time.Millisecond
	start := time.Now()
	if _, err := c.ChatJSON(context.Background(), "s", "u"); err == nil {
		t.Fatal("a hung Groq answered")
	}
	if took := time.Since(start); took > 600*time.Millisecond {
		t.Fatalf("three hung models took %s; the budget is for all of them together", took)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("%d models tried, want the first and then the next one in what is left of the budget", n)
	}
}

func TestRepeatedOutagesSkipChatForAWhile(t *testing.T) {
	var hang atomic.Bool
	hang.Store(true)
	calls := hungGroq(t, &hang)
	c := New("k", "w", "only")
	c.budget, c.attempt, c.rest = 50*time.Millisecond, 50*time.Millisecond, 300*time.Millisecond
	for i := 0; i < restAfter; i++ {
		if _, err := c.ChatJSON(context.Background(), "s", "u"); err == nil || errors.Is(err, ErrResting) {
			t.Fatalf("call %d: err %v, want the hang", i+1, err)
		}
	}
	start := time.Now()
	if _, err := c.ChatJSON(context.Background(), "s", "u"); !errors.Is(err, ErrResting) {
		t.Fatalf("after %d outages in a row: err %v, want chat skipped", restAfter, err)
	}
	if took := time.Since(start); took > 20*time.Millisecond || calls.Load() != restAfter {
		t.Fatalf("a skipped call took %s and reached Groq (%d calls)", took, calls.Load())
	}
	hang.Store(false)
	time.Sleep(c.rest)
	if out, err := c.ChatJSON(context.Background(), "s", "u"); err != nil || out == "" {
		t.Fatalf("Groq back after the rest: %q, %v", out, err)
	}
}

func TestABadRequestIsNotAnOutage(t *testing.T) {
	calls, done := fakeGroq(t, map[string]int{"only": http.StatusBadRequest})
	defer done()
	c := New("k", "w", "only")
	for i := 0; i < restAfter+2; i++ {
		_, _ = c.ChatJSON(context.Background(), "s", "u")
	}
	if len(*calls) != restAfter+2 {
		t.Fatalf("a request Groq refused stopped chat for everyone: %d of %d calls made", len(*calls), restAfter+2)
	}
}

func TestRateLimitsPassButServerErrorsRest(t *testing.T) {
	calls, done := fakeGroq(t, map[string]int{"limited": http.StatusTooManyRequests, "broken": http.StatusServiceUnavailable})
	defer done()
	limited := New("k", "w", "limited")
	for i := 0; i < restAfter+2; i++ {
		if _, err := limited.ChatJSON(context.Background(), "s", "u"); errors.Is(err, ErrResting) {
			t.Fatalf("call %d: a busy minute of rate limits turned the models off for every shop", i+1)
		}
	}
	broken := New("k", "w", "broken")
	for i := 0; i < restAfter; i++ {
		_, _ = broken.ChatJSON(context.Background(), "s", "u")
	}
	if _, err := broken.ChatJSON(context.Background(), "s", "u"); !errors.Is(err, ErrResting) {
		t.Fatalf("after %d server errors in a row: %v, want chat skipped", restAfter, err)
	}
	if len(*calls) != restAfter+2+restAfter {
		t.Fatalf("%d calls reached Groq", len(*calls))
	}
}

func TestAHungWhisperIsCappedAndRestsWithTheChat(t *testing.T) {
	if c := New("k", "w", "a"); c.stt > 20*time.Second {
		t.Fatalf("a hung Whisper holds a voice note for %s", c.stt)
	}
	var hang atomic.Bool
	hang.Store(true)
	calls := hungGroq(t, &hang)
	c := New("k", "w", "only")
	c.stt, c.budget, c.attempt = 50*time.Millisecond, 50*time.Millisecond, 50*time.Millisecond
	for i := 0; i < restAfter; i++ {
		start := time.Now()
		if _, err := c.Transcribe(context.Background(), []byte("OggS"), "note.ogg", "hi", ""); err == nil || errors.Is(err, ErrResting) {
			t.Fatalf("note %d: err %v, want the hang", i+1, err)
		}
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Fatalf("a hung Whisper took %s", took)
		}
	}
	if _, err := c.Transcribe(context.Background(), []byte("OggS"), "note.ogg", "hi", ""); !errors.Is(err, ErrResting) {
		t.Fatalf("after %d hung voice notes: %v, want Groq skipped", restAfter, err)
	}
	if _, err := c.ChatJSON(context.Background(), "s", "u"); !errors.Is(err, ErrResting) {
		t.Fatalf("chat during a Whisper outage: %v, want it skipped too", err)
	}
	if calls.Load() != restAfter {
		t.Fatalf("%d calls reached Groq while it rested", calls.Load())
	}
}

func TestACallerThatGivesUpIsNotAnOutage(t *testing.T) {
	var hang atomic.Bool
	hang.Store(true)
	hungGroq(t, &hang)
	c := New("k", "w", "only")
	for i := 0; i < restAfter+1; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		_, err := c.ChatJSON(ctx, "s", "u")
		cancel()
		if errors.Is(err, ErrResting) {
			t.Fatal("callers that gave up themselves were counted as Groq outages")
		}
	}
}

func TestNoModelsConfigured(t *testing.T) {
	if _, err := New("k", "w", " ", "").ChatJSON(context.Background(), "s", "u"); err == nil {
		t.Fatal("no model must be an error")
	}
}
