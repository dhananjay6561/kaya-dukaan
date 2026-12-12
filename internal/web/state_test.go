package web

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

func TestNotifyWhileRoutesStartsIsRaceFree(t *testing.T) {
	for range 20 {
		s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AdminPassword: "pw"}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for i := range 500 {
				s.Notify(int64(i))
			}
		}()
		h := s.Routes()
		<-done
		if h == nil || s.Routes() == nil {
			t.Fatal("no handler")
		}
	}
}

func TestAPageThatFallsBehindIsDroppedToLoadAgain(t *testing.T) {
	s, _ := newTestServer(t, nil)
	sub := s.join(&s.subs)
	for i := range subBuffer {
		s.Notify(int64(i))
	}
	select {
	case <-sub.done:
		t.Fatal("dropped before it fell behind")
	default:
	}
	s.Notify(99)
	select {
	case <-sub.done:
	default:
		t.Fatal("a page that missed an event is still listening")
	}
	if n := s.subscribers(); n != 0 {
		t.Fatalf("%d subscribers left", n)
	}
}

func TestAnAdminStreamThatJoinsAfterALogoutIsRefused(t *testing.T) {
	s, _ := newTestServer(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	rec := httptest.NewRecorder()
	s.stream(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/admin/events", nil), &s.adminSubs, nil, func() bool { return false })
	if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), `"hello"`) {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	s.mu.Lock()
	n := len(s.adminSubs)
	s.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d admin subscribers left", n)
	}
}

func TestALoginWorksWhenTheClockIsBehindTheLastLogout(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	ahead := time.Now().Add(time.Hour).UnixMilli()
	if _, err := r.st.Audit(context.Background(), "logout", nil, map[string]int64{"sessions_before": ahead}, "admin@test"); err != nil {
		t.Fatal(err)
	}
	r.login()
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("a login after a logout stamped an hour ahead: %d", got.status)
	}
	if got := r.do("POST", "/api/admin/logout", "", nil); got.status != http.StatusOK {
		t.Fatalf("logout: %d", got.status)
	}
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
		t.Fatalf("the logout left the session open: %d", got.status)
	}
	r.login()
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("a login after that logout: %d", got.status)
	}

	far := newAdminRig(t, testPassword, true)
	cutoff := time.Now().Add(adminSession + time.Minute).UnixMilli()
	if _, err := far.st.Audit(context.Background(), "logout", nil, map[string]int64{"sessions_before": cutoff}, "admin@test"); err != nil {
		t.Fatal(err)
	}
	got := far.do("POST", "/api/admin/login", `{"password":"`+testPassword+`"}`, nil)
	if got.status != http.StatusServiceUnavailable || got.body["error"] != "clock_behind" {
		t.Fatalf("a login a whole session behind the last logout: %d %v", got.status, got.body)
	}
	if at := time.UnixMilli(cutoff).UTC().Format(time.RFC3339); !strings.Contains(got.body["message"].(string), at) {
		t.Fatalf("the refusal should name the logout time %s: %v", at, got.body["message"])
	}
}

func TestALogoutEndsASessionStampedAheadOfTheClock(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	issued := strconv.FormatInt(time.Now().Add(time.Hour).UnixMilli(), 10)
	r.cookie = &http.Cookie{Name: adminCookie, Value: issued + ".abc." + r.s.adminMAC(issued, "abc")}
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("a session stamped an hour ahead: %d", got.status)
	}
	if got := r.do("POST", "/api/admin/logout", "", nil); got.status != http.StatusOK {
		t.Fatalf("logout: %d", got.status)
	}
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
		t.Fatalf("the logout left a session stamped ahead of the clock open: %d", got.status)
	}
	r.login()
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("a login after that logout: %d", got.status)
	}
}

func TestALoginThatCannotReadTheLastLogoutIsRefused(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	ctx := context.Background()
	var database string
	if err := r.pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	_, system := db.Roles(database)
	if _, err := r.pool.Exec(ctx, `REVOKE SELECT ON admin_audit FROM `+system); err != nil {
		t.Fatal(err)
	}
	if got := r.do("POST", "/api/admin/login", `{"password":"`+testPassword+`"}`, nil); got.status != http.StatusInternalServerError || got.body["error"] != "db" || got.header.Get("X-Test-Cookie") != "" {
		t.Fatalf("a login without the last logout: %d %v", got.status, got.body)
	}
}

