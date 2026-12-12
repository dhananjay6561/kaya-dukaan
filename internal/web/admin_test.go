package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/billing"
	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

const testPassword = "jury-demo-pass"

var adminRoutes = []struct{ method, path string }{
	{"GET", "/api/admin/session"},
	{"GET", "/api/admin/shops"},
	{"GET", "/api/admin/audit"},
	{"GET", "/api/admin/events"},
	{"POST", "/api/admin/logout"},
	{"POST", "/api/admin/shops/1/paid"},
	{"POST", "/api/admin/shops/1/overdue"},
	{"POST", "/api/admin/shops/1/suspend"},
	{"POST", "/api/admin/shops/1/pause"},
	{"POST", "/api/admin/shops/1/resume"},
}

type adminRig struct {
	t      *testing.T
	s      *Server
	ts     *httptest.Server
	st     *store.Store
	pool   *pgxpool.Pool
	cookie *http.Cookie
}

func newAdminRig(t *testing.T, password string, withDB bool) *adminRig {
	t.Helper()
	return newAdminRigPinging(t, password, withDB, 50*time.Millisecond)
}

// newAdminRigPinging sets how often streams ping. A long interval leaves a stream to end only by
// the session check on a message or by logout.
func newAdminRigPinging(t *testing.T, password string, withDB bool, ping time.Duration) *adminRig {
	t.Helper()
	r := &adminRig{t: t}
	r.s = &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AdminPassword: password, pingEvery: ping}
	if withDB {
		r.pool = dbtest.New(t)
		r.st = store.New(r.pool)
		r.s.Store = r.st
	}
	r.ts = httptest.NewServer(r.s.Routes())
	t.Cleanup(r.ts.Close)
	return r
}

type adminReply struct {
	status int
	header http.Header
	body   map[string]any
	raw    string
}

// do sends a request; POSTs carry this server's Origin unless headers say otherwise.
func (r *adminRig) do(method, path, body string, headers map[string]string) adminReply {
	r.t.Helper()
	req, err := http.NewRequest(method, r.ts.URL+path, strings.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", r.ts.URL)
	}
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	var raw []byte
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		raw, _ = io.ReadAll(resp.Body)
	}
	out := adminReply{status: resp.StatusCode, header: resp.Header, raw: string(raw)}
	_ = json.Unmarshal(raw, &out.body)
	for _, c := range resp.Cookies() {
		if c.Name == adminCookie || c.Name == adminHostCookie {
			out.header.Set("X-Test-Cookie", c.Raw)
		}
	}
	return out
}

func (r *adminRig) login() {
	r.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, r.ts.URL+"/api/admin/login", strings.NewReader(`{"password":"`+testPassword+`"}`))
	req.Header.Set("Origin", r.ts.URL)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == adminCookie || c.Name == adminHostCookie {
			r.cookie = &http.Cookie{Name: c.Name, Value: c.Value}
		}
	}
	if resp.StatusCode != http.StatusOK || r.cookie == nil {
		r.t.Fatalf("login: %d, cookie %v", resp.StatusCode, r.cookie)
	}
}

func (r *adminRig) audit() []store.AuditEntry {
	r.t.Helper()
	list, err := r.st.AuditLog(context.Background(), 50)
	if err != nil {
		r.t.Fatal(err)
	}
	return list
}

