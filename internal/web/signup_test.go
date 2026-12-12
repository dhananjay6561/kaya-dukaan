package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

func signupPost(t *testing.T, url, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func TestSignupStartNeedsKayasWhatsApp(t *testing.T) {
	s, ts := newTestServer(t, nil)
	s.Agent = &agent.Agent{}
	if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `{"phone":"9812345678"}`); code != http.StatusServiceUnavailable || out["error"] != "whatsapp_off" {
		t.Fatalf("no whatsapp: %d %v", code, out)
	}
	f := &fakeWA{status: wa.Status{State: "qr"}}
	s, ts = newTestServer(t, f)
	s.Agent = &agent.Agent{}
	if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `{"phone":"9812345678"}`); code != http.StatusServiceUnavailable {
		t.Fatalf("whatsapp not linked: %d %v", code, out)
	}
}

func TestSignupStartAndStatus(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "connected", Phone: "919900000001"}}
	s, ts := newTestServer(t, f)
	s.Agent = &agent.Agent{}

	code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `{"phone":"+91 98123 45678"}`)
	if code != http.StatusOK {
		t.Fatalf("start: %d %v", code, out)
	}
	c, _ := out["code"].(string)
	link, _ := out["wa_link"].(string)
	if len(c) != 6 || out["phone"] != "919812345678" || out["kaya_number"] != "919900000001" || out["message"] != "KAYA "+c {
		t.Fatalf("start: %v", out)
	}
	if link != "https://wa.me/919900000001?text=KAYA%20"+c {
		t.Fatalf("wa_link %q", link)
	}
	if qr, _ := out["wa_qr"].(string); !strings.HasPrefix(qr, "data:image/png;base64,") || len(qr) < 200 {
		t.Fatalf("wa_qr %.60q", qr)
	}
	token, _ := out["token"].(string)
	if code, st := signupPost(t, ts.URL+"/api/auth/whatsapp/status", `{"token":"`+token+`"}`); code != http.StatusOK || st["status"] != "waiting" {
		t.Fatalf("status: %d %v", code, st)
	}
	if code, st := signupPost(t, ts.URL+"/api/auth/whatsapp/status", `{"token":"nope"}`); code != http.StatusOK || st["status"] != "expired" {
		t.Fatalf("unknown token: %d %v", code, st)
	}
	if code, st := signupPost(t, ts.URL+"/api/auth/whatsapp/status", `{}`); code != http.StatusBadRequest {
		t.Fatalf("no token: %d %v", code, st)
	}
	if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `{"phone":"12345"}`); code != http.StatusBadRequest || out["error"] != "bad_phone" {
		t.Fatalf("bad phone: %d %v", code, out)
	}
	if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `not json`); code != http.StatusBadRequest {
		t.Fatalf("not json: %d %v", code, out)
	}
	for i := 1; i < startsPerClient; i++ {
		if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `{"phone":"9812345678"}`); code != http.StatusOK {
			t.Fatalf("code %d from one client: %d %v", i+1, code, out)
		}
	}
	if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/start", `{"phone":"9822222222"}`); code != http.StatusTooManyRequests || !strings.Contains(out["message"].(string), "too many") {
		t.Fatalf("one code too many from one client: %d %v", code, out)
	}
	big := `{"phone":"9812345678","pad":"` + strings.Repeat("x", 2<<10) + `"}`
	if code, out := signupPost(t, ts.URL+"/api/auth/whatsapp/status", big); code != http.StatusBadRequest {
		t.Fatalf("a body over 1 KiB: %d %v", code, out)
	}
}

func TestStartLimiterForgetsAfterAnHour(t *testing.T) {
	var l startLimiter
	now := time.Now()
	for range startsPerClient {
		if !l.take("a", now) {
			t.Fatal("refused inside the limit")
		}
	}
	if l.take("a", now) || !l.take("b", now) {
		t.Fatal("the limit is per client")
	}
	if !l.take("a", now.Add(startsIn)) {
		t.Fatal("still refused an hour later")
	}
}
