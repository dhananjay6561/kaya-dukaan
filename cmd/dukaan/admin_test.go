package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/agent"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
	"github.com/dhananjay6561/kaya-dukaan/internal/wa"
	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

// TestAFirstWhatsAppVoiceNoteShowsTheShopToTheAdmin uses a voice note with no GROQ_API_KEY, which is
// answered before the agent runs, so only the notify after the shop is created can show it.
func TestAFirstWhatsAppVoiceNoteShowsTheShopToTheAdmin(t *testing.T) {
	pool := dbtest.New(t)
	st := store.New(pool)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ag := &agent.Agent{Store: st, Fallback: nlu.Rules{}, Log: log}
	srv := &web.Server{Store: st, Agent: ag, Log: log, AdminPassword: "pw"}
	ag.OnChange = srv.Notify
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/admin/login", strings.NewReader(`{"password":"pw"}`))
	req.Header.Set("Origin", ts.URL)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/admin/events", nil)
	for _, c := range res.Cookies() {
		req.AddCookie(c)
	}
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("admin events: %d", stream.StatusCode)
	}
	events := make(chan map[string]any, 16)
	go func() {
		sc := bufio.NewScanner(stream.Body)
		for sc.Scan() {
			var m map[string]any
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok && json.Unmarshal([]byte(data), &m) == nil {
				events <- m
			}
		}
	}()
	if m := <-events; m["type"] != "hello" {
		t.Fatalf("first admin event %v", m)
	}

	out, err := handleWhatsApp(ctx, srv, ag, st, "", wa.Incoming{Phone: "919811112222", Audio: []byte("OggS fake voice note"), AudioMime: "audio/ogg"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || !strings.Contains(out.Text, "GROQ_API_KEY") {
		t.Fatalf("reply %+v, want the no-key answer given before the agent runs", out)
	}
	for {
		select {
		case m := <-events:
			if shop, ok := m["shop"].(map[string]any); ok && m["type"] == "admin_shop" && shop["phone"] == "919811112222" {
				return
			}
		case <-ctx.Done():
			t.Fatal("the new WhatsApp shop never reached the admin page")
		}
	}
}