func TestAdminIsOffWithoutAPassword(t *testing.T) {
	r := newAdminRig(t, "", false)
	page := r.do("GET", "/admin", "", nil)
	if page.status != http.StatusNotFound || !strings.Contains(page.raw, "ADMIN_PASSWORD") {
		t.Fatalf("/admin with no password: %d %q", page.status, page.raw)
	}
	if got := r.do("GET", "/admin/admin.js", "", nil); got.status != http.StatusNotFound || strings.Contains(got.raw, "fetch(") {
		t.Fatalf("/admin/admin.js with no password: %d", got.status)
	}
	for _, rt := range append(adminRoutes, struct{ method, path string }{"POST", "/api/admin/login"}) {
		got := r.do(rt.method, rt.path, `{"password":""}`, nil)
		if got.status != http.StatusNotFound || got.body["error"] != "admin_off" {
			t.Errorf("%s %s with no password: %d %v", rt.method, rt.path, got.status, got.body)
		}
	}
	if got := r.do("GET", "/healthz", "", nil); got.status != http.StatusOK {
		t.Fatalf("healthz %d", got.status)
	}
}

func TestEveryAdminRouteNeedsALogin(t *testing.T) {
	r := newAdminRig(t, testPassword, false)
	future := strconv.FormatInt(time.Now().UnixMilli(), 10)
	past := strconv.FormatInt(time.Now().Add(-adminSession-time.Minute).UnixMilli(), 10)
	other := &Server{AdminPassword: testPassword, AdminKey: []byte("another key")}
	otherPassword := &Server{AdminPassword: "old password", AdminKey: r.s.AdminKey}
	cookies := map[string]*http.Cookie{
		"none":             nil,
		"garbage":          {Name: adminCookie, Value: "nope"},
		"tampered":         {Name: adminCookie, Value: future + ".abc." + r.s.adminMAC(future, "abd")},
		"expired":          {Name: adminCookie, Value: past + ".abc." + r.s.adminMAC(past, "abc")},
		"another key":      {Name: adminCookie, Value: future + ".abc." + other.adminMAC(future, "abc")},
		"another password": {Name: adminCookie, Value: future + ".abc." + otherPassword.adminMAC(future, "abc")},
	}
	for name, c := range cookies {
		r.cookie = c
		for _, rt := range adminRoutes {
			if got := r.do(rt.method, rt.path, "", nil); got.status != http.StatusUnauthorized {
				t.Errorf("%s cookie: %s %s = %d, want 401", name, rt.method, rt.path, got.status)
			}
		}
	}
	r.cookie = &http.Cookie{Name: adminCookie, Value: future + ".abc." + r.s.adminMAC(future, "abc")}
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("a correctly signed cookie: %d", got.status)
	}
}

func TestAdminPageIsServedWithStrictHeaders(t *testing.T) {
	r := newAdminRig(t, testPassword, false)
	for _, path := range []string{"/admin", "/admin/"} {
		got := r.do("GET", path, "", nil)
		if got.status != http.StatusOK || !strings.Contains(got.raw, `id="login"`) {
			t.Fatalf("%s: %d", path, got.status)
		}
		h := got.header
		if h.Get("Cache-Control") != "no-store" || h.Get("X-Frame-Options") != "DENY" || !strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatalf("%s headers %v", path, h)
		}
	}
	for path, ct := range map[string]string{"/admin/admin.js": "text/javascript", "/admin/admin.css": "text/css"} {
		if got := r.do("GET", path, "", nil); got.status != http.StatusOK || !strings.HasPrefix(got.header.Get("Content-Type"), ct) {
			t.Fatalf("%s: %d %s", path, got.status, got.header.Get("Content-Type"))
		}
	}
	for _, path := range []string{"/admin/nope.js", "/admin/index.html", "/admin/admin/admin.js"} {
		if got := r.do("GET", path, "", nil); got.status == http.StatusOK && strings.Contains(got.raw, "<title>Kaya Dukaan</title>") {
			t.Errorf("%s served the shop dashboard", path)
		}
	}
}

func TestEscapedAdminPathsAreNotServedByTheShopFileServer(t *testing.T) {
	for _, password := range []string{"", testPassword} {
		r := newAdminRig(t, password, false)
		for _, path := range []string{"/admin%2Fadmin.js", "/admin%2Fadmin.html", "/admin%2F", "/admin%2fadmin.css", "/admin/"} {
			got := r.do("GET", path, "", nil)
			if path == "/admin/" && password != "" {
				continue
			}
			if got.status == http.StatusOK || strings.Contains(got.raw, "EventSource") || strings.Contains(got.raw, "admin.js") || strings.Contains(got.raw, "admin.css") {
				t.Errorf("password %q: GET %s = %d %.80q", password, path, got.status, got.raw)
			}
		}
	}
}

