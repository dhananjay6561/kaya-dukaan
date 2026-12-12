package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLoginKeysGroupWhatOnePersonControls(t *testing.T) {
	key := func(s string) string { return loginKey(netip.MustParseAddr(s)) }
	same := [][2]string{
		{"127.0.0.1", "::1"},
		{"127.0.0.9", "127.0.0.1"},
		{"203.0.113.7", "::ffff:203.0.113.7"},
		{"2001:db8:1:2::1", "2001:db8:1:2:ffff:ffff:ffff:ffff"},
	}
	for _, p := range same {
		if key(p[0]) != key(p[1]) {
			t.Errorf("%s and %s have keys %s and %s, want one", p[0], p[1], key(p[0]), key(p[1]))
		}
	}
	differ := [][2]string{
		{"203.0.113.7", "203.0.113.8"},
		{"2001:db8:1:2::1", "2001:db8:1:3::1"},
		{"::1", "2001:db8::1"},
	}
	for _, p := range differ {
		if key(p[0]) == key(p[1]) {
			t.Errorf("%s and %s share the key %s", p[0], p[1], key(p[0]))
		}
	}
}

func TestLoginDelayGrowsToAMinute(t *testing.T) {
	want := map[int]time.Duration{0: 0, 4: 0, 5: time.Second, 6: 2 * time.Second, 8: 8 * time.Second, 10: 32 * time.Second, 11: time.Minute, 50: time.Minute, 1 << 20: time.Minute}
	for n, d := range want {
		if got := loginDelay(n); got != d {
			t.Errorf("after %d failures the delay is %s, want %s", n, got, d)
		}
	}
}

func TestLoginLimiterTakesAndForgets(t *testing.T) {
	var l loginLimiter
	now := time.Now()
	for i := 1; i <= freeLoginFails; i++ {
		if wait, n := l.take("a", now); wait != 0 || n != i {
			t.Fatalf("attempt %d: wait %s, number %d", i, wait, n)
		}
	}
	if wait, _ := l.take("a", now.Add(500*time.Millisecond)); wait != 500*time.Millisecond {
		t.Fatalf("the sixth try half a second later waits %s, want 500ms", wait)
	}
	if wait, n := l.take("a", now.Add(time.Second)); wait != 0 || n != 6 {
		t.Fatalf("after the delay: wait %s, number %d", wait, n)
	}
	if wait, _ := l.take("a", now.Add(2*time.Second)); wait != time.Second {
		t.Fatalf("the next delay is doubled: wait %s, want 1s more", wait)
	}
	if wait, n := l.take("b", now); wait != 0 || n != 1 {
		t.Fatalf("another key: wait %s, number %d", wait, n)
	}
	if wait, n := l.take("a", now.Add(forgetLoginFail+2*time.Second)); wait != 0 || n != 1 {
		t.Fatalf("after 15 quiet minutes: wait %s, number %d, want a fresh start", wait, n)
	}
	l.done("a")
	if wait, n := l.take("a", now.Add(forgetLoginFail+2*time.Second)); wait != 0 || n != 1 {
		t.Fatalf("after the right password: wait %s, number %d", wait, n)
	}
}

func TestLoginLimiterCapsItsKeys(t *testing.T) {
	var l loginLimiter
	now := time.Now()
	for i := range maxLoginKeys + 500 {
		l.take(strconv.Itoa(i), now)
	}
	if n := len(l.keys); n > maxLoginKeys+1 {
		t.Fatalf("%d keys tracked, want at most %d and the shared overflow", n, maxLoginKeys)
	}
	for range freeLoginFails {
		l.take("late-a", now)
	}
	if wait, _ := l.take("late-b", now); wait == 0 {
		t.Fatal("past the cap, new clients do not share one slowed-down bucket")
	}
	if _, n := l.take("x", now.Add(forgetLoginFail+2*time.Minute)); n != 1 || len(l.keys) > 2 {
		t.Fatalf("after the old keys are forgotten: number %d, %d keys", n, len(l.keys))
	}
}

func TestFailedLoginAuditsAreCapped(t *testing.T) {
	var l loginLimiter
	now := time.Now()
	var audited []int
	for n := 1; n <= 30; n++ {
		if l.auditFail(n, now) {
			audited = append(audited, n)
		}
	}
	if got := fmt.Sprint(audited); got != "[1 2 3 4 5 10 20 30]" {
		t.Fatalf("audited failures %s, want the first 5 and then every tenth", got)
	}
	total := len(audited)
	for i := 0; i < 1000; i++ {
		if l.auditFail(1, now) {
			total++
		}
	}
	if total != failAuditsPerHr {
		t.Fatalf("%d failure lines in an hour, want the cap of %d", total, failAuditsPerHr)
	}
	if !l.auditFail(1, now.Add(time.Hour+time.Second)) {
		t.Fatal("the cap did not reset after an hour")
	}
}

func limiterServer(trust string) (*Server, http.Handler) {
	s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AdminPassword: testPassword}
	s.TrustProxy, _ = ParseTrustProxy(trust)
	return s, s.Routes()
}

