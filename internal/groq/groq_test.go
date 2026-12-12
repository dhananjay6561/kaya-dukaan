package groq

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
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

func TestNoModelsConfigured(t *testing.T) {
	if _, err := New("k", "w", " ", "").ChatJSON(context.Background(), "s", "u"); err == nil {
		t.Fatal("no model must be an error")
	}
}