func TestASessionIsStampedAfterTheLastLogoutWithinOneSession(t *testing.T) {
	const now = int64(1_000_000_000_000)
	day := adminSession.Milliseconds()
	for _, c := range []struct {
		cutoff, issued int64
		ok             bool
	}{
		{0, now, true},
		{now - 1, now, true},
		{now, now + 1, true},
		{now + day - 2, now + day - 1, true},
		{now + day - 1, now + day, false},
		{now + day, now + day + 1, false},
	} {
		issued, ok := sessionStamp(now, c.cutoff)
		if issued != c.issued || ok != c.ok {
			t.Errorf("cutoff now%+d: got %d %v, want %d %v", c.cutoff-now, issued-now, ok, c.issued-now, c.ok)
		}
	}
}

func TestASaidMessageKeepsOnlyAKnownOrigin(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: s.Log}
	ctx := context.Background()
	shop, err := st.CreateShop(ctx, "919800000031")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOnboarding(ctx, shop.ID, "Naya Kirana", "Verma ji", "hi"); err != nil {
		t.Fatal(err)
	}
	for _, origin := range []string{"typed", "whatsapp", "scheduled", "<b>x</b>", ""} {
		if status, _ := postJSON(t, fmt.Sprintf("%s/api/shops/%d/say", ts.URL, shop.ID), `{"text":"Ramesh ka kitna baaki hai?","source":"`+origin+`"}`); status != http.StatusOK {
			t.Fatalf("say from %q: %d", origin, status)
		}
	}
	msgs, err := st.Messages(ctx, shop.ID, 50)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range msgs {
		if m.Role == "owner" {
			got = append(got, m.Source)
		}
	}
	if want := "typed whatsapp web web web"; strings.Join(got, " ") != want {
		t.Fatalf("saved origins %v, want %s", got, want)
	}
}

func TestThePagesHandleWhatTheServerSends(t *testing.T) {
	read := func(fsys fs.FS, name string) string {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	app, admin := read(static, "static/app.js"), read(adminFiles, "admin/admin.js")
	compares := func(js, v string) bool {
		q := regexp.QuoteMeta(v)
		return regexp.MustCompile(`(===\s*|case\s+)"` + q + `"|[{,]\s*"?` + q + `"?\s*:`).MatchString(js)
	}
	pages := map[eventType][]string{
		eventHello:         {"static/app.js", "admin/admin.js"},
		eventShop:          {"static/app.js"},
		eventWhatsApp:      {"static/app.js"},
		eventAdminShop:     {"admin/admin.js"},
		eventAdminShopGone: {"admin/admin.js"},
		eventAdminAudit:    {"admin/admin.js"},
	}
	js := map[string]string{"static/app.js": app, "admin/admin.js": admin}
	for _, typ := range eventTypes {
		if len(pages[typ]) == 0 {
			t.Errorf("no page is listed for the %q event", typ)
		}
		for _, page := range pages[typ] {
			if !compares(js[page], string(typ)) {
				t.Errorf("%s never handles the %q event", page, typ)
			}
		}
	}
	key := func(k, then string) *regexp.Regexp {
		return regexp.MustCompile(`[{,\s]"?` + regexp.QuoteMeta(k) + `"?\s*:\s*` + then)
	}
	audits := []string{"login", "login_failed", "logout"}
	for name, act := range adminActions {
		if !key(name, `\{\s*label:`).MatchString(admin) {
			t.Errorf("admin/admin.js has no button for the %q action", name)
		}
		audits = append(audits, act.audit)
	}
	for _, a := range audits {
		if !key(a, `"`).MatchString(admin) {
			t.Errorf("admin/admin.js has no audit label for %q", a)
		}
	}
	for _, code := range []string{"demo_shop", "logout_not_saved"} {
		if !compares(admin, code) {
			t.Errorf("admin/admin.js no longer reads the %q error", code)
		}
	}
	if want := fmt.Sprintf("paid for %d days", paidDays); !strings.Contains(admin, want) {
		t.Errorf("admin/admin.js should ask %q", want)
	}
}
