package wa

import (
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestOneChatRunsInOrder(t *testing.T) {
	q := newChatQueue(50 * time.Millisecond)
	var mu sync.Mutex
	var got []int
	var wg sync.WaitGroup
	for i := 0; i < maxWaiting; i++ {
		wg.Add(1)
		n := i
		q.Push("chat-a", func() {
			defer wg.Done()
			if n%7 == 0 {
				time.Sleep(time.Millisecond)
			}
			mu.Lock()
			got = append(got, n)
			mu.Unlock()
		})
	}
	wg.Wait()
	for i, n := range got {
		if n != i {
			t.Fatalf("job %d ran at position %d: order broken", n, i)
		}
	}
}

func TestOneChatNeverRunsTwoAtOnce(t *testing.T) {
	q := newChatQueue(50 * time.Millisecond)
	var running, worst int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		q.Push("chat-a", func() {
			defer wg.Done()
			now := atomic.AddInt32(&running, 1)
			for {
				w := atomic.LoadInt32(&worst)
				if now <= w || atomic.CompareAndSwapInt32(&worst, w, now) {
					break
				}
			}
			time.Sleep(200 * time.Microsecond)
			atomic.AddInt32(&running, -1)
		})
	}
	wg.Wait()
	if worst != 1 {
		t.Fatalf("%d jobs for one chat ran at the same time", worst)
	}
}

func TestDifferentChatsRunInParallel(t *testing.T) {
	q := newChatQueue(50 * time.Millisecond)
	release := make(chan struct{})
	started := make(chan string, 2)
	q.Push("chat-a", func() { started <- "a"; <-release })
	q.Push("chat-b", func() { started <- "b"; <-release })
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("a slow chat blocked another chat")
		}
	}
	close(release)
}

func TestIdleWorkersLeaveAndComeBack(t *testing.T) {
	q := newChatQueue(20 * time.Millisecond)
	done := make(chan struct{})
	q.Push("chat-a", func() { close(done) })
	<-done
	deadline := time.Now().Add(time.Second)
	for q.size() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("idle worker never left")
		}
		time.Sleep(5 * time.Millisecond)
	}
	again := make(chan struct{})
	q.Push("chat-a", func() { close(again) })
	select {
	case <-again:
	case <-time.After(time.Second):
		t.Fatal("a job after the worker left was lost")
	}
}

func TestNoJobLostWhileWorkersComeAndGo(t *testing.T) {
	q := newChatQueue(time.Millisecond)
	var ran int64
	var wg sync.WaitGroup
	for i := 0; i < 300; i++ {
		wg.Add(1)
		q.Push("chat-a", func() { atomic.AddInt64(&ran, 1); wg.Done() })
		if i%10 == 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
	finished := make(chan struct{})
	go func() { wg.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatalf("only %d of 300 jobs ran", atomic.LoadInt64(&ran))
	}
}

func TestAWaitingWorkerWakesForTheNextMessage(t *testing.T) {
	q := newChatQueue(time.Minute)
	first := make(chan struct{})
	q.Push("chat-a", func() { close(first) })
	<-first
	time.Sleep(20 * time.Millisecond)
	second := make(chan struct{})
	q.Push("chat-a", func() { close(second) })
	select {
	case <-second:
	case <-time.After(time.Second):
		t.Fatal("the next message waited for the idle timer instead of running at once")
	}
}

func TestAFloodIsToldOnceAndANewFloodAgain(t *testing.T) {
	q := newChatQueue(time.Minute)
	release, running := make(chan struct{}), make(chan struct{})
	q.Push("chat-a", func() { close(running); <-release })
	<-running
	for i := 0; i < maxWaiting; i++ {
		q.Push("chat-a", func() {})
	}
	firsts := 0
	for i := 0; i < 10; i++ {
		if q.Push("chat-a", func() {}) == 1 {
			firsts++
		}
	}
	if firsts != 1 {
		t.Fatalf("one flood was told %d times", firsts)
	}
	close(release)
	waitFor(t, "the chat to catch up", func() bool {
		q.mu.Lock()
		defer q.mu.Unlock()
		w := q.workers["chat-a"]
		return w == nil || len(w.jobs) == 0
	})
	block := make(chan struct{})
	defer close(block)
	started := make(chan struct{})
	q.Push("chat-a", func() { close(started); <-block })
	<-started
	for i := 0; i < maxWaiting; i++ {
		q.Push("chat-a", func() {})
	}
	if n := q.Push("chat-a", func() {}); n != 1 {
		t.Fatalf("a second flood after catching up was not told (drop %d)", n)
	}
}

func TestAFloodNamesTheChatMasked(t *testing.T) {
	var logs logLines
	_, c := newRig(t)
	c.log = slog.New(slog.NewTextHandler(&logs, nil))
	c.floodWarn(types.JID{User: "919812345678", Server: types.DefaultUserServer})
	out := logs.String()
	if !strings.Contains(out, "chat=98xxxx78") || strings.Contains(out, "919812345678") {
		t.Fatalf("flood warning %q should name the chat masked", out)
	}
}

func TestABusyChatNeverMakesPushWait(t *testing.T) {
	q := newChatQueue(time.Minute)
	release := make(chan struct{})
	defer close(release)
	pushed := make(chan struct{})
	go func() {
		q.Push("chat-a", func() { <-release })
		for i := 0; i < maxWaiting+50; i++ {
			q.Push("chat-a", func() {})
		}
		close(pushed)
	}()
	select {
	case <-pushed:
	case <-time.After(time.Second):
		t.Fatal("Push waited on a busy chat; WhatsApp's event loop would stall for every chat")
	}
}

func TestAFloodingChatIsCappedAndOthersStillRun(t *testing.T) {
	q := newChatQueue(time.Minute)
	release := make(chan struct{})
	started := make(chan struct{})
	q.Push("chat-a", func() { close(started); <-release })
	<-started
	accepted := 0
	for i := 0; i < maxWaiting+20; i++ {
		if q.Push("chat-a", func() {}) == 0 {
			accepted++
		}
	}
	if accepted != maxWaiting {
		t.Fatalf("%d messages waiting for one chat, want the cap of %d", accepted, maxWaiting)
	}
	other := make(chan struct{})
	if q.Push("chat-b", func() { close(other) }) != 0 {
		t.Fatal("another chat was refused")
	}
	select {
	case <-other:
	case <-time.After(time.Second):
		t.Fatal("a flooding chat held up another chat")
	}
	close(release)
}