func TestAdminLoginAndLogout(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	bad := r.do("POST", "/api/admin/login", `{"password":"guess"}`, nil)
	if bad.status != http.StatusUnauthorized || bad.header.Get("X-Test-Cookie") != "" {
		t.Fatalf("wrong password: %d, cookie %q", bad.status, bad.header.Get("X-Test-Cookie"))
	}
	if got := r.do("POST", "/api/admin/login", `{"password":"`+testPassword+`x"}`, nil); got.status != http.StatusUnauthorized {
		t.Fatalf("password with an extra letter: %d", got.status)
	}

	good := r.do("POST", "/api/admin/login", `{"password":"`+testPassword+`"}`, nil)
	set := good.header.Get("X-Test-Cookie")
	if good.status != http.StatusOK {
		t.Fatalf("right password: %d %v", good.status, good.body)
	}
	for _, flag := range []string{"HttpOnly", "SameSite=Strict", "Path=/", "Max-Age=43200"} {
		if !strings.Contains(set, flag) {
			t.Errorf("cookie %q lacks %s", set, flag)
		}
	}
	if strings.Contains(set, "Secure") {
		t.Errorf("cookie over plain http is Secure, so the browser would drop it: %q", set)
	}
	if https := r.do("POST", "/api/admin/login", `{"password":"`+testPassword+`"}`, map[string]string{"X-Forwarded-Proto": "https"}); !strings.Contains(https.header.Get("X-Test-Cookie"), "Secure") ||
		!strings.HasPrefix(https.header.Get("X-Test-Cookie"), adminHostCookie+"=") {
		t.Errorf("cookie behind https is not a Secure __Host- cookie: %q", https.header.Get("X-Test-Cookie"))
	}
	if !strings.HasPrefix(set, adminCookie+"=") {
		t.Errorf("cookie over plain http is %q, want %s (browsers drop __Host- without https)", set, adminCookie)
	}

	r.login()
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("session after login: %d", got.status)
	}
	if got := r.do("GET", "/api/admin/shops", "", nil); got.status != http.StatusOK || got.body["counts"] == nil {
		t.Fatalf("shops after login: %d %v", got.status, got.body)
	}
	session := r.cookie
	out := r.do("POST", "/api/admin/logout", "", nil)
	if out.status != http.StatusOK || !strings.Contains(out.header.Get("X-Test-Cookie"), "Max-Age=0") {
		t.Fatalf("logout: %d, cookie %q", out.status, out.header.Get("X-Test-Cookie"))
	}
	r.cookie = session
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
		t.Fatalf("the logged-out cookie still works: %d", got.status)
	}

	var actions []string
	for _, e := range r.audit() {
		actions = append([]string{e.Action}, actions...)
		if e.Actor != "admin@127.0.0.1" {
			t.Errorf("audit actor %q", e.Actor)
		}
	}
	if got := strings.Join(actions, " "); got != "login_failed login_failed login login login logout" {
		t.Fatalf("audit log %q", got)
	}
}

