package wa

import (
	"sync"
	"time"
)

// maxWaiting is how many messages one chat may have waiting; more than that is a flood and the
// extra ones are dropped, so one chat cannot hold the others up.
const maxWaiting = 100

// chatQueue runs each chat's jobs one at a time, in arrival order, while different chats run in
// parallel. Push never waits, because it runs on WhatsApp's event loop. A chat's worker goes away
// after it has been idle, and comes back with the next job.
type chatQueue struct {
	idle time.Duration

	mu      sync.Mutex
	workers map[string]*worker
}

type worker struct {
	jobs    []func()
	wake    chan struct{}
	dropped int
}

func newChatQueue(idle time.Duration) *chatQueue {
	return &chatQueue{idle: idle, workers: map[string]*worker{}}
}

// Push queues job for the chat and returns 0. When the chat already has maxWaiting waiting, job is
// dropped and Push returns how many this flood has dropped so far, so the first drop can be told.
func (q *chatQueue) Push(key string, job func()) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	w := q.workers[key]
	if w == nil {
		w = &worker{wake: make(chan struct{}, 1)}
		q.workers[key] = w
		go q.run(key, w)
	}
	if len(w.jobs) >= maxWaiting {
		w.dropped++
		return w.dropped
	}
	w.dropped = 0
	w.jobs = append(w.jobs, job)
	select {
	case w.wake <- struct{}{}:
	default:
	}
	return 0
}

func (q *chatQueue) run(key string, w *worker) {
	idle := time.NewTimer(q.idle)
	defer idle.Stop()
	for {
		q.mu.Lock()
		if len(w.jobs) > 0 {
			job := w.jobs[0]
			w.jobs[0] = nil
			w.jobs = w.jobs[1:]
			q.mu.Unlock()
			job()
			continue
		}
		q.mu.Unlock()
		idle.Reset(q.idle)
		select {
		case <-w.wake:
		case <-idle.C:
			q.mu.Lock()
			if len(w.jobs) == 0 {
				delete(q.workers, key)
				q.mu.Unlock()
				return
			}
			q.mu.Unlock()
		}
	}
}

func (q *chatQueue) size() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.workers)
}
