package wa

import (
	"sync"
	"time"
)

// chatQueue runs each chat's jobs one at a time, in arrival order, while different chats run in
// parallel. A chat's worker goes away after it has been idle, and comes back with the next job.
type chatQueue struct {
	idle time.Duration

	mu      sync.Mutex
	workers map[string]*worker
}

type worker struct {
	jobs    chan func()
	pending int
}

func newChatQueue(idle time.Duration) *chatQueue {
	return &chatQueue{idle: idle, workers: map[string]*worker{}}
}

func (q *chatQueue) Push(key string, job func()) {
	q.mu.Lock()
	w := q.workers[key]
	if w == nil {
		w = &worker{jobs: make(chan func(), 64)}
		q.workers[key] = w
		go q.run(key, w)
	}
	w.pending++
	q.mu.Unlock()
	w.jobs <- job
}

func (q *chatQueue) run(key string, w *worker) {
	timer := time.NewTimer(q.idle)
	defer timer.Stop()
	for {
		select {
		case job := <-w.jobs:
			job()
			q.mu.Lock()
			w.pending--
			q.mu.Unlock()
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(q.idle)
		case <-timer.C:
			q.mu.Lock()
			if w.pending == 0 {
				delete(q.workers, key)
				q.mu.Unlock()
				return
			}
			q.mu.Unlock()
			timer.Reset(q.idle)
		}
	}
}

func (q *chatQueue) size() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.workers)
}
