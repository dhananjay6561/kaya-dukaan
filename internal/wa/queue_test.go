package wa

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
