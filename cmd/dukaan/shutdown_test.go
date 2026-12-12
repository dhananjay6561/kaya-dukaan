package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/groq"
	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
)

func TestARestartLetsAMessageFinishWhileGroqHangs(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	asked, stop := make(chan struct{}, 8), make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		asked <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	old := groq.BaseURL
	groq.BaseURL = hung.URL
	t.Cleanup(func() { groq.BaseURL = old; close(stop); hung.Close() })
	h.srv.Groq = groq.New("test-key", "whisper-large-v3-turbo", "big", "small")
	h.ag.Parser = nlu.LLM{Client: h.srv.Groq}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, httpServer(h.srv), ln, shutdownGrace) }()

	type answer struct {
		code int
		body string
		err  error
	}
	got := make(chan answer, 1)
	go func() {
		resp, err := http.Post(fmt.Sprintf("http://%s/api/shops/%d/say", ln.Addr(), shop), "application/json",
			strings.NewReader(`{"text":"Ramesh ne 200 udhaar liya"}`))
		if err != nil {
			got <- answer{err: err}
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		got <- answer{code: resp.StatusCode, body: string(body)}
	}()
	<-asked
	cancel()
	a := <-got
	if a.err != nil || a.code != http.StatusOK || !strings.Contains(a.body, "Ramesh") {
		t.Fatalf("a message in flight at shutdown, with Groq hung: %d %q (%v)", a.code, a.body, a.err)
	}
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
	var kaya int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM messages WHERE shop_id = $1 AND role = 'kaya' AND text LIKE '%Ramesh%'`, shop).Scan(&kaya); err != nil || kaya == 0 {
		t.Fatalf("Kaya's answer was not kept: %d (%v)", kaya, err)
	}
}
