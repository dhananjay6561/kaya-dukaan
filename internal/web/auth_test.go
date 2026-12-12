package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
)

// call sends a request with an optional bearer token or cookie and decodes a JSON answer.
func call(t *testing.T, method, url, body, bearer string, cookie *http.Cookie, origin string) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

// signIn keeps a session for a member, as a verified sign-up does, and returns its token.
func signIn(t *testing.T, st *store.Store, shopID, memberID int64, client string) string {
	t.Helper()
	token, hash := newSessionToken()
	if _, err := st.CreateSession(context.Background(), shopID, memberID, hash, client, "test", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return token
}

type shops struct {
	a, b           *store.Shop
	aOwner, bOwner *store.Member
	aHelper        *store.Member
}

func twoShops(t *testing.T, st *store.Store) shops {
	t.Helper()
	ctx := context.Background()
	var x shops
	var err error
	if x.a, err = st.CreateShop(ctx, "919811110001"); err != nil {
		t.Fatal(err)
	}
	if x.b, err = st.CreateShop(ctx, "919822220002"); err != nil {
		t.Fatal(err)
	}
	if x.aOwner, err = st.Owner(ctx, x.a.ID); err != nil {
		t.Fatal(err)
	}
	if x.bOwner, err = st.Owner(ctx, x.b.ID); err != nil {
		t.Fatal(err)
	}
	code, err := st.NewJoinCode(ctx, x.a.ID, &x.aOwner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, x.aHelper, err = st.Join(ctx, "919833330012", code); err != nil {
		t.Fatal(err)
	}
	return x
}

func TestTheAppGetsASessionOnceAfterTheCodeIsSent(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, &fakeWA{status: wa.Status{State: "connected", Phone: "919900000001"}})
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}

	_, out := call(t, "POST", ts.URL+"/api/auth/whatsapp/start", `{"phone":"9812345678"}`, "", nil, "")
	token, _ := out["token"].(string)
	body := `{"token":"` + token + `","client":"app","device":"Pixel 7"}`
	if _, st := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", body, "", nil, ""); st["status"] != "waiting" || st["session"] != nil {
		t.Fatalf("waiting: %v", st)
	}
	if _, handled, err := s.Agent.VerifySignup(context.Background(), "919812345678", "KAYA "+out["code"].(string), nil, nil); err != nil || !handled {
		t.Fatalf("verify: %v %v", handled, err)
	}
	resp, got := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", body, "", nil, "")
	session, _ := got["session"].(string)
	if got["status"] != "verified" || got["role"] != "owner" || session == "" || len(resp.Cookies()) != 0 {
		t.Fatalf("verified: %v cookies %v", got, resp.Cookies())
	}
	if _, again := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", body, "", nil, ""); again["status"] != "verified" || again["session"] != nil {
		t.Fatalf("asked again: %v", again)
	}
	if _, plain := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", `{"token":"`+token+`"}`, "", nil, ""); plain["session"] != nil {
		t.Fatalf("without a client: %v", plain)
	}

	resp, me := call(t, "GET", ts.URL+"/api/me", "", session, nil, "")
	if resp.StatusCode != http.StatusOK || me["shop_id"] != got["shop_id"] || me["role"] != "owner" {
		t.Fatalf("me: %d %v", resp.StatusCode, me)
	}
	if resp, me := call(t, "GET", ts.URL+"/api/me", "", "", nil, ""); resp.StatusCode != http.StatusUnauthorized || me["error"] != "login" {
		t.Fatalf("me without a session: %d %v", resp.StatusCode, me)
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/me", "", "made-up", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me with a made-up token: %d", resp.StatusCode)
	}
	resp, list := callList(t, ts.URL+"/api/auth/sessions", session)
	if resp.StatusCode != http.StatusOK || len(list) != 1 || list[0]["device"] != "Pixel 7" || list[0]["client"] != "app" || list[0]["current"] != true {
		t.Fatalf("sessions: %d %v", resp.StatusCode, list)
	}
	if resp, out := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", `{"token":"x","client":"tv"}`, "", nil, ""); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a bad client: %d %v", resp.StatusCode, out)
	}
}

