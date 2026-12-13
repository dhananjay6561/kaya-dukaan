package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

type fakeWA struct {
	mu       sync.Mutex
	status   wa.Status
	code     string
	pairErr  error
	freshErr error
	fresh    int
	paired   []string
}

func (f *fakeWA) Status() wa.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeWA) set(st wa.Status) {
	f.mu.Lock()
	f.status = st
	f.mu.Unlock()
}

func (f *fakeWA) Fresh(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fresh++
	return f.freshErr
}

func (f *fakeWA) PairCode(_ context.Context, phone string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paired = append(f.paired, phone)
	return f.code, f.pairErr
}

func (f *fakeWA) Connected() bool { return f.Status().State == "connected" }

func (f *fakeWA) SendVoice(context.Context, string, *wa.Outgoing) error { return nil }

func newTestServer(t *testing.T, w WhatsApp) (*Server, *httptest.Server) {
	t.Helper()
	s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), watchEvery: 10 * time.Millisecond}
	if w != nil {
		s.WA = w
		s.WAWant = true
	}
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)
	return s, ts
}

// stream reads server-sent events from /api/events.
type stream struct {
	t      *testing.T
	cancel context.CancelFunc
	events chan map[string]any
}

func openStream(t *testing.T, ts *httptest.Server) *stream {
	t.Helper()
	return openStreamAt(t, ts.URL+"/api/events", nil)
}

func openStreamAt(t *testing.T, url string, cookie *http.Cookie) *stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		cancel()
		t.Fatalf("content type %q", ct)
	}
	st := &stream{t: t, cancel: cancel, events: make(chan map[string]any, 64)}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var m map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &m) == nil {
				st.events <- m
			}
		}
		close(st.events)
	}()
	t.Cleanup(cancel)
	return st
}

func (st *stream) next() map[string]any {
	st.t.Helper()
	select {
	case m, ok := <-st.events:
		if !ok {
			st.t.Fatal("stream closed")
		}
		return m
	case <-time.After(3 * time.Second):
		st.t.Fatal("no event within 3s")
	}
	return nil
}

// until skips events until one of the given type arrives.
func (st *stream) until(typ string, match func(map[string]any) bool) map[string]any {
	st.t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case m, ok := <-st.events:
			if !ok {
				st.t.Fatal("stream closed")
			}
			if m["type"] == typ && (match == nil || match(m)) {
				return m
			}
		case <-deadline:
			st.t.Fatalf("no %q event within 3s", typ)
		}
	}
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (s *Server) subscribers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

func TestEventsGreetWithWhatsAppStatusThenHello(t *testing.T) {
	_, ts := newTestServer(t, &fakeWA{status: wa.Status{State: "qr", QR: "2@abc"}})
	st := openStream(t, ts)
	first := st.next()
	if first["type"] != "whatsapp" {
		t.Fatalf("first event should carry the WhatsApp status, got %v", first)
	}
	status := first["status"].(map[string]any)
	if status["state"] != "qr" || status["qr"] == "" || status["qr"] == "2@abc" {
		t.Fatalf("bad status %v, want the state and a stand-in for the code", status)
	}
	if hello := st.next(); hello["type"] != "hello" {
		t.Fatalf("second event should be hello, got %v", hello)
	}
}

func TestEventsWithoutWhatsAppSayHello(t *testing.T) {
	_, ts := newTestServer(t, nil)
	if m := openStream(t, ts).next(); m["type"] != "hello" {
		t.Fatalf("want hello, got %v", m)
	}
}

func TestNotifyReachesEverySubscriber(t *testing.T) {
	s, ts := newTestServer(t, nil)
	a, b := openStream(t, ts), openStream(t, ts)
	a.until("hello", nil)
	b.until("hello", nil)
	s.Notify(7)
	for _, st := range []*stream{a, b} {
		m := st.until("shop", nil)
		if m["shop_id"].(float64) != 7 {
			t.Fatalf("wrong shop %v", m)
		}
	}
}

func TestSlowSubscriberNeverBlocksNotify(t *testing.T) {
	s, _ := newTestServer(t, nil)
	s.join(&s.subs)
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			s.Notify(int64(i))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Notify blocked on a subscriber that never reads")
	}
}

func TestSubscriberRemovedWhenPageCloses(t *testing.T) {
	s, ts := newTestServer(t, nil)
	st := openStream(t, ts)
	st.until("hello", nil)
	waitUntil(t, "subscriber registered", func() bool { return s.subscribers() == 1 })
	st.cancel()
	waitUntil(t, "subscriber removed", func() bool { return s.subscribers() == 0 })
}

func TestWatchWhatsAppPushesEveryChange(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "qr", QR: "2@one"}}
	s, ts := newTestServer(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go s.WatchWhatsApp(ctx)
	st := openStream(t, ts)
	greeting := st.next()["status"].(map[string]any)["qr"].(string)
	st.until("hello", nil)

	seen := map[string]bool{greeting: true}
	stateIs := func(state string, fresh bool) func(map[string]any) bool {
		return func(m map[string]any) bool {
			s := m["status"].(map[string]any)
			got, _ := s["qr"].(string)
			if strings.HasPrefix(got, "2@") {
				t.Fatalf("an event carries the pairing code: %v", m)
			}
			isNew := got != "" && !seen[got]
			seen[got] = true
			return s["state"] == state && isNew == fresh
		}
	}
	f.set(wa.Status{State: "qr", QR: "2@two"})
	st.until("whatsapp", stateIs("qr", true))
	f.set(wa.Status{State: "connecting"})
	st.until("whatsapp", stateIs("connecting", false))
	f.set(wa.Status{State: "connected", Phone: "919800000001"})
	m := st.until("whatsapp", stateIs("connected", false))
	if m["status"].(map[string]any)["phone"] != "919800000001" {
		t.Fatalf("connected event lost the phone: %v", m)
	}
}