func TestCrossSiteAdminCallsAreRefused(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	sh, err := r.st.CreateShop(context.Background(), "+919800000001")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.do("POST", "/api/admin/login", `{"password":"`+testPassword+`"}`, map[string]string{"Origin": "https://evil.example"}); got.status != http.StatusForbidden {
		t.Fatalf("cross-site login: %d", got.status)
	}
	r.login()
	path := "/api/admin/shops/" + strconv.FormatInt(sh.ID, 10) + "/paid"
	for name, h := range map[string]map[string]string{
		"other origin":     {"Origin": "https://evil.example"},
		"cross-site fetch": {"Sec-Fetch-Site": "cross-site"},
		"same-site fetch":  {"Sec-Fetch-Site": "same-site", "Origin": ""},
		"no origin":        {"Origin": ""},
		"null origin":      {"Origin": "null"},
	} {
		if got := r.do("POST", path, "", h); got.status != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", name, got.status)
		}
	}
	if got, err := r.st.AdminShop(context.Background(), sh.ID); err != nil || got.Billing.Plan != "trial" {
		t.Fatalf("a refused call changed the shop: %+v (err %v)", got, err)
	}
	for _, e := range r.audit() {
		if e.Action == "mark_paid" {
			t.Fatalf("a refused call was audited as an action: %+v", e)
		}
	}
	if got := r.do("POST", path, "", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": ""}); got.status != http.StatusOK {
		t.Fatalf("same-origin fetch: %d %v", got.status, got.body)
	}
}