func tryLogin(h http.Handler, remote, forwarded, password string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "http://kd.test/api/admin/login", strings.NewReader(`{"password":"`+password+`"}`))
	req.Header.Set("Origin", "http://kd.test")
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestParallelWrongLoginsGetOnlyTheFreeTries(t *testing.T) {
	_, h := limiterServer("")
	var wg sync.WaitGroup
	codes := make(chan int, 200)
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- tryLogin(h, "10.0.0.1:40000", "", "guess").Code
		}()
	}
	wg.Wait()
	close(codes)
	count := map[int]int{}
	for c := range codes {
		count[c]++
	}
	if count[http.StatusUnauthorized] != freeLoginFails || count[http.StatusTooManyRequests] != 200-freeLoginFails {
		t.Fatalf("200 parallel wrong logins gave %v, want %d checked and the rest refused", count, freeLoginFails)
	}
}

func TestTheRightPasswordWorksAfterAShortWait(t *testing.T) {
	s, h := limiterServer("")
	for range freeLoginFails {
		tryLogin(h, "10.0.0.1:40000", "", "guess")
	}
	w := tryLogin(h, "10.0.0.1:40000", "", testPassword)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("right password at once: %d, Retry-After %q, want 429 and 1 second", w.Code, w.Header().Get("Retry-After"))
	}
	if w := tryLogin(h, "10.0.0.2:40000", "", testPassword); w.Code != http.StatusOK {
		t.Fatalf("another address: %d", w.Code)
	}
	s.logins.mu.Lock()
	s.logins.keys["10.0.0.1"].last = time.Now().Add(-time.Second)
	s.logins.mu.Unlock()
	if w := tryLogin(h, "10.0.0.1:40000", "", testPassword); w.Code != http.StatusOK {
		t.Fatalf("right password after the wait: %d", w.Code)
	}
	if w := tryLogin(h, "10.0.0.1:40000", "", "guess"); w.Code != http.StatusUnauthorized {
		t.Fatalf("a wrong password after a good login starts over: %d", w.Code)
	}
}

func TestLoopbackAndAnIPv6RangeShareABucket(t *testing.T) {
	_, h := limiterServer("")
	for i := range freeLoginFails {
		remote := []string{"127.0.0.1:1", "[::1]:1"}[i%2]
		tryLogin(h, remote, "", "guess")
	}
	if w := tryLogin(h, "[::1]:2", "", "guess"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("loopback over IPv4 and IPv6 got separate tries: %d", w.Code)
	}
	for i := range freeLoginFails {
		tryLogin(h, fmt.Sprintf("[2001:db8:1:2::%x]:1", i+1), "", "guess")
	}
	if w := tryLogin(h, "[2001:db8:1:2::ffff]:1", "", "guess"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("a new address in the same /64 got fresh tries: %d", w.Code)
	}
	if w := tryLogin(h, "[2001:db8:1:3::1]:1", "", "guess"); w.Code != http.StatusUnauthorized {
		t.Fatalf("another /64: %d", w.Code)
	}
}