func TestReconnectGetsCurrentStatus(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "qr"}}
	_, ts := newTestServer(t, f)
	first := openStream(t, ts)
	first.until("hello", nil)
	first.cancel()
	f.set(wa.Status{State: "connected", Phone: "919800000001"})
	again := openStream(t, ts)
	m := again.next()
	if m["type"] != "whatsapp" || m["status"].(map[string]any)["state"] != "connected" {
		t.Fatalf("a reconnecting page must get the current status first, got %v", m)
	}
}

// postJSON posts as the dashboard does, from Kaya's own page.
func postJSON(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func TestPairCodeEndpoint(t *testing.T) {
	cases := []struct {
		name     string
		wa       *fakeWA
		body     string
		status   int
		errCode  string
		wantCode string
	}{
		{"off", nil, `{"phone":"919800000001"}`, 400, "whatsapp_off", ""},
		{"bad json", &fakeWA{}, `{`, 400, "bad_phone", ""},
		{"no country code", &fakeWA{}, `{"phone":"98000"}`, 400, "bad_phone", ""},
		{"letters only", &fakeWA{}, `{"phone":"abcdefghijkl"}`, 400, "bad_phone", ""},
		{"already linked", &fakeWA{pairErr: wa.ErrAlreadyLinked}, `{"phone":"919800000001"}`, 409, "already_linked", ""},
		{"whatsapp refuses", &fakeWA{pairErr: errors.New("info query returned status 400: bad-request")}, `{"phone":"919800000001"}`, 502, "whatsapp", ""},
		{"ok", &fakeWA{code: "ABCD-1234"}, `{"phone":"+91 98000 00001"}`, 200, "", "ABCD-1234"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var w WhatsApp
			if c.wa != nil {
				w = c.wa
			}
			_, ts := newTestServer(t, w)
			status, body := postJSON(t, ts.URL+"/api/whatsapp/pair-code", c.body)
			if status != c.status {
				t.Fatalf("status %d, want %d (%v)", status, c.status, body)
			}
			if c.errCode != "" && body["error"] != c.errCode {
				t.Fatalf("error %v, want %s", body["error"], c.errCode)
			}
			if c.wantCode != "" && body["code"] != c.wantCode {
				t.Fatalf("code %v", body["code"])
			}
		})
	}
}

func TestRepairEndpoint(t *testing.T) {
	_, off := newTestServer(t, nil)
	if status, _ := postJSON(t, off.URL+"/api/whatsapp/repair", ""); status != 400 {
		t.Fatalf("repair with WhatsApp off: %d", status)
	}
	f := &fakeWA{status: wa.Status{State: "qr"}}
	_, ts := newTestServer(t, f)
	status, body := postJSON(t, ts.URL+"/api/whatsapp/repair", "")
	if status != 200 || body["state"] != "qr" || f.fresh != 1 {
		t.Fatalf("repair: %d %v fresh=%d", status, body, f.fresh)
	}
	f.freshErr = errors.New("boom")
	if status, _ := postJSON(t, ts.URL+"/api/whatsapp/repair", ""); status != 500 {
		t.Fatalf("a failed repair returned %d", status)
	}
}

func TestConfigReportsWhatsApp(t *testing.T) {
	get := func(ts *httptest.Server) map[string]any {
		resp, err := http.Get(ts.URL + "/api/config")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return m["whatsapp"].(map[string]any)
	}
	_, off := newTestServer(t, nil)
	if w := get(off); w["enabled"] != false {
		t.Fatalf("WhatsApp off reported as %v", w)
	}
	_, on := newTestServer(t, &fakeWA{status: wa.Status{State: "connected", Phone: "919800000001"}})
	w := get(on)
	if w["enabled"] != true || w["status"].(map[string]any)["state"] != "connected" {
		t.Fatalf("WhatsApp on reported as %v", w)
	}
}

func TestQRImage(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "connecting"}}
	_, ts := newTestServer(t, f)
	resp, err := http.Get(ts.URL + "/api/whatsapp/qr.png")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("no QR yet should be 204, got %d", resp.StatusCode)
	}
	f.set(wa.Status{State: "qr", QR: "2@abc,def,ghi"})
	resp, err = http.Get(ts.URL + "/api/whatsapp/qr.png")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	img, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || !strings.HasPrefix(string(img), "\x89PNG") {
		t.Fatalf("QR image: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("a QR must never be cached, got %q", cc)
	}
}

func TestSetLangRejectsUnknownLanguages(t *testing.T) {
	_, ts := newTestServer(t, nil)
	for _, body := range []string{`{"lang":"fr"}`, `{"lang":""}`, `{"lang":"<script>"}`, `{`} {
		if status, _ := postJSON(t, ts.URL+"/api/shops/1/lang", body); status != 400 {
			t.Errorf("%s: status %d, want 400", body, status)
		}
	}
}