func callList(t *testing.T, url, bearer string) (*http.Response, []map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func TestTheWebsiteGetsACookieOnlyOnItsOwnPage(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, &fakeWA{status: wa.Status{State: "connected", Phone: "919900000001"}})
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}
	_, out := call(t, "POST", ts.URL+"/api/auth/whatsapp/start", `{"phone":"9812345678"}`, "", nil, "")
	if _, _, err := s.Agent.VerifySignup(context.Background(), "919812345678", "KAYA "+out["code"].(string), nil, nil); err != nil {
		t.Fatal(err)
	}
	body := `{"token":"` + out["token"].(string) + `","client":"web"}`
	if resp, got := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", body, "", nil, "https://evil.example"); resp.StatusCode != http.StatusForbidden || got["error"] != "cross_site" {
		t.Fatalf("another site: %d %v", resp.StatusCode, got)
	}
	resp, got := call(t, "POST", ts.URL+"/api/auth/whatsapp/status", body, "", nil, ts.URL)
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == userCookie {
			cookie = c
		}
	}
	if got["status"] != "verified" || got["session"] != nil || cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("own page: %v cookie %+v", got, cookie)
	}
	if resp, me := call(t, "GET", ts.URL+"/api/me", "", "", cookie, ""); resp.StatusCode != http.StatusOK || me["role"] != "owner" {
		t.Fatalf("me by cookie: %d %v", resp.StatusCode, me)
	}
	if resp, out := call(t, "POST", ts.URL+"/api/auth/logout", "", "", cookie, "https://evil.example"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("logout from another site: %d %v", resp.StatusCode, out)
	}
	resp, _ = call(t, "POST", ts.URL+"/api/auth/logout", "", "", cookie, ts.URL)
	if resp.StatusCode != http.StatusNoContent || len(resp.Cookies()) == 0 || resp.Cookies()[0].MaxAge >= 0 {
		t.Fatalf("logout: %d %v", resp.StatusCode, resp.Cookies())
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/me", "", "", cookie, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout: %d", resp.StatusCode)
	}
}

func TestWithLoginRequiredEachShopSeesOnlyItself(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}
	x := twoShops(t, st)
	a := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	stateOf := func(id int64) string { return fmt.Sprintf("%s/api/shops/%d/state", ts.URL, id) }

	if resp, _ := call(t, "GET", stateOf(x.b.ID), "", "", nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("open: another shop's state: %d", resp.StatusCode)
	}
	s.LoginRequired = true
	if resp, out := call(t, "GET", stateOf(x.a.ID), "", "", nil, ""); resp.StatusCode != http.StatusUnauthorized || out["error"] != "login" {
		t.Fatalf("no session: %d %v", resp.StatusCode, out)
	}
	if resp, _ := call(t, "GET", stateOf(x.a.ID), "", a, nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("own shop: %d", resp.StatusCode)
	}
	for _, path := range []string{"/state", "/members"} {
		if resp, out := call(t, "GET", fmt.Sprintf("%s/api/shops/%d%s", ts.URL, x.b.ID, path), "", a, nil, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "not_your_shop" {
			t.Fatalf("another shop's %s: %d %v", path, resp.StatusCode, out)
		}
	}
	if resp, out := call(t, "POST", fmt.Sprintf("%s/api/shops/%d/say", ts.URL, x.b.ID), `{"text":"Ramesh ko 200 udhaar"}`, a, nil, ""); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("writing to another shop: %d %v", resp.StatusCode, out)
	}
	resp, list := callList(t, ts.URL+"/api/shops", a)
	if resp.StatusCode != http.StatusOK || len(list) != 1 || list[0]["id"] != float64(x.a.ID) {
		t.Fatalf("shop list: %d %v", resp.StatusCode, list)
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/shops", "", "", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("shop list without a session: %d", resp.StatusCode)
	}
	if resp, out := call(t, "POST", ts.URL+"/api/shops", "", a, nil, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "sign_up" {
		t.Fatalf("new shop: %d %v", resp.StatusCode, out)
	}
	if resp, _ := call(t, "POST", ts.URL+"/api/tts", `{"text":"hi"}`, "", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tts without a session: %d", resp.StatusCode)
	}
}

func TestACookieChangeMustComeFromKayasOwnPage(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}
	s.LoginRequired = true
	x := twoShops(t, st)
	cookie := &http.Cookie{Name: userCookie, Value: signIn(t, st, x.a.ID, x.aOwner.ID, "web")}
	url := fmt.Sprintf("%s/api/shops/%d/say", ts.URL, x.a.ID)
	if resp, out := call(t, "POST", url, `{"text":"Ramesh ko 200 udhaar"}`, "", cookie, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "cross_site" {
		t.Fatalf("no origin: %d %v", resp.StatusCode, out)
	}
	if resp, out := call(t, "POST", url, `{"text":"Ramesh ko 200 udhaar"}`, "", cookie, ts.URL); resp.StatusCode != http.StatusOK {
		t.Fatalf("own page: %d %v", resp.StatusCode, out)
	}
	if resp, _ := call(t, "GET", fmt.Sprintf("%s/api/shops/%d/state", ts.URL, x.a.ID), "", "", cookie, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("a read needs no origin: %d", resp.StatusCode)
	}
}