func TestAdminActionsCallTheStoreAndAreAudited(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	ctx := context.Background()
	sh, err := r.st.CreateShop(ctx, "+919800000002")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.FinishOnboarding(ctx, sh.ID, "Naya Kirana", "", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := r.st.StartTrial(ctx, sh.ID); err != nil {
		t.Fatal(err)
	}
	r.login()
	id := strconv.FormatInt(sh.ID, 10)
	steps := []struct {
		action, audit string
		check         func(billing.State) bool
	}{
		{"overdue", "make_overdue", func(b billing.State) bool { return b.Status == billing.Due && b.Plan == "trial" }},
		{"paid", "mark_paid", func(b billing.State) bool {
			return b.Status == billing.Active && b.Plan == "paid" && b.DaysLeft == paidDays
		}},
		{"suspend", "make_suspended", func(b billing.State) bool { return b.Status == billing.Suspended && !b.AdminPaused }},
		{"paid", "mark_paid", func(b billing.State) bool { return b.Status == billing.Active && b.DaysLeft == paidDays }},
		{"pause", "admin_pause", func(b billing.State) bool { return b.Status == billing.Suspended && b.AdminPaused }},
		{"resume", "admin_resume", func(b billing.State) bool { return b.Status == billing.Active && !b.AdminPaused }},
	}
	for i, step := range steps {
		got := r.do("POST", "/api/admin/shops/"+id+"/"+step.action, "", nil)
		if got.status != http.StatusOK {
			t.Fatalf("%s: %d %v", step.action, got.status, got.body)
		}
		row, err := r.st.AdminShop(ctx, sh.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !step.check(row.Billing) {
			t.Fatalf("after %s the shop's billing is %+v", step.action, row.Billing)
		}
		if shop := got.body["shop"].(map[string]any); shop["billing"].(map[string]any)["status"] != string(row.Billing.Status) {
			t.Fatalf("%s answered %v, the shop is %s", step.action, shop["billing"], row.Billing.Status)
		}
		log := r.audit()
		e := log[0]
		var detail map[string]any
		_ = json.Unmarshal(e.Detail, &detail)
		if len(log) != i+2 || e.Action != step.audit || e.ShopID == nil || *e.ShopID != sh.ID || e.ShopName != "Naya Kirana" ||
			detail["result"] != "ok" || detail["after"] != string(row.Billing.Status) {
			t.Fatalf("after %s the newest audit line is %+v %v (%d lines)", step.action, e, detail, len(log))
		}
	}

	if got := r.do("POST", "/api/admin/shops/"+id+"/delete", "", nil); got.status != http.StatusNotFound {
		t.Fatalf("an unknown action: %d", got.status)
	}
	if got := r.do("POST", "/api/admin/shops/999999/paid", "", nil); got.status != http.StatusNotFound {
		t.Fatalf("an unknown shop: %d", got.status)
	}
	if got := r.do("POST", "/api/admin/shops/x/paid", "", nil); got.status != http.StatusBadRequest {
		t.Fatalf("a bad shop id: %d", got.status)
	}
	audit := r.do("GET", "/api/admin/audit", "", nil)
	if audit.status != http.StatusOK || !strings.Contains(audit.raw, `"action":"admin_resume"`) {
		t.Fatalf("audit endpoint: %d %s", audit.status, audit.raw)
	}
}

func TestDemoShopActionsAreRefused(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	ctx := context.Background()
	if err := r.st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := r.st.DemoShop(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r.login()
	for action := range adminActions {
		got := r.do("POST", "/api/admin/shops/"+strconv.FormatInt(demo.ID, 10)+"/"+action, "", nil)
		if got.status != http.StatusConflict || got.body["error"] != "demo_shop" {
			t.Errorf("%s on the demo shop: %d %v", action, got.status, got.body)
		}
	}
	var plan string
	var paidUntil *time.Time
	var paused bool
	if err := r.pool.QueryRow(ctx, `SELECT plan, paid_until, admin_paused FROM shops WHERE id = $1`, demo.ID).Scan(&plan, &paidUntil, &paused); err != nil {
		t.Fatal(err)
	}
	if plan != "trial" || paidUntil != nil || paused {
		t.Fatalf("the demo shop changed: plan %s, paid_until %v, paused %v", plan, paidUntil, paused)
	}
	log := r.audit()
	if len(log) != len(adminActions)+1 {
		t.Fatalf("%d audit lines, want one per refused action and the login", len(log))
	}
	for _, e := range log[:len(adminActions)] {
		if !strings.Contains(string(e.Detail), "refused: demo shop") {
			t.Errorf("audit line %s %s", e.Action, e.Detail)
		}
	}
}

func TestNewShopsReachTheAdminStreamOnly(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	r.login()
	admin := openStreamAt(t, r.ts.URL+"/api/admin/events", r.cookie)
	admin.until("hello", nil)
	shopkeeper := openStream(t, r.ts)
	shopkeeper.until("hello", nil)
	waitUntil(t, "admin subscriber", func() bool {
		r.s.mu.Lock()
		defer r.s.mu.Unlock()
		return len(r.s.adminSubs) == 1
	})

	created := r.do("POST", "/api/shops", "", nil)
	if created.status != http.StatusCreated {
		t.Fatalf("new shop: %d", created.status)
	}
	id := created.body["id"].(float64)
	m := admin.until("admin_shop", func(m map[string]any) bool { return m["shop"].(map[string]any)["id"] == id })
	row := m["shop"].(map[string]any)
	phone := row["phone"].(string)
	if !strings.HasPrefix(phone, "web-") || row["billing"] == nil || row["onboarded"] != false {
		t.Fatalf("admin row %v", row)
	}

	if got := r.do("POST", "/api/admin/shops/"+strconv.FormatInt(int64(id), 10)+"/pause", "", nil); got.status != http.StatusOK {
		t.Fatalf("pause: %d", got.status)
	}
	admin.until("admin_audit", func(m map[string]any) bool { return m["entry"].(map[string]any)["action"] == "admin_pause" })
	admin.until("admin_shop", func(m map[string]any) bool {
		return m["shop"].(map[string]any)["billing"].(map[string]any)["admin_paused"] == true
	})

	sawShop := false
	deadline := time.After(500 * time.Millisecond)
	for {
		select {
		case m, ok := <-shopkeeper.events:
			if !ok {
				t.Fatal("shopkeeper stream closed")
			}
			raw, _ := json.Marshal(m)
			if strings.HasPrefix(m["type"].(string), "admin") || strings.Contains(string(raw), phone) || m["shop"] != nil || m["entry"] != nil {
				t.Fatalf("the shopkeeper stream got admin data: %s", raw)
			}
			sawShop = sawShop || m["type"] == "shop" && m["shop_id"] == id
		case <-deadline:
			if !sawShop {
				t.Fatal("the shopkeeper stream never heard the shop changed")
			}
			return
		}
	}
}

// closes waits for a stream to end, failing on any admin row that still reaches it.
func (st *stream) closes(what string) {
	st.t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case m, ok := <-st.events:
			if !ok {
				return
			}
			if m["type"] == "admin_shop" || m["type"] == "admin_audit" {
				st.t.Fatalf("%s: the stream still got %v", what, m)
			}
		case <-deadline:
			st.t.Fatalf("%s: the stream is still open", what)
		}
	}
}

func TestLogoutClosesTheAdminStream(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	r.login()
	admin := openStreamAt(t, r.ts.URL+"/api/admin/events", r.cookie)
	admin.until("hello", nil)
	if got := r.do("POST", "/api/shops", "", nil); got.status != http.StatusCreated {
		t.Fatalf("new shop: %d", got.status)
	}
	admin.until("admin_shop", nil)
	if got := r.do("POST", "/api/admin/logout", "", nil); got.status != http.StatusOK {
		t.Fatalf("logout: %d", got.status)
	}
	for range 3 {
		if got := r.do("POST", "/api/shops", "", nil); got.status != http.StatusCreated {
			t.Fatalf("new shop: %d", got.status)
		}
	}
	admin.closes("after logout")
}

func TestAnExpiredSessionClosesTheAdminStream(t *testing.T) {
	r := newAdminRig(t, testPassword, false)
	issued := strconv.FormatInt(time.Now().Add(-adminSession+1500*time.Millisecond).UnixMilli(), 10)
	r.cookie = &http.Cookie{Name: adminCookie, Value: issued + ".abc." + r.s.adminMAC(issued, "abc")}
	admin := openStreamAt(t, r.ts.URL+"/api/admin/events", r.cookie)
	admin.until("hello", nil)
	start := time.Now()
	admin.closes("after the cookie expired")
	if time.Since(start) < 300*time.Millisecond {
		t.Fatal("the stream closed before the cookie expired")
	}
}

func TestAnActionWhoseAuditFailsSaysSo(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	ctx := context.Background()
	sh, err := r.st.CreateShop(ctx, "+919800000003")
	if err != nil {
		t.Fatal(err)
	}
	r.login()
	path := "/api/admin/shops/" + strconv.FormatInt(sh.ID, 10) + "/pause"
	if got := r.do("POST", path, "", nil); got.status != http.StatusOK || got.body["audited"] != true {
		t.Fatalf("pause with the audit log working: %d %v", got.status, got.body)
	}
	var database string
	if err := r.pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	_, system := db.Roles(database)
	if _, err := r.pool.Exec(ctx, `REVOKE INSERT ON admin_audit FROM `+system); err != nil {
		t.Fatal(err)
	}
	got := r.do("POST", "/api/admin/shops/"+strconv.FormatInt(sh.ID, 10)+"/resume", "", nil)
	if got.status != http.StatusOK || got.body["audited"] != false {
		t.Fatalf("resume with the audit log failing: %d %v", got.status, got.body)
	}
	if row, err := r.st.AdminShop(ctx, sh.ID); err != nil || row.Billing.AdminPaused {
		t.Fatalf("the resume itself must stand: %+v (err %v)", row, err)
	}
}

func TestLogoutEndsEverySessionAndSurvivesARestart(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	r.login()
	first := r.cookie
	r.login()
	second := r.cookie
	r.cookie = first
	if got := r.do("POST", "/api/admin/logout", "", nil); got.status != http.StatusOK || got.body["audited"] != true {
		t.Fatalf("logout: %d %v", got.status, got.body)
	}
	for name, c := range map[string]*http.Cookie{"the logged out": first, "another browser's": second} {
		r.cookie = c
		if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
			t.Errorf("%s session after logout: %d", name, got.status)
		}
	}

	restarted := &Server{Log: r.s.Log, Store: r.st, AdminPassword: testPassword, AdminKey: r.s.AdminKey}
	ts := httptest.NewServer(restarted.Routes())
	t.Cleanup(ts.Close)
	again := &adminRig{t: t, s: restarted, ts: ts, st: r.st, pool: r.pool}
	for _, c := range []*http.Cookie{first, second} {
		again.cookie = c
		if got := again.do("GET", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
			t.Fatalf("a logged out session after a restart with the same key: %d", got.status)
		}
	}
	again.cookie = nil
	again.login()
	if got := again.do("GET", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Fatalf("a new login after the restart: %d", got.status)
	}
}

