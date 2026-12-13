package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/mail"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// fakeMail keeps the emails it was asked to send instead of sending them.
type fakeMail struct {
	mu   sync.Mutex
	sent []mail.Message
	err  error
}

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, m)
	return nil
}

// code is the code in the last email sent to to.
func (f *fakeMail) code(t *testing.T, to string) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.sent) - 1; i >= 0; i-- {
		if f.sent[i].To == to {
			return f.sent[i].Subject[len(f.sent[i].Subject)-6:]
		}
	}
	t.Fatalf("no email to %s", to)
	return ""
}

func (f *fakeMail) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func emailServer(t *testing.T) (*Server, string, *store.Store, *fakeMail) {
	t.Helper()
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	s.Agent = &agent.Agent{Store: st, Fallback: nlu.Rules{}}
	fm := &fakeMail{}
	s.Mail = fm
	return s, ts.URL, st, fm
}

func TestEmailSignInIsOffWithoutAMailServer(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	if _, cfg := call(t, "GET", ts.URL+"/api/config", "", "", nil, ""); cfg["email"] != false {
		t.Fatalf("config: %v", cfg)
	}
	for _, path := range []string{"/api/auth/email/start", "/api/auth/email/verify"} {
		if resp, out := call(t, "POST", ts.URL+path, `{"email":"ramesh@example.com","code":"123456","client":"app"}`, "", nil, ""); resp.StatusCode != http.StatusServiceUnavailable || out["error"] != "email_off" {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, out)
		}
	}
	s.Mail = &fakeMail{}
	if _, cfg := call(t, "GET", ts.URL+"/api/config", "", "", nil, ""); cfg["email"] != true {
		t.Fatalf("config with mail: %v", cfg)
	}
}

func TestAnEmailCodeOpensANewShop(t *testing.T) {
	_, url, st, fm := emailServer(t)
	resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":" Ramesh@Example.com "}`, "", nil, "")
	if resp.StatusCode != http.StatusOK || out["sent"] != true || out["email"] != "ramesh@example.com" {
		t.Fatalf("start: %d %v", resp.StatusCode, out)
	}
	code := fm.code(t, "ramesh@example.com")
	body := fmt.Sprintf(`{"email":"ramesh@example.com","code":"%s","client":"app","device":"Pixel 7","lang":"en"}`, code)
	resp, got := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, "")
	session, _ := got["session"].(string)
	if resp.StatusCode != http.StatusOK || got["new"] != true || got["role"] != "owner" || got["signed_in"] != true || session == "" || len(resp.Cookies()) != 0 {
		t.Fatalf("verify: %d %v", resp.StatusCode, got)
	}
	_, me := call(t, "GET", url+"/api/me", "", session, nil, "")
	if me["email"] != "ramesh@example.com" || me["shop_id"] != got["shop_id"] || me["lang"] != "en" {
		t.Fatalf("me: %v", me)
	}
	shopID := int64(got["shop_id"].(float64))
	shop, err := st.Shop(context.Background(), shopID)
	if err != nil || !store.IsWebPhone(shop.Phone) {
		t.Fatalf("the new shop: %+v (err %v)", shop, err)
	}
	msgs, err := st.Messages(context.Background(), shopID, 5)
	if err != nil || len(msgs) != 1 || msgs[0].Role != "kaya" || !strings.Contains(msgs[0].Text, "email is verified") || !strings.Contains(msgs[0].Text, "shop called") {
		t.Fatalf("the first chat line should ask the shop's name: %+v (err %v)", msgs, err)
	}
	if resp, again := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, ""); resp.StatusCode != http.StatusBadRequest || again["error"] != "expired" {
		t.Fatalf("the same code again: %d %v", resp.StatusCode, again)
	}
}

func TestAnEmailCodeSignsInToTheShopWithThatEmail(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	if err := st.SetMemberEmail(context.Background(), x.a.ID, x.aOwner.ID, "ramesh@example.com"); err != nil {
		t.Fatal(err)
	}
	if resp, _ := call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, url); resp.StatusCode != http.StatusOK {
		t.Fatalf("start: %d", resp.StatusCode)
	}
	body := fmt.Sprintf(`{"email":"ramesh@example.com","code":"%s","client":"web","device":"Chrome on Mac"}`, fm.code(t, "ramesh@example.com"))
	resp, got := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, url)
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == userCookie {
			cookie = c
		}
	}
	if resp.StatusCode != http.StatusOK || got["new"] != nil || got["session"] != nil || cookie == nil || !cookie.HttpOnly {
		t.Fatalf("verify: %d %v cookie %+v", resp.StatusCode, got, cookie)
	}
	_, me := call(t, "GET", url+"/api/me", "", "", cookie, "")
	if me["shop_id"] != float64(x.a.ID) || me["member_id"] != float64(x.aOwner.ID) || me["role"] != "owner" {
		t.Fatalf("me: %v", me)
	}
}

