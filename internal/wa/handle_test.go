package wa

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestAMessageIsMarkedReadOnlyOnceHandledAndAnswered(t *testing.T) {
	var steps []string
	c := newClient(slog.New(slog.NewTextHandler(io.Discard, nil)), func(context.Context, Incoming) (*Outgoing, error) {
		steps = append(steps, "handled")
		return nil, errors.New("down")
	}, nil)
	c.retryWaits = nil
	c.OnFail = func(error) string { return "try again" }
	c.answer(context.Background(), Incoming{Text: "Ramesh ne 500 diye"}, func(out *Outgoing) {
		steps = append(steps, "replied "+out.Text)
	}, func() { steps = append(steps, "read") })
	if fmt.Sprint(steps) != "[handled replied try again read]" {
		t.Fatalf("steps %v", steps)
	}
}

func TestAFailedMessageIsTriedAgainOrAnswered(t *testing.T) {
	calls := 0
	fails := 0
	c := newClient(slog.New(slog.NewTextHandler(io.Discard, nil)), func(context.Context, Incoming) (*Outgoing, error) {
		calls++
		if calls <= fails {
			return nil, fmt.Errorf("%w: connection refused", ErrTryAgain)
		}
		return &Outgoing{Text: "likh diya"}, nil
	}, nil)
	c.retryWaits = []time.Duration{0, 0, 0}
	c.OnFail = func(err error) string {
		if errors.Is(err, ErrTryAgain) {
			return "nothing saved"
		}
		return "check status"
	}
	ctx := context.Background()

	fails = 2
	if out := c.handle(ctx, Incoming{Text: "Ramesh ne 500 diye"}); out == nil || out.Text != "likh diya" || calls != 3 {
		t.Fatalf("after two failures that saved nothing: %+v after %d calls", out, calls)
	}
	calls, fails = 0, 10
	if out := c.handle(ctx, Incoming{Text: "Ramesh ne 500 diye"}); out == nil || out.Text != "nothing saved" || calls != 4 {
		t.Fatalf("a message that keeps failing: %+v after %d calls", out, calls)
	}

	calls = 0
	c.handler = func(context.Context, Incoming) (*Outgoing, error) {
		calls++
		return nil, errors.New("reply not kept")
	}
	if out := c.handle(ctx, Incoming{Text: "Ramesh ne 500 diye"}); out == nil || out.Text != "check status" || calls != 1 {
		t.Fatalf("a failure after saving was tried again or not answered: %+v after %d calls", out, calls)
	}
}
