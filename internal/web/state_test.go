package web

import (
	"io"
	"log/slog"
	"testing"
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