func TestEmailStartSaysTheSameWhetherOrNotTheEmailIsKnown(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	if err := st.SetMemberEmail(context.Background(), x.a.ID, x.aOwner.ID, "known@example.com"); err != nil {
		t.Fatal(err)
	}
	answer := func(email string) []string {
		var out []string
		for range 4 {
			resp, got := call(t, "POST", url+"/api/auth/email/start", `{"email":"`+email+`"}`, "", nil, "")
			delete(got, "email")
			delete(got, "expires_at")
			out = append(out, fmt.Sprint(resp.StatusCode, got))
		}
		return out
	}
	known, unknown := answer("known@example.com"), answer("unknown@example.com")
	if fmt.Sprint(known) != fmt.Sprint(unknown) {
		t.Fatalf("known %v, unknown %v", known, unknown)
	}
	if !strings.HasPrefix(known[emailCodesPerAsker], "429") || !strings.Contains(known[emailCodesPerAsker], "too_many") {
		t.Fatalf("one code past the client's limit: %v", known[emailCodesPerAsker])
	}
	if fm.count() != 2*emailCodesPerAsker {
		t.Fatalf("sent %d emails, want %d to each", fm.count(), emailCodesPerAsker)
	}
}

func TestWrongAndUsedEmailCodes(t *testing.T) {
	_, url, _, fm := emailServer(t)
	call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, "")
	code := fm.code(t, "ramesh@example.com")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	verify := func(c string) (*http.Response, map[string]any) {
		return call(t, "POST", url+"/api/auth/email/verify", `{"email":"ramesh@example.com","code":"`+c+`","client":"app"}`, "", nil, "")
	}
	if resp, out := verify("12ab56"); resp.StatusCode != http.StatusBadRequest || out["error"] != "bad_code" || out["tries_left"] != nil {
		t.Fatalf("not 6 digits: %d %v", resp.StatusCode, out)
	}
	for i := 1; i < emailWrongPerAsker; i++ {
		if resp, out := verify(wrong); resp.StatusCode != http.StatusBadRequest || out["error"] != "bad_code" || out["tries_left"] != float64(emailWrongPerAsker-i) {
			t.Fatalf("wrong try %d: %d %v", i, resp.StatusCode, out)
		}
	}
	if resp, out := verify(wrong); resp.StatusCode != http.StatusTooManyRequests || out["error"] != "locked" {
		t.Fatalf("the fifth wrong try: %d %v", resp.StatusCode, out)
	}
	if resp, out := verify(code); resp.StatusCode != http.StatusTooManyRequests || out["error"] != "locked" {
		t.Fatalf("the right code after five wrong ones: %d %v", resp.StatusCode, out)
	}
	call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, "")
	code = fm.code(t, "ramesh@example.com")
	if resp, out := verify(code[:3] + " " + code[3:]); resp.StatusCode != http.StatusOK {
		t.Fatalf("a new code, typed with a space: %d %v", resp.StatusCode, out)
	}
	if resp, out := verify(code); resp.StatusCode == http.StatusOK {
		t.Fatalf("a used code signed in again: %v", out)
	}
	for _, body := range []string{`{"email":"ramesh","code":"123456","client":"app"}`, `{"email":"ramesh@example.com","code":"123456","client":"tv"}`, `not json`} {
		if resp, _ := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, ""); resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d", body, resp.StatusCode)
		}
	}
}

func TestEmailCodesPerClientAreLimited(t *testing.T) {
	_, url, _, _ := emailServer(t)
	for i := range emailStartsPerClient {
		if resp, out := call(t, "POST", url+"/api/auth/email/start", fmt.Sprintf(`{"email":"shop%d@example.com"}`, i), "", nil, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("code %d: %d %v", i+1, resp.StatusCode, out)
		}
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":"one.more@example.com"}`, "", nil, ""); resp.StatusCode != http.StatusTooManyRequests || out["error"] != "too_many" {
		t.Fatalf("past the client's limit: %d %v", resp.StatusCode, out)
	}
	for i := range emailTriesPerClient {
		call(t, "POST", url+"/api/auth/email/verify", fmt.Sprintf(`{"email":"shop%d@example.com","code":"000000","client":"app"}`, i%emailStartsPerClient), "", nil, "")
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/verify", `{"email":"shop2@example.com","code":"000000","client":"app"}`, "", nil, ""); resp.StatusCode != http.StatusTooManyRequests || out["error"] != "too_many" {
		t.Fatalf("past the client's tries: %d %v", resp.StatusCode, out)
	}
}

