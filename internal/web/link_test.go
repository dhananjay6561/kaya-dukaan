package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

const linkQR = "2@secret-pairing,abc,def"

// linkCall is one request to s as if it came from addr, addressed to host.
func linkCall(s *Server, method, path, addr, host string, headers map[string]string, cookie *http.Cookie) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader(`{"phone":"919812345678"}`))
	req.RemoteAddr = addr
	req.Host = host
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

var linkRoutes = []struct{ method, path string }{
	{"GET", "/api/whatsapp/qr.png"}, {"POST", "/api/whatsapp/repair"}, {"POST", "/api/whatsapp/pair-code"},
}

func TestOpenModeLinksKayasWhatsAppOnlyFromThisMachine(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "qr", QR: linkQR}, code: "ABCD-1234"}
	s, _ := newTestServer(t, f)
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}
	for _, c := range []struct {
		name, addr, host string
		headers          map[string]string
		ok               bool
	}{
		{"this machine", "127.0.0.1:50000", "localhost:3000", same, true},
		{"this machine over ipv6", "[::1]:50000", "[::1]:3000", same, true},
		{"another machine on the network", "192.168.1.20:50000", "192.168.1.5:3000", same, false},
		{"a tunnel on this machine", "127.0.0.1:50000", "localhost:3000", map[string]string{"Sec-Fetch-Site": "same-origin", "X-Forwarded-For": "203.0.113.9"}, false},
		{"a site rebound to this machine", "127.0.0.1:50000", "evil.example:3000", same, false},
	} {
		for _, rt := range linkRoutes {
			code, body := linkCall(s, rt.method, rt.path, c.addr, c.host, c.headers, nil)
			if c.ok && code == http.StatusForbidden {
				t.Errorf("%s: %s %s refused: %s", c.name, rt.method, rt.path, body)
			}
			if !c.ok && code != http.StatusForbidden {
				t.Errorf("%s: %s %s = %d %.80s, want 403", c.name, rt.method, rt.path, code, body)
			}
		}
		_, raw := linkCall(s, "GET", "/api/config", c.addr, c.host, c.headers, nil)
		var cfg struct {
			WhatsApp struct {
				CanLink bool `json:"can_link"`
			} `json:"whatsapp"`
		}
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil || cfg.WhatsApp.CanLink != c.ok {
			t.Errorf("%s: config says can_link %v (%v), want %v", c.name, cfg.WhatsApp.CanLink, err, c.ok)
		}
		if strings.Contains(raw, "secret-pairing") {
			t.Errorf("%s: the config carries Kaya's pairing code: %s", c.name, raw)
		}
	}
	for _, rt := range linkRoutes[1:] {
		if code, _ := linkCall(s, rt.method, rt.path, "127.0.0.1:50000", "localhost:3000", nil, nil); code != http.StatusForbidden {
			t.Errorf("%s from another site's page on this machine: %d, want 403", rt.path, code)
		}
	}
}

func TestOpenModeWithAnAdminPasswordLinksOnlyForTheAdmin(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "qr", QR: linkQR}, code: "ABCD-1234"}
	s, _ := newTestServer(t, f)
	s.AdminPassword = testPassword
	s.AdminKey = []byte("a-test-admin-key-of-32-bytes....")
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}
	for _, rt := range linkRoutes {
		if code, _ := linkCall(s, rt.method, rt.path, "127.0.0.1:50000", "localhost:3000", same, nil); code != http.StatusForbidden {
			t.Errorf("%s %s from this machine without the admin: %d, want 403", rt.method, rt.path, code)
		}
	}
	admin := &http.Cookie{Name: adminCookie, Value: s.adminTokenFor(time.Now().UnixMilli())}
	for _, addr := range []string{"127.0.0.1:50000", "192.168.1.20:50000"} {
		for _, rt := range linkRoutes {
			if code, body := linkCall(s, rt.method, rt.path, addr, "kaya.lan:3000", same, admin); code == http.StatusForbidden {
				t.Errorf("%s %s for the admin from %s: refused %s", rt.method, rt.path, addr, body)
			}
		}
	}
}

func TestOpenModeEventsCarryNoPairingCode(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "qr", QR: linkQR}}
	_, ts := newTestServer(t, f)
	first := openStream(t, ts).next()
	status, _ := first["status"].(map[string]any)
	if qr, _ := status["qr"].(string); qr == "" || strings.Contains(qr, "secret-pairing") {
		t.Fatalf("first event's qr is %q, want a stand-in that changes with the code but is not it", qr)
	}
	if strings.Contains(fmt.Sprint(first), "secret-pairing") {
		t.Fatalf("first event carries Kaya's pairing code: %v", first)
	}
}

func TestBehindATrustedProxyOnlyTheAdminLinks(t *testing.T) {
	f := &fakeWA{status: wa.Status{State: "qr", QR: linkQR}, code: "ABCD-1234"}
	s, _ := newTestServer(t, f)
	s.TrustProxy, _ = ParseTrustProxy("loopback")
	same := map[string]string{"Sec-Fetch-Site": "same-origin"}
	for _, rt := range linkRoutes {
		if code, _ := linkCall(s, rt.method, rt.path, "127.0.0.1:50000", "127.0.0.1:3000", same, nil); code != http.StatusForbidden {
			t.Errorf("%s %s through a proxy that adds no header: %d, want 403", rt.method, rt.path, code)
		}
	}
}