func TestALogoutThatCannotBeSavedSaysSoAndStillEndsSessions(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	ctx := context.Background()
	r.login()
	session := r.cookie
	var database string
	if err := r.pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	_, system := db.Roles(database)
	if _, err := r.pool.Exec(ctx, `REVOKE INSERT ON admin_audit FROM `+system); err != nil {
		t.Fatal(err)
	}
	got := r.do("POST", "/api/admin/logout", "", nil)
	if got.status != http.StatusInternalServerError || got.body["error"] != "logout_not_saved" ||
		!strings.Contains(got.body["message"].(string), "may come back after a restart") {
		t.Fatalf("logout with the audit log failing: %d %v", got.status, got.body)
	}
	if !strings.Contains(got.header.Get("X-Test-Cookie"), "Max-Age=0") {
		t.Errorf("the cookie was not cleared: %q", got.header.Get("X-Test-Cookie"))
	}
	r.cookie = session
	if got := r.do("GET", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
		t.Fatalf("the session still works after an unsaved logout: %d", got.status)
	}
}

func TestAShopChangeAfterExpiryClosesTheStreamWithoutTheRow(t *testing.T) {
	r := newAdminRigPinging(t, testPassword, true, time.Hour)
	issued := strconv.FormatInt(time.Now().Add(-adminSession+time.Second).UnixMilli(), 10)
	r.cookie = &http.Cookie{Name: adminCookie, Value: issued + ".abc." + r.s.adminMAC(issued, "abc")}
	admin := openStreamAt(t, r.ts.URL+"/api/admin/events", r.cookie)
	admin.until("hello", nil)
	waitUntil(t, "admin subscriber", func() bool {
		r.s.mu.Lock()
		defer r.s.mu.Unlock()
		return len(r.s.adminSubs) == 1
	})
	time.Sleep(1200 * time.Millisecond)
	if got := r.do("POST", "/api/shops", "", nil); got.status != http.StatusCreated {
		t.Fatalf("new shop: %d", got.status)
	}
	admin.closes("a shop change after the session expired")
}

func TestLogoutClosesAQuietAdminStream(t *testing.T) {
	r := newAdminRigPinging(t, testPassword, false, time.Hour)
	r.login()
	admin := openStreamAt(t, r.ts.URL+"/api/admin/events", r.cookie)
	admin.until("hello", nil)
	waitUntil(t, "admin subscriber", func() bool {
		r.s.mu.Lock()
		defer r.s.mu.Unlock()
		return len(r.s.adminSubs) == 1
	})
	r.do("POST", "/api/admin/logout", "", nil)
	admin.closes("logout with nothing else sent to the stream")
}

func TestCloseStreamsEndsShopAndAdminStreams(t *testing.T) {
	r := newAdminRigPinging(t, testPassword, false, time.Hour)
	r.login()
	admin := openStreamAt(t, r.ts.URL+"/api/admin/events", r.cookie)
	admin.until("hello", nil)
	shop := openStream(t, r.ts)
	shop.until("hello", nil)
	r.s.CloseStreams()
	admin.closes("shutdown")
	shop.closes("shutdown")
}