func TestAHelpersSessionWritesAsTheHelperAndCannotRemoveHelpers(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}
	s.LoginRequired = true
	x := twoShops(t, st)
	ctx := context.Background()
	if err := st.FinishOnboarding(ctx, x.a.ID, "Shree Ganesh Kirana", "Sharma ji", "hi"); err != nil {
		t.Fatal(err)
	}
	h := signIn(t, st, x.a.ID, x.aHelper.ID, "app")
	if resp, out := call(t, "POST", fmt.Sprintf("%s/api/shops/%d/say", ts.URL, x.a.ID), `{"text":"Ramesh ko 200 udhaar"}`, h, nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("say: %d %v", resp.StatusCode, out)
	}
	entries, err := st.Entries(ctx, x.a.ID, 5)
	if err != nil || len(entries) != 1 || entries[0].WrittenBy == nil || entries[0].WrittenBy.MemberID != x.aHelper.ID {
		t.Fatalf("entries: %+v (err %v)", entries, err)
	}
	if resp, out := call(t, "DELETE", fmt.Sprintf("%s/api/shops/%d/members/%d", ts.URL, x.a.ID, x.aHelper.ID), "", h, nil, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "owner_only" {
		t.Fatalf("a helper removing a helper: %d %v", resp.StatusCode, out)
	}
	o := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	if resp, out := call(t, "DELETE", fmt.Sprintf("%s/api/shops/%d/members/%d", ts.URL, x.a.ID, x.aHelper.ID), "", o, nil, ""); resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		t.Fatalf("the owner removing the helper: %d %v", resp.StatusCode, out)
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/me", "", h, nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a removed helper is still signed in: %d", resp.StatusCode)
	}
}

func TestSigningOutAnotherDevice(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	phone := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	laptop := signIn(t, st, x.a.ID, x.aOwner.ID, "web")
	other := signIn(t, st, x.b.ID, x.bOwner.ID, "app")
	_, list := callList(t, ts.URL+"/api/auth/sessions", phone)
	if len(list) != 2 {
		t.Fatalf("sessions: %v", list)
	}
	var laptopID float64
	for _, v := range list {
		if v["client"] == "web" {
			laptopID, _ = v["id"].(float64)
		}
	}
	_, theirs := callList(t, ts.URL+"/api/auth/sessions", other)
	if resp, _ := call(t, "DELETE", fmt.Sprintf("%s/api/auth/sessions/%d", ts.URL, int64(theirs[0]["id"].(float64))), "", phone, nil, ""); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("ending another shop's session: %d", resp.StatusCode)
	}
	if resp, _ := call(t, "DELETE", fmt.Sprintf("%s/api/auth/sessions/%d", ts.URL, int64(laptopID)), "", phone, nil, ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("ending the laptop: %d", resp.StatusCode)
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/me", "", laptop, nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the laptop is still signed in: %d", resp.StatusCode)
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/me", "", other, nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("the other shop was signed out: %d", resp.StatusCode)
	}
}

func TestWithLoginRequiredKayasQRIsForTheAdminOnly(t *testing.T) {
	st := testStore(t)
	f := &fakeWA{status: wa.Status{State: "qr", QR: "2@secret-pairing"}}
	s, ts := newTestServer(t, f)
	s.Store = st
	s.LoginRequired = true
	x := twoShops(t, st)
	a := signIn(t, st, x.a.ID, x.aOwner.ID, "app")

	_, cfg := call(t, "GET", ts.URL+"/api/config", "", "", nil, "")
	if cfg["login"] != "required" || strings.Contains(fmt.Sprint(cfg), "secret-pairing") {
		t.Fatalf("config: %v", cfg)
	}
	for _, c := range []struct{ method, path string }{{"GET", "/api/whatsapp/qr.png"}, {"POST", "/api/whatsapp/repair"}, {"POST", "/api/whatsapp/pair-code"}} {
		if resp, _ := call(t, c.method, ts.URL+c.path, `{"phone":"919812345678"}`, a, nil, ""); resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s: %d", c.method, c.path, resp.StatusCode)
		}
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/events", "", "", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("events without a session: %d", resp.StatusCode)
	}

	ev := openStreamBearer(t, ts.URL+"/api/events", a)
	first := ev.next()
	if first["type"] != "whatsapp" || strings.Contains(fmt.Sprint(first), "secret-pairing") {
		t.Fatalf("first event: %v", first)
	}
	ev.until("hello", nil)
	s.Notify(x.b.ID)
	s.Notify(x.a.ID)
	if got := ev.next(); got["type"] != "shop" || got["shop_id"] != float64(x.a.ID) {
		t.Fatalf("expected only its own shop's change, got %v", got)
	}
	// Kaya's WhatsApp going up or down still reaches a signed-in page, without the QR code.
	s.broadcast(event(eventWhatsApp, map[string]any{"status": s.waStatus()}))
	if got := ev.next(); got["type"] != "whatsapp" || strings.Contains(fmt.Sprint(got), "secret-pairing") {
		t.Fatalf("expected Kaya's WhatsApp status, got %v", got)
	}
}