func TestTrustProxyReadsOnlyTheTrustedHop(t *testing.T) {
	if _, err := ParseTrustProxy("loopback, 172.18.0.1, 10.1.0.0/16"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseTrustProxy("ngrok"); err == nil {
		t.Fatal("a bad TRUST_PROXY entry was accepted")
	}
	if got, err := ParseTrustProxy(""); err != nil || len(got) != 0 {
		t.Fatalf("empty TRUST_PROXY: %v %v", got, err)
	}

	addr := func(trust, remote string, xff ...string) string {
		s := &Server{}
		s.TrustProxy, _ = ParseTrustProxy(trust)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		for _, v := range xff {
			req.Header.Add("X-Forwarded-For", v)
		}
		return s.clientAddr(req).String()
	}
	cases := []struct {
		trust, remote string
		xff           []string
		want          string
	}{
		{"", "127.0.0.1:5000", []string{"198.51.100.4"}, "127.0.0.1"},
		{"loopback", "127.0.0.1:5000", []string{"198.51.100.4"}, "198.51.100.4"},
		{"loopback", "127.0.0.1:5000", []string{"6.6.6.6, 198.51.100.4"}, "198.51.100.4"},
		{"loopback", "127.0.0.1:5000", []string{"6.6.6.6", "198.51.100.4"}, "198.51.100.4"},
		{"loopback", "203.0.113.9:5000", []string{"198.51.100.4"}, "203.0.113.9"},
		{"loopback", "127.0.0.1:5000", nil, "127.0.0.1"},
		{"loopback", "127.0.0.1:5000", []string{"not an ip"}, "127.0.0.1"},
		{"172.18.0.1", "172.18.0.1:5000", []string{"2001:db8::5"}, "2001:db8::5"},
		{"172.18.0.1", "172.18.0.2:5000", []string{"198.51.100.4"}, "172.18.0.2"},
	}
	for _, c := range cases {
		if got := addr(c.trust, c.remote, c.xff...); got != c.want {
			t.Errorf("TRUST_PROXY=%q from %s with %q: client %s, want %s", c.trust, c.remote, c.xff, got, c.want)
		}
	}

	_, behind := limiterServer("loopback")
	for range freeLoginFails {
		tryLogin(behind, "127.0.0.1:5000", "198.51.100.4", "guess")
	}
	if w := tryLogin(behind, "127.0.0.1:5000", "198.51.100.5", testPassword); w.Code != http.StatusOK {
		t.Fatalf("behind a trusted tunnel, one client's wrong passwords locked out another: %d", w.Code)
	}
	_, direct := limiterServer("")
	for range freeLoginFails {
		tryLogin(direct, "127.0.0.1:5000", "198.51.100.4", "guess")
	}
	if w := tryLogin(direct, "127.0.0.1:5000", "198.51.100.5", "guess"); w.Code != http.StatusTooManyRequests {
		t.Fatalf("without TRUST_PROXY a forged X-Forwarded-For got fresh tries: %d", w.Code)
	}
}

func TestFailedLoginAuditLinesAreCappedPerClient(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	key := loginKey(netip.MustParseAddr("127.0.0.1"))
	for i := range 30 {
		r.s.logins.mu.Lock()
		if f := r.s.logins.keys[key]; f != nil {
			f.last = time.Now().Add(-maxLoginDelay - time.Second)
		}
		r.s.logins.mu.Unlock()
		if got := r.do("POST", "/api/admin/login", `{"password":"guess"}`, nil); got.status != http.StatusUnauthorized {
			t.Fatalf("wrong password %d: %d", i+1, got.status)
		}
	}
	list, err := r.st.AuditLog(context.Background(), 50)
	if err != nil {
		t.Fatal(err)
	}
	var failures []string
	for _, e := range list {
		failures = append([]string{string(e.Detail)}, failures...)
	}
	if got := strings.Join(failures, " "); got != `{"failures": 1} {"failures": 2} {"failures": 3} {"failures": 4} {"failures": 5} {"failures": 10} {"failures": 20} {"failures": 30}` {
		t.Fatalf("30 wrong passwords wrote %s", got)
	}
}

func TestTrustProxyRefusesWholePrivateNetworks(t *testing.T) {
	for _, v := range []string{"private", "loopback, private", "172.18.0.1,private"} {
		_, err := ParseTrustProxy(v)
		if err == nil || !strings.Contains(err.Error(), `"private"`) || !strings.Contains(err.Error(), "exact address") {
			t.Errorf("TRUST_PROXY=%q: %v, want it refused at start with a pointer to the exact address", v, err)
		}
	}
}

func TestAGoodLoginClearsTheOverflowBucket(t *testing.T) {
	s, h := limiterServer("")
	now := time.Now()
	for i := range maxLoginKeys {
		s.logins.take("filler-"+strconv.Itoa(i), now)
	}
	for i := range freeLoginFails {
		if w := tryLogin(h, fmt.Sprintf("198.51.100.%d:1", i+1), "", "guess"); w.Code != http.StatusUnauthorized {
			t.Fatalf("wrong password %d past the cap: %d", i+1, w.Code)
		}
	}
	if w := tryLogin(h, "198.51.100.99:1", "", testPassword); w.Code != http.StatusTooManyRequests {
		t.Fatalf("past the cap a new client should share the slowed-down bucket: %d", w.Code)
	}
	s.logins.mu.Lock()
	s.logins.keys["overflow"].last = time.Now().Add(-maxLoginDelay)
	s.logins.mu.Unlock()
	if w := tryLogin(h, "198.51.100.99:1", "", testPassword); w.Code != http.StatusOK {
		t.Fatalf("the right password after the wait: %d", w.Code)
	}
	s.logins.mu.Lock()
	_, kept := s.logins.keys["overflow"]
	s.logins.mu.Unlock()
	if kept {
		t.Fatal("the overflow bucket kept its failures after a good login from it")
	}
	if w := tryLogin(h, "198.51.100.150:1", "", "guess"); w.Code != http.StatusUnauthorized {
		t.Fatalf("after the good login the overflow bucket starts over: %d", w.Code)
	}
}

func TestTheWaitIsSaidInSecondsOrOneSecond(t *testing.T) {
	s, h := limiterServer("")
	for range freeLoginFails {
		tryLogin(h, "10.0.0.7:1", "", "guess")
	}
	message := func() string {
		w := tryLogin(h, "10.0.0.7:1", "", "guess")
		var body map[string]string
		_ = json.NewDecoder(w.Body).Decode(&body)
		return body["message"]
	}
	if got := message(); !strings.HasSuffix(got, "try again in 1 second") {
		t.Fatalf("one second left: %q", got)
	}
	s.logins.mu.Lock()
	s.logins.keys["10.0.0.7"].last = time.Now().Add(-time.Second)
	s.logins.mu.Unlock()
	tryLogin(h, "10.0.0.7:1", "", "guess")
	if got := message(); !strings.HasSuffix(got, "try again in 2 seconds") {
		t.Fatalf("two seconds left: %q", got)
	}
}
