package web

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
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
	}
}
