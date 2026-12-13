package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/groq"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/voice"
)

// limitsRig is the demo shop behind a server with the built-in parser.
type limitsRig struct {
	t    *testing.T
	pool *pgxpool.Pool
	st   *store.Store
	s    *Server
	ts   *httptest.Server
	shop int64
}

func newLimitsRig(t *testing.T) *limitsRig {
	t.Helper()
	pool := dbtest.New(t)
	st := store.New(pool)
	ctx := context.Background()
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := st.DemoShop(ctx)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{Store: st, Agent: &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log}, Log: log, watchEvery: 10 * time.Millisecond}
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)
	return &limitsRig{t: t, pool: pool, st: st, s: s, ts: ts, shop: demo.ID}
}

func (r *limitsRig) do(method, path, ctype string, body io.Reader) (int, string) {
	r.t.Helper()
	req, _ := http.NewRequest(method, r.ts.URL+path, body)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// rows is a fingerprint of what a request could have written.
func (r *limitsRig) rows() string {
	r.t.Helper()
	var out string
	if err := r.pool.QueryRow(context.Background(), `
SELECT (SELECT count(*) FROM messages) || '/' || (SELECT count(*) FROM audio) || '/' || (SELECT count(*) FROM entries) || '/' ||
       (SELECT string_agg(id || ':' || lang, ',' ORDER BY id) FROM shops) || '/' || (SELECT count(*) FROM shop_members WHERE removed_at IS NULL)`).Scan(&out); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func TestOversizedJSONBodiesAreRefusedBeforeAnythingIsSaved(t *testing.T) {
	r := newLimitsRig(t)
	r.s.WA = &fakeWA{code: "ABCD-1234"}
	big := strings.Repeat("a", 1<<20)
	for _, c := range []struct{ name, path, body string }{
		{"say", fmt.Sprintf("/api/shops/%d/say", r.shop), `{"text":"Ramesh ko 10 udhaar ` + big + `"}`},
		{"lang", fmt.Sprintf("/api/shops/%d/lang", r.shop), `{"lang":"en","x":"` + big + `"}`},
		{"tts", "/api/tts", `{"text":"` + big + `"}`},
		{"pair code", "/api/whatsapp/pair-code", `{"phone":"919800000001","x":"` + big + `"}`},
	} {
		before := r.rows()
		code, body := r.do("POST", c.path, "application/json", strings.NewReader(c.body))
		if code != http.StatusRequestEntityTooLarge || !strings.Contains(body, `"too_large"`) {
			t.Errorf("%s with 1 MB: %d %.120s, want 413 too_large", c.name, code, body)
		}
		if after := r.rows(); after != before {
			t.Errorf("%s with 1 MB changed rows: %s -> %s", c.name, before, after)
		}
	}
	if code, body := r.do("POST", fmt.Sprintf("/api/shops/%d/say", r.shop), "application/json", strings.NewReader(`{"text":"Ramesh ka hisaab"}`)); code != http.StatusOK {
		t.Fatalf("a normal say: %d %s", code, body)
	}
}

// recording is a multipart body with an audio file of size bytes, sent as mime.
func recording(t *testing.T, size int, mime string) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("text", "Ramesh ko 10 udhaar")
	_ = mw.WriteField("lang", "hi-IN")
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="audio"; filename="note.webm"`)
	h.Set("Content-Type", mime)
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(bytes.Repeat([]byte{1}, size))
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

// withGroq points the server at a fake Groq and counts its calls.
func (r *limitsRig) withGroq() *atomic.Int32 {
	calls := &atomic.Int32{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	r.t.Cleanup(fake.Close)
	old := groq.BaseURL
	groq.BaseURL = fake.URL
	r.t.Cleanup(func() { groq.BaseURL = old })
	r.s.Groq = groq.New("test-key", "whisper-large-v3-turbo", "test-model")
	return calls
}

func TestAnOversizedRecordingIsRefusedNotCut(t *testing.T) {
	r := newLimitsRig(t)
	calls := r.withGroq()
	for _, route := range []string{"say", "voice"} {
		for _, size := range []int{4<<20 + 1, 20 << 20} {
			before := r.rows()
			body, ctype := recording(t, size, "audio/webm")
			code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/%s", r.shop, route), ctype, body)
			if code != http.StatusRequestEntityTooLarge {
				t.Errorf("%s with %d bytes: %d %.120s, want 413", route, size, code, out)
			}
			if after := r.rows(); after != before {
				t.Errorf("%s with %d bytes changed rows: %s -> %s", route, size, before, after)
			}
		}
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("speech to text ran %d times on refused recordings", n)
	}
	r.s.Groq = nil
	body, ctype := recording(t, 4<<20, "audio/webm")
	if code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/say", r.shop), ctype, body); code != http.StatusOK {
		t.Fatalf("a recording of exactly the limit: %d %.200s", code, out)
	}
	var size int
	if err := r.pool.QueryRow(context.Background(), `SELECT length(data) FROM audio ORDER BY id DESC LIMIT 1`).Scan(&size); err != nil || size != 4<<20 {
		t.Fatalf("kept %d bytes (%v), want all %d", size, err, 4<<20)
	}
}

func TestOnlyAudioIsStoredAndItIsServedAsAudio(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	for _, mime := range []string{"text/html", "text/html; charset=utf-8", "image/svg+xml", "application/javascript"} {
		before := r.rows()
		body, ctype := recording(t, 100, mime)
		if code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/say", r.shop), ctype, body); code != http.StatusUnsupportedMediaType {
			t.Errorf("say with a %s recording: %d %.120s, want 415", mime, code, out)
		}
		if after := r.rows(); after != before {
			t.Errorf("say with a %s recording changed rows: %s -> %s", mime, before, after)
		}
		if _, err := r.st.SaveAudio(ctx, r.shop, mime, []byte("<script>alert(1)</script>")); err == nil {
			t.Errorf("the store kept a %s recording", mime)
		}
	}
	for _, c := range []struct{ sent, kept string }{
		{"audio/webm;codecs=opus", "audio/webm"},
		{"audio/ogg; codecs=opus", "audio/ogg"},
		{"audio/mp4", "audio/mp4"},
		{"application/octet-stream", "audio/webm"},
	} {
		body, ctype := recording(t, 100, c.sent)
		if code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/say", r.shop), ctype, body); code != http.StatusOK {
			t.Fatalf("say with a %s recording: %d %.200s", c.sent, code, out)
		}
		var mime string
		if err := r.pool.QueryRow(ctx, `SELECT mime FROM audio ORDER BY id DESC LIMIT 1`).Scan(&mime); err != nil || mime != c.kept {
			t.Errorf("a %s recording was kept as %q (%v), want %s", c.sent, mime, err, c.kept)
		}
	}

	var old int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO audio (shop_id, mime, data) VALUES ($1, 'text/html', '<script>alert(1)</script>') RETURNING id`, r.shop).Scan(&old); err != nil {
		t.Fatal(err)
	}
	var good int64
	if err := r.pool.QueryRow(ctx, `SELECT max(id) FROM audio WHERE mime = 'audio/mp4'`).Scan(&good); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id        int64
		ctype, cd string
	}{{old, "application/octet-stream", "attachment"}, {good, "audio/mp4", "inline"}} {
		resp, err := http.Get(fmt.Sprintf("%s/api/shops/%d/audio/%d", r.ts.URL, r.shop, c.id))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		h := resp.Header
		if resp.StatusCode != http.StatusOK || h.Get("Content-Type") != c.ctype || h.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || !strings.HasPrefix(h.Get("Content-Disposition"), c.cd) {
			t.Errorf("audio %d served as %d %q nosniff=%q csp=%q disposition=%q, want %s, nosniff, a sandbox and %s",
				c.id, resp.StatusCode, h.Get("Content-Type"), h.Get("X-Content-Type-Options"), h.Get("Content-Security-Policy"), h.Get("Content-Disposition"), c.ctype, c.cd)
		}
	}
}

