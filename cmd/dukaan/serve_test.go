package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/web"
)

func TestAnOpenLiveStreamDoesNotHoldShutdown(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	srv := &web.Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	go func() { done <- serve(ctx, httpServer(srv), ln, 10*time.Second) }()
	resp, err := http.Get("http://" + ln.Addr().String() + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
		t.Fatalf("the stream never opened: %v", err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an open dashboard held shutdown for the whole grace period")
	}
}

func startServe(t *testing.T, h http.HandlerFunc, grace time.Duration) (string, context.CancelFunc, chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, &http.Server{Handler: h}, ln, grace) }()
	return "http://" + ln.Addr().String(), cancel, done
}

func TestShutdownWaitsForARunningRequest(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	url, cancel, done := startServe(t, func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusAccepted)
	}, 5*time.Second)
	got := make(chan int, 1)
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			got <- 0
			return
		}
		resp.Body.Close()
		got <- resp.StatusCode
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		t.Fatalf("serve returned (%v) while a request was still running; the process would exit under it", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	if code := <-got; code != http.StatusAccepted {
		t.Fatalf("the running request got %d, want it to finish with 202", code)
	}
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
}

func TestShutdownCutsARequestThatOutlivesTheGrace(t *testing.T) {
	started, cut := make(chan struct{}), make(chan struct{})
	url, cancel, done := startServe(t, func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(cut)
	}, 100*time.Millisecond)
	go func() {
		if resp, err := http.Get(url); err == nil {
			resp.Body.Close()
		}
	}()
	<-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("serve: %v, want the grace period to run out", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("an open request held shutdown past the grace period")
	}
	select {
	case <-cut:
	case <-time.After(time.Second):
		t.Fatal("the request still open after the grace period was left running")
	}
}