func TestAnUnsentEmailCodeIsForgotten(t *testing.T) {
	_, url, _, fm := emailServer(t)
	fm.err = errors.New("535 bad login")
	for range emailCodesPerAsker {
		if resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, ""); resp.StatusCode != http.StatusBadGateway || out["error"] != "mail_failed" || strings.Contains(fmt.Sprint(out), "535") {
			t.Fatalf("a failed send: %d %v", resp.StatusCode, out)
		}
	}
	fm.err = nil
	if resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("after failed sends: %d %v", resp.StatusCode, out)
	}
}

func TestEmailSignInWorksWithLoginRequired(t *testing.T) {
	s, url, _, fm := emailServer(t)
	s.LoginRequired = true
	if resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("start: %d %v", resp.StatusCode, out)
	}
	body := `{"email":"ramesh@example.com","code":"` + fm.code(t, "ramesh@example.com") + `","client":"app"}`
	resp, got := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, "")
	session, _ := got["session"].(string)
	if resp.StatusCode != http.StatusOK || session == "" {
		t.Fatalf("verify: %d %v", resp.StatusCode, got)
	}
	if resp, _ := call(t, "GET", fmt.Sprintf("%s/api/shops/%d/state", url, int64(got["shop_id"].(float64))), "", session, nil, ""); resp.StatusCode != http.StatusOK {
		t.Fatalf("its own shop: %d", resp.StatusCode)
	}
}