func TestEachShopHasADailyAudioQuotaAndOldRecordingsExpire(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	r.st.AudioQuota = store.AudioQuota{Day: 1000, Keep: 30 * 24 * time.Hour}
	other, err := r.st.CreateShop(ctx, "919800000072")
	if err != nil {
		t.Fatal(err)
	}
	var old int64
	if err := r.pool.QueryRow(ctx, `INSERT INTO audio (shop_id, mime, data, created_at) VALUES ($1, 'audio/ogg', 'old', now() - interval '31 days') RETURNING id`, r.shop).Scan(&old); err != nil {
		t.Fatal(err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO messages (shop_id, role, text, audio_id) VALUES ($1, 'owner', 'purana', $2)`, r.shop, old); err != nil {
		t.Fatal(err)
	}

	if _, err := r.st.SaveAudio(ctx, r.shop, "audio/ogg", make([]byte, 600)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.SaveAudio(ctx, r.shop, "audio/ogg", make([]byte, 600)); !errors.Is(err, store.ErrAudioQuota) {
		t.Fatalf("a recording past the day's quota: %v, want ErrAudioQuota", err)
	}
	if _, err := r.st.SaveAudio(ctx, other.ID, "audio/ogg", make([]byte, 600)); err != nil {
		t.Fatalf("another shop's quota was used up: %v", err)
	}
	var n int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM audio WHERE id = $1`, old).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a 31 day old recording is still kept (%d, %v)", n, err)
	}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE text = 'purana' AND audio_id IS NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the message of an expired recording: %d, %v", n, err)
	}

	// Past the quota the dashboard still writes the entry, only without the recording.
	before := r.rows()
	body, ctype := recording(t, 600, "audio/webm")
	if code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/say", r.shop), ctype, body); code != http.StatusOK {
		t.Fatalf("say past the quota: %d %.200s", code, out)
	}
	var audio int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM audio WHERE shop_id = $1`, r.shop).Scan(&audio); err != nil || audio != 1 {
		t.Fatalf("shop has %d recordings (%v) after say past its quota, want 1; rows %s -> %s", audio, err, before, r.rows())
	}

	// A voice note to be heard past the quota is not heard at all.
	calls := r.withGroq()
	before = r.rows()
	body, ctype = recording(t, 600, "audio/webm")
	if code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/voice", r.shop), ctype, body); code != http.StatusTooManyRequests || !strings.Contains(out, `"audio_quota"`) {
		t.Fatalf("voice past the quota: %d %.200s, want 429 audio_quota", code, out)
	}
	if after := r.rows(); after != before || calls.Load() != 0 {
		t.Fatalf("voice past the quota: rows %s -> %s, %d speech to text calls", before, after, calls.Load())
	}
}

func TestALongMessageIsKeptOnlyUpToTheLengthLimit(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	off, err := r.st.CreateShop(ctx, "919800000071")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.FinishOnboarding(ctx, off.ID, "Band Kirana", "", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := r.st.MakeSuspended(ctx, off.ID); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("ab ", 4000)
	for _, id := range []int64{r.shop, off.ID} {
		code, body := r.do("POST", fmt.Sprintf("/api/shops/%d/say", id), "application/json", strings.NewReader(`{"text":"`+long+`"}`))
		if code != http.StatusOK {
			t.Fatalf("shop %d: %d %.200s", id, code, body)
		}
		if len(body) > 4<<10 {
			t.Errorf("shop %d: the answer echoed %d bytes back", id, len(body))
		}
		var longest int
		if err := r.pool.QueryRow(ctx, `SELECT COALESCE(max(char_length(text)), 0) FROM messages WHERE shop_id = $1`, id).Scan(&longest); err != nil {
			t.Fatal(err)
		}
		if longest > nlu.MaxInputRunes+1 {
			t.Errorf("shop %d kept a message of %d characters, want at most %d", id, longest, nlu.MaxInputRunes+1)
		}
		var spaced int
		if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM messages WHERE shop_id = $1 AND text LIKE '%' || chr(32) || '…'`, id).Scan(&spaced); err != nil || spaced != 0 {
			t.Errorf("shop %d kept a cut message with a space before its ellipsis (%v)", id, err)
		}
	}
}