func openStreamBearer(t *testing.T, url, bearer string) *stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("events: %d", resp.StatusCode)
	}
	return readStream(t, resp, cancel)
}

// readStream reads server-sent events from an open /api/events answer.
func readStream(t *testing.T, resp *http.Response, cancel context.CancelFunc) *stream {
	t.Helper()
	st := &stream{t: t, cancel: cancel, events: make(chan map[string]any, 64)}
	go func() {
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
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

func TestAHelperCannotHearTheSummaryOrListHelpersOnTheWeb(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}
	s.LoginRequired = true
	x := twoShops(t, st)
	if err := st.FinishOnboarding(context.Background(), x.a.ID, "Shree Ganesh Kirana", "Sharma ji", "hi"); err != nil {
		t.Fatal(err)
	}
	h := signIn(t, st, x.a.ID, x.aHelper.ID, "app")
	o := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	for _, c := range []struct{ method, path string }{{"POST", "summary"}, {"GET", "members"}} {
		url := fmt.Sprintf("%s/api/shops/%d/%s", ts.URL, x.a.ID, c.path)
		if resp, out := call(t, c.method, url, "", h, nil, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "owner_only" {
			t.Fatalf("a helper's %s %s: %d %v", c.method, c.path, resp.StatusCode, out)
		}
		if resp, out := call(t, c.method, url, "", o, nil, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("the owner's %s %s: %d %v", c.method, c.path, resp.StatusCode, out)
		}
	}
}

func TestTheOwnerSeesAndSignsOutAHelpersDevice(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	o := signIn(t, st, x.a.ID, x.aOwner.ID, "web")
	h := signIn(t, st, x.a.ID, x.aHelper.ID, "app")
	signIn(t, st, x.b.ID, x.bOwner.ID, "app")
	_, list := callList(t, ts.URL+"/api/auth/sessions", o)
	var helperID float64
	for _, v := range list {
		if v["role"] == "helper" {
			helperID, _ = v["id"].(float64)
		}
	}
	if len(list) != 2 || helperID == 0 {
		t.Fatalf("the owner should see their own and the helper's device, not another shop's: %v", list)
	}
	_, mine := callList(t, ts.URL+"/api/auth/sessions", h)
	if len(mine) != 1 || mine[0]["role"] != "helper" {
		t.Fatalf("a helper should see only their own device: %v", mine)
	}
	var ownerID float64
	for _, v := range list {
		if v["role"] == "owner" {
			ownerID, _ = v["id"].(float64)
		}
	}
	if resp, _ := call(t, "DELETE", fmt.Sprintf("%s/api/auth/sessions/%d", ts.URL, int64(ownerID)), "", h, nil, ""); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a helper signing out the owner: %d", resp.StatusCode)
	}
	if resp, _ := call(t, "DELETE", fmt.Sprintf("%s/api/auth/sessions/%d", ts.URL, int64(helperID)), "", o, nil, ts.URL); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("the owner signing out the helper's phone: %d", resp.StatusCode)
	}
	if resp, _ := call(t, "GET", ts.URL+"/api/me", "", h, nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the helper's phone is still signed in: %d", resp.StatusCode)
	}
}

func TestTheWebsitesCookieIsRenewedWhenUsed(t *testing.T) {
	pool := dbtest.New(t)
	st := store.New(pool)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	token := signIn(t, st, x.a.ID, x.aOwner.ID, "web")
	cookie := &http.Cookie{Name: userCookie, Value: token}
	renewed := func() *http.Cookie {
		t.Helper()
		resp, _ := call(t, "GET", ts.URL+"/api/me", "", "", cookie, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("me: %d", resp.StatusCode)
		}
		for _, c := range resp.Cookies() {
			if c.Name == userCookie {
				return c
			}
		}
		return nil
	}
	if c := renewed(); c != nil {
		t.Fatalf("a session used a moment ago sent its cookie again: %+v", c)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE sessions SET last_seen = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	c := renewed()
	if c == nil || c.Value != token || c.MaxAge != int(sessionKeep.Seconds()) || !c.HttpOnly {
		t.Fatalf("a session used after a while should renew its cookie for 60 days: %+v", c)
	}
}

func TestOverHTTPSOnlyTheHostCookieCounts(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	token := signIn(t, st, x.a.ID, x.aOwner.ID, "web")
	for _, c := range []struct {
		name string
		want int
	}{{userCookie, http.StatusUnauthorized}, {userHostCookie, http.StatusOK}} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/me", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.AddCookie(&http.Cookie{Name: c.name, Value: token})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Fatalf("over https with %s: %d, want %d", c.name, resp.StatusCode, c.want)
		}
	}
}