func TestEmailSignInRefusesOtherSites(t *testing.T) {
	_, url, _, fm := emailServer(t)
	if resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, "https://evil.example"); resp.StatusCode != http.StatusForbidden || out["error"] != "cross_site" {
		t.Fatalf("start from another site: %d %v", resp.StatusCode, out)
	}
	req, _ := http.NewRequest("POST", url+"/api/auth/email/start", strings.NewReader(`{"email":"ramesh@example.com"}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("start with Sec-Fetch-Site cross-site: %v %v", resp, err)
	}
	if fm.count() != 0 {
		t.Fatalf("another site's page sent %d emails", fm.count())
	}
	call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, url)
	body := `{"email":"ramesh@example.com","code":"` + fm.code(t, "ramesh@example.com") + `","client":"web"}`
	for _, origin := range []string{"https://evil.example", ""} {
		if resp, out := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, origin); resp.StatusCode != http.StatusForbidden || out["error"] != "cross_site" || len(resp.Cookies()) != 0 {
			t.Fatalf("a website sign-in from %q: %d %v", origin, resp.StatusCode, out)
		}
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/verify", body, "", nil, url); resp.StatusCode != http.StatusOK || len(resp.Cookies()) == 0 {
		t.Fatalf("from Kaya's own page: %d %v", resp.StatusCode, out)
	}
}

func TestAnOwnerAddsAnEmailAndSignsInWithIt(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	owner := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	if resp, out := call(t, "POST", url+"/api/auth/email/add", `{"email":"ramesh@example.com"}`, "", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("add without a session: %d %v", resp.StatusCode, out)
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/add", `{"email":"ramesh@example.com"}`, owner, nil, ""); resp.StatusCode != http.StatusOK || out["sent"] != true {
		t.Fatalf("add: %d %v", resp.StatusCode, out)
	}
	code := fm.code(t, "ramesh@example.com")
	if !strings.Contains(fm.sent[len(fm.sent)-1].Text, "add this email") {
		t.Fatalf("the add email: %s", fm.sent[len(fm.sent)-1].Text)
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/verify", `{"email":"ramesh@example.com","code":"`+code+`","client":"app"}`, "", nil, ""); resp.StatusCode != http.StatusBadRequest || out["error"] != "expired" {
		t.Fatalf("an add code used to sign in: %d %v", resp.StatusCode, out)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/add/verify", `{"email":"ramesh@example.com","code":"`+wrong+`"}`, owner, nil, ""); resp.StatusCode != http.StatusBadRequest || out["error"] != "bad_code" {
		t.Fatalf("add verify with a wrong code: %d %v", resp.StatusCode, out)
	}
	if _, me := call(t, "GET", url+"/api/me", "", owner, nil, ""); me["email"] != "" {
		t.Fatalf("a wrong code saved the email: %v", me)
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/add/verify", `{"email":"ramesh@example.com","code":"`+code+`"}`, owner, nil, ""); resp.StatusCode != http.StatusOK || out["email"] != "ramesh@example.com" {
		t.Fatalf("add verify: %d %v", resp.StatusCode, out)
	}
	if _, me := call(t, "GET", url+"/api/me", "", owner, nil, ""); me["email"] != "ramesh@example.com" {
		t.Fatalf("me: %v", me)
	}
	call(t, "POST", url+"/api/auth/email/start", `{"email":"ramesh@example.com"}`, "", nil, "")
	_, got := call(t, "POST", url+"/api/auth/email/verify", `{"email":"ramesh@example.com","code":"`+fm.code(t, "ramesh@example.com")+`","client":"app"}`, "", nil, "")
	if got["shop_id"] != float64(x.a.ID) || got["member_id"] != float64(x.aOwner.ID) || got["new"] != nil {
		t.Fatalf("signing in with the added email: %v", got)
	}

	other := signIn(t, st, x.b.ID, x.bOwner.ID, "app")
	call(t, "POST", url+"/api/auth/email/add", `{"email":"ramesh@example.com"}`, other, nil, "")
	if resp, out := call(t, "POST", url+"/api/auth/email/add/verify", `{"email":"ramesh@example.com","code":"`+fm.code(t, "ramesh@example.com")+`"}`, other, nil, ""); resp.StatusCode != http.StatusConflict || out["error"] != "email_taken" {
		t.Fatalf("another shop adding the same email: %d %v", resp.StatusCode, out)
	}
}

func TestAHelperCannotAddAnEmail(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	helper := signIn(t, st, x.a.ID, x.aHelper.ID, "app")
	for _, path := range []string{"/api/auth/email/add", "/api/auth/email/add/verify"} {
		if resp, out := call(t, "POST", url+path, `{"email":"helper@example.com","code":"123456"}`, helper, nil, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "owner_only" {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, out)
		}
	}
	if fm.count() != 0 {
		t.Fatalf("a helper's request sent %d emails", fm.count())
	}
}

func TestAddingAnEmailByCookieMustComeFromKayasOwnPage(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	cookie := &http.Cookie{Name: userCookie, Value: signIn(t, st, x.a.ID, x.aOwner.ID, "web")}
	if resp, out := call(t, "POST", url+"/api/auth/email/add", `{"email":"ramesh@example.com"}`, "", cookie, "https://evil.example"); resp.StatusCode != http.StatusForbidden || out["error"] != "cross_site" {
		t.Fatalf("add from another site: %d %v", resp.StatusCode, out)
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/add", `{"email":"ramesh@example.com"}`, "", cookie, url); resp.StatusCode != http.StatusOK || fm.count() != 1 {
		t.Fatalf("add from Kaya's own page: %d %v", resp.StatusCode, out)
	}
}

// callFrom is call for a client at addr, behind a proxy the server trusts.
func callFrom(t *testing.T, url, body, addr string) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", addr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func TestAStrangerCannotLockAnOwnerOutOfTheirEmail(t *testing.T) {
	s, url, _, fm := emailServer(t)
	s.TrustProxy, _ = ParseTrustProxy("loopback")
	const owner, stranger = "198.51.100.7", "203.0.113.5"
	start := `{"email":"ramesh@example.com"}`
	if resp, out := callFrom(t, url+"/api/auth/email/start", start, owner); resp.StatusCode != http.StatusOK {
		t.Fatalf("the owner's code: %d %v", resp.StatusCode, out)
	}
	code := fm.code(t, "ramesh@example.com")
	for i := range emailCodesPerAsker {
		if resp, out := callFrom(t, url+"/api/auth/email/start", start, stranger); resp.StatusCode != http.StatusOK {
			t.Fatalf("the stranger's code %d: %d %v", i+1, resp.StatusCode, out)
		}
	}
	if resp, out := callFrom(t, url+"/api/auth/email/start", start, stranger); resp.StatusCode != http.StatusTooManyRequests || out["error"] != "too_many" {
		t.Fatalf("the stranger past their codes: %d %v", resp.StatusCode, out)
	}
	wrong := "000000"
	for _, m := range fm.sent {
		if strings.HasSuffix(m.Subject, wrong) {
			wrong = "111111"
		}
	}
	// Sent at once, so the limits must count each try before checking it.
	var wg sync.WaitGroup
	for range 4 * emailWrongPerAsker {
		wg.Add(1)
		go func() {
			defer wg.Done()
			callFrom(t, url+"/api/auth/email/verify", `{"email":"ramesh@example.com","code":"`+wrong+`","client":"app"}`, stranger)
		}()
	}
	wg.Wait()
	if resp, out := callFrom(t, url+"/api/auth/email/verify", `{"email":"ramesh@example.com","code":"`+code+`","client":"app"}`, owner); resp.StatusCode != http.StatusOK {
		t.Fatalf("the owner's first code after the stranger's tries: %d %v", resp.StatusCode, out)
	}
}

func TestRightEmailCodesDoNotCountAsTries(t *testing.T) {
	s, url, _, fm := emailServer(t)
	now := time.Now()
	for range emailTriesPerClient - 1 {
		s.emailTries.takeUpTo("loopback", now, emailTriesPerClient)
	}
	for i := range 2 {
		email := fmt.Sprintf("shop%d@example.com", i)
		call(t, "POST", url+"/api/auth/email/start", `{"email":"`+email+`"}`, "", nil, "")
		if resp, out := call(t, "POST", url+"/api/auth/email/verify", `{"email":"`+email+`","code":"`+fm.code(t, email)+`","client":"app"}`, "", nil, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("right code %d with one failure left: %d %v", i+1, resp.StatusCode, out)
		}
	}
}

func TestEmailCodesStopAtTheDailyLimit(t *testing.T) {
	s, url, _, fm := emailServer(t)
	s.MailPerDay = 2
	for i := range 2 {
		if resp, out := call(t, "POST", url+"/api/auth/email/start", fmt.Sprintf(`{"email":"shop%d@example.com"}`, i), "", nil, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("code %d: %d %v", i+1, resp.StatusCode, out)
		}
	}
	if resp, out := call(t, "POST", url+"/api/auth/email/start", `{"email":"shop9@example.com"}`, "", nil, ""); resp.StatusCode != http.StatusServiceUnavailable || out["error"] != "mail_busy" {
		t.Fatalf("past the daily limit: %d %v", resp.StatusCode, out)
	}
	if fm.count() != 2 {
		t.Fatalf("%d emails sent, want 2", fm.count())
	}
}

func TestChangingTheEmailTellsTheOldOne(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	owner := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	add := func(email string) {
		t.Helper()
		call(t, "POST", url+"/api/auth/email/add", `{"email":"`+email+`"}`, owner, nil, "")
		if resp, out := call(t, "POST", url+"/api/auth/email/add/verify", `{"email":"`+email+`","code":"`+fm.code(t, email)+`"}`, owner, nil, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("add %s: %d %v", email, resp.StatusCode, out)
		}
	}
	add("ramesh@example.com")
	if msgs, err := st.Messages(context.Background(), x.a.ID, 5); err != nil || len(msgs) == 0 || !strings.Contains(msgs[len(msgs)-1].Text, "r*****@example.com") {
		t.Fatalf("the first email is not told in the shop's chat: %v (err %v)", msgs, err)
	}
	before := fm.count()
	add("suresh@example.com")
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if len(fm.sent) != before+2 {
		t.Fatalf("%d emails after the change, want the code and a notice", len(fm.sent)-before)
	}
	notice := fm.sent[len(fm.sent)-1]
	if notice.To != "ramesh@example.com" || !strings.Contains(notice.Text, "s*****@example.com") || strings.Contains(notice.Text, "suresh@") {
		t.Fatalf("the notice: to %s\n%s", notice.To, notice.Text)
	}
	for _, m := range fm.sent[:before] {
		if strings.Contains(m.Subject, "changed") {
			t.Fatalf("adding the first email sent a change notice to %s", m.To)
		}
	}
}

func TestAddingTheSameEmailAgainTellsNobody(t *testing.T) {
	_, url, st, fm := emailServer(t)
	x := twoShops(t, st)
	owner := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	for range 2 {
		call(t, "POST", url+"/api/auth/email/add", `{"email":"ramesh@example.com"}`, owner, nil, "")
		if resp, out := call(t, "POST", url+"/api/auth/email/add/verify", `{"email":"ramesh@example.com","code":"`+fm.code(t, "ramesh@example.com")+`"}`, owner, nil, ""); resp.StatusCode != http.StatusOK {
			t.Fatalf("add: %d %v", resp.StatusCode, out)
		}
	}
	if fm.count() != 2 {
		t.Fatalf("%d emails, want only the two codes", fm.count())
	}
	msgs, err := st.Messages(context.Background(), x.a.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	for _, m := range msgs {
		if strings.Contains(m.Text, "r*****@example.com") {
			told++
		}
	}
	if told != 1 {
		t.Fatalf("the chat told the owner %d times, want once", told)
	}
}