func TestHealthzSaysWhetherTheDatabaseAnswers(t *testing.T) {
	r := newLimitsRig(t)
	if code, body := r.do("GET", "/healthz", "", nil); code != http.StatusOK || body != "ok" {
		t.Fatalf("healthz with the database up: %d %q", code, body)
	}
	r.pool.Close()
	start := time.Now()
	code, body := r.do("GET", "/healthz", "", nil)
	if code != http.StatusServiceUnavailable || strings.Contains(body, "closed") {
		t.Fatalf("healthz with the database gone: %d %q, want 503 without the error", code, body)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("healthz took %v", took)
	}
}

func TestAMissingShopGets404AndNoBroadcast(t *testing.T) {
	r := newLimitsRig(t)
	st := openStream(t, r.ts)
	st.until("hello", nil)
	for _, id := range []string{"999999", "0", "-1"} {
		for _, c := range []struct{ route, ctype, body string }{
			{"lang", "application/json", `{"lang":"en"}`},
			{"say", "application/json", `{"text":"Ramesh ko 10 udhaar"}`},
			{"say", "multipart", ""},
		} {
			before := r.rows()
			body, ctype := io.Reader(strings.NewReader(c.body)), c.ctype
			if c.ctype == "multipart" {
				body, ctype = recording(t, 100, "audio/webm")
			}
			code, out := r.do("POST", "/api/shops/"+id+"/"+c.route, ctype, body)
			if code != http.StatusNotFound || !strings.Contains(out, `"no_shop"`) {
				t.Errorf("%s to shop %s (%s): %d %.120s, want 404 no_shop", c.route, id, c.ctype, code, out)
			}
			if after := r.rows(); after != before {
				t.Errorf("%s to shop %s changed rows: %s -> %s", c.route, id, before, after)
			}
		}
	}
	select {
	case m := <-st.events:
		t.Errorf("a missing shop's request was broadcast: %v", m)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestASuspendedShopKeepsNoRecordingFromTheDashboard(t *testing.T) {
	ts, pool, shopID, groqCalls := suspendedShopServer(t)
	for i := 0; i < 3; i++ {
		body, ctype := recording(t, 100, "audio/webm")
		res, err := http.Post(fmt.Sprintf("%s/api/shops/%d/say", ts.URL, shopID), ctype, body)
		if err != nil {
			t.Fatal(err)
		}
		if got, speak := reply(t, res); (i == 0 && got != offLine) || (i > 0 && got != "") || speak != "" {
			t.Fatalf("say %d with a recording: %q speaking %q, want the off line once and then silence", i, got, speak)
		}
	}
	var audio int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audio`).Scan(&audio); err != nil || audio != 0 {
		t.Fatalf("a suspended shop kept %d recordings (%v)", audio, err)
	}
	if n := groqCalls.Load(); n != 0 {
		t.Fatalf("groq was called %d times", n)
	}
}

func TestASuspendedShopsDashboardSettingsChangeNothing(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	shop, err := r.st.CreateShop(ctx, "919800000073")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.FinishOnboarding(ctx, shop.ID, "Band Kirana", "Ravi", "hi"); err != nil {
		t.Fatal(err)
	}
	owner, err := r.st.Owner(ctx, shop.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := r.st.NewJoinCode(ctx, shop.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, helper, err := r.st.Join(ctx, "919800000074", code)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.MakeSuspended(ctx, shop.ID); err != nil {
		t.Fatal(err)
	}
	before := r.rows()
	for _, c := range []struct{ method, path, body string }{
		{"POST", fmt.Sprintf("/api/shops/%d/lang", shop.ID), `{"lang":"en"}`},
		{"DELETE", fmt.Sprintf("/api/shops/%d/members/%d", shop.ID, helper.ID), ``},
	} {
		got, out := r.do(c.method, c.path, "application/json", strings.NewReader(c.body))
		if got != http.StatusForbidden || !strings.Contains(out, `"suspended"`) {
			t.Errorf("%s %s on a suspended shop: %d %.120s, want 403 suspended", c.method, c.path, got, out)
		}
	}
	if after := r.rows(); after != before {
		t.Errorf("a suspended shop's dashboard changed rows: %s -> %s", before, after)
	}
}

func TestOpenModeShowsNoFullPhoneNumbers(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	const demoPhone, otherPhone = "919811110001", "919822220002"
	if err := r.st.AttachPhone(ctx, r.shop, demoPhone); err != nil {
		t.Fatal(err)
	}
	other, err := r.st.CreateShop(ctx, otherPhone)
	if err != nil {
		t.Fatal(err)
	}
	web, err := r.st.CreateShop(ctx, "web-abc123")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/shops"},
		{"GET", fmt.Sprintf("/api/shops/%d/state", r.shop)},
		{"GET", fmt.Sprintf("/api/shops/%d/state", other.ID)},
		{"POST", fmt.Sprintf("/api/shops/%d/reset", r.shop)},
	} {
		code, body := r.do(c.method, c.path, "", nil)
		if code != http.StatusOK {
			t.Fatalf("%s %s: %d %.200s", c.method, c.path, code, body)
		}
		for _, full := range []string{demoPhone, otherPhone, "web-abc123"} {
			if strings.Contains(body, full) {
				t.Errorf("%s %s shows %s", c.method, c.path, full)
			}
		}
	}
	var list []store.Shop
	code, body := r.do("GET", "/api/shops", "", nil)
	if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil {
		t.Fatalf("shops: %d %s", code, body)
	}
	for _, s := range list {
		switch s.ID {
		case other.ID:
			if s.Phone != store.MaskPhone(otherPhone) {
				t.Errorf("a WhatsApp shop's number shows as %q, want it masked", s.Phone)
			}
		case web.ID:
			if s.Phone != "" {
				t.Errorf("a web shop's number shows as %q, want none", s.Phone)
			}
		}
	}
}

func TestAdminJSONCarriesThePageHeadersHeadIsAReadAndMissingShopsAreAudited(t *testing.T) {
	r := newAdminRig(t, testPassword, true)
	headers := func(what string, got adminReply) {
		t.Helper()
		if got.header.Get("X-Frame-Options") != "DENY" || got.header.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.Contains(got.header.Get("Content-Security-Policy"), "frame-ancestors 'none'") || got.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: headers %v, want the admin page's", what, got.header)
		}
	}
	headers("signed out", r.do("GET", "/api/admin/shops", "", nil))
	if got := r.do("HEAD", "/api/admin/session", "", nil); got.status != http.StatusUnauthorized {
		t.Errorf("HEAD signed out: %d, want 401", got.status)
	}
	headers("login", r.do("POST", "/api/admin/login", `{"password":"`+testPassword+`"}`, nil))
	r.login()
	headers("signed in", r.do("GET", "/api/admin/session", "", nil))
	if got := r.do("HEAD", "/api/admin/session", "", nil); got.status != http.StatusOK {
		t.Errorf("HEAD signed in: %d, want 200", got.status)
	}
	if got := r.do("POST", "/api/admin/shops/999999/paid", "", nil); got.status != http.StatusNotFound {
		t.Fatalf("paid for a missing shop: %d %s", got.status, got.raw)
	}
	var found bool
	for _, e := range r.audit() {
		if e.Action == "mark_paid" && e.ShopID != nil && *e.ShopID == 999999 && strings.Contains(string(e.Detail), "refused: not found") {
			found = true
		}
	}
	if !found {
		t.Errorf("an action on a missing shop left no audit line: %+v", r.audit())
	}
}

func TestSpokenTextIsCapped(t *testing.T) {
	s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), TTS: voice.NewElevenLabs("test-key", "test-voice", voice.DefaultOptions())}
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)
	long := strings.Repeat("ा", 2001)
	status, body := postJSON(t, ts.URL+"/api/tts", `{"text":"`+long+`"}`)
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("2001 characters to speak: %d %v, want 413", status, body)
	}
}

// openFrom opens a live stream as the client at addr, behind a trusted proxy on loopback, and
// returns its status and a function that closes it.
func openFrom(t *testing.T, ts *httptest.Server, addr string) (int, string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	req.Header.Set("X-Forwarded-For", addr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	var body string
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		body = string(b)
	}
	t.Cleanup(cancel)
	return resp.StatusCode, body, func() { cancel(); resp.Body.Close() }
}

func TestLiveStreamsAreCappedPerClientAndInAll(t *testing.T) {
	s, ts := newTestServer(t, nil)
	s.TrustProxy, _ = ParseTrustProxy("loopback")
	s.maxStreams, s.maxClientStreams = 4, 2
	var closers []func()
	open := func(addr string) {
		t.Helper()
		code, body, end := openFrom(t, ts, addr)
		if code != http.StatusOK {
			t.Fatalf("stream from %s: %d %s", addr, code, body)
		}
		closers = append(closers, end)
	}
	for _, addr := range []string{"198.51.100.1", "198.51.100.1", "198.51.100.2"} {
		open(addr)
	}
	if code, body, _ := openFrom(t, ts, "198.51.100.1"); code != http.StatusTooManyRequests || !strings.Contains(body, "too_many_streams") {
		t.Fatalf("a third stream from one client, with room in all: %d %s, want 429 too_many_streams", code, body)
	}
	open("198.51.100.3")
	if code, body, _ := openFrom(t, ts, "198.51.100.4"); code != http.StatusTooManyRequests || !strings.Contains(body, "too_many_streams") {
		t.Fatalf("a fifth stream in all: %d %s, want 429 too_many_streams", code, body)
	}
	closers[0]()
	waitUntil(t, "a closed stream to free its place", func() bool {
		code, _, end := openFrom(t, ts, "198.51.100.1")
		end()
		return code == http.StatusOK
	})
}

func TestADatabaseOutageIs503AndNoErrorTextLeaks(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://postgres:pg@127.0.0.1:1/postgres?sslmode=disable&connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.New(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{Store: st, Agent: &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log}, Log: log}
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/shops/1/state", ""},
		{"POST", "/api/shops/1/say", `{"text":"Ramesh ka hisaab"}`},
		{"GET", "/api/shops/1/members", ""},
		{"POST", "/api/shops/1/lang", `{"lang":"en"}`},
		{"GET", "/api/shops", ""},
		{"POST", "/api/shops", ""},
	} {
		req, _ := http.NewRequest(c.method, ts.URL+c.path, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(b), `"unavailable"`) {
			t.Errorf("%s %s with the database down: %d %s, want 503 unavailable", c.method, c.path, resp.StatusCode, b)
		}
		for _, leak := range []string{"127.0.0.1", "connect", "dial", "postgres"} {
			if strings.Contains(string(b), leak) {
				t.Errorf("%s %s told the client %q: %s", c.method, c.path, leak, b)
			}
		}
	}
}

func TestAnInternalErrorIsNotShownToTheClient(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	var database string
	if err := r.pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	app, _ := db.Roles(database)
	if _, err := r.pool.Exec(ctx, `REVOKE SELECT ON messages FROM `+app); err != nil {
		t.Fatal(err)
	}
	code, body := r.do("GET", fmt.Sprintf("/api/shops/%d/state", r.shop), "", nil)
	if code != http.StatusInternalServerError || strings.Contains(body, "permission") || strings.Contains(body, "messages") {
		t.Fatalf("state with a broken grant: %d %s, want 500 without the database's words", code, body)
	}
}

func TestExpiringRecordingsIsCheapAndNeverStopsASave(t *testing.T) {
	r := newLimitsRig(t)
	ctx := context.Background()
	for _, table := range []string{"messages", "entries"} {
		var n int
		if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE tablename = $1 AND indexdef LIKE '%(audio_id)%'`, table).Scan(&n); err != nil || n == 0 {
			t.Errorf("%s has no index on audio_id (%v): expiring a recording scans the whole table", table, err)
		}
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO audio (shop_id, mime, data, created_at) SELECT $1, 'audio/ogg', 'old', now() - interval '40 days' FROM generate_series(1, 3)`, r.shop); err != nil {
		t.Fatal(err)
	}
	var database string
	if err := r.pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	app, _ := db.Roles(database)
	if _, err := r.pool.Exec(ctx, `REVOKE DELETE ON audio FROM `+app); err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.SaveAudio(ctx, r.shop, "audio/ogg", []byte("new")); err != nil {
		t.Fatalf("a save whose expiry failed: %v, want the recording kept", err)
	}
}

func TestASpeechToTextFailureShowsNoUpstreamText(t *testing.T) {
	r := newLimitsRig(t)
	r.withGroq()
	body, ctype := recording(t, 100, "audio/webm")
	code, out := r.do("POST", fmt.Sprintf("/api/shops/%d/voice", r.shop), ctype, body)
	if code != http.StatusBadGateway || !strings.Contains(out, `"stt_failed"`) || strings.Contains(out, "should not be called") {
		t.Fatalf("voice with speech to text failing: %d %s, want 502 stt_failed without Groq's words", code, out)
	}
}

func TestLockAndStatementTimeoutsCountAsTheDatabaseBeingBusy(t *testing.T) {
	for _, code := range []string{"55P03", "57014", "57P01", "08006", "53300"} {
		if !dbDown(&pgconn.PgError{Code: code}) {
			t.Errorf("SQLSTATE %s is not answered as 503", code)
		}
	}
	if dbDown(&pgconn.PgError{Code: "42501"}) {
		t.Error("a permission error is answered as 503")
	}
}
