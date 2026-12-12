package web

import (
	"net/netip"
	"sync"
	"time"
)

const (
	freeLoginFails  = 5
	maxLoginDelay   = time.Minute
	forgetLoginFail = 15 * time.Minute
	maxLoginKeys    = 10000
	failAuditsPerHr = 50
)

// loginLimiter slows down wrong admin passwords per client: the first few are free, then each try
// must wait a delay that doubles up to a minute. A right password after the wait still works. It has
// its own lock, so a burst of logins never holds up live updates.
type loginLimiter struct {
	mu      sync.Mutex
	keys    map[string]*loginFails
	pruned  time.Time
	audits  int
	auditAt time.Time
}

type loginFails struct {
	n    int
	last time.Time
}

func loginDelay(n int) time.Duration {
	if n < freeLoginFails {
		return 0
	}
	if n-freeLoginFails >= 6 {
		return maxLoginDelay
	}
	return min(time.Second<<(n-freeLoginFails), maxLoginDelay)
}

// loginKey groups addresses one person controls: an IPv6 /64, every loopback address as one, and
// IPv4 as itself.
func loginKey(addr netip.Addr) string {
	addr = addr.Unmap()
	switch {
	case !addr.IsValid():
		return "unknown"
	case addr.IsLoopback():
		return "loopback"
	case addr.Is6():
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}

// take checks and records a login attempt in one step. It returns how long to wait when the attempt
// is refused, and otherwise the attempt's number, which counts as a failure until done clears it.
func (l *loginLimiter) take(key string, now time.Time) (wait time.Duration, n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.keys == nil {
		l.keys = map[string]*loginFails{}
	}
	if now.Sub(l.pruned) > time.Minute || len(l.keys) >= maxLoginKeys {
		for k, f := range l.keys {
			if now.Sub(f.last) > forgetLoginFail {
				delete(l.keys, k)
			}
		}
		l.pruned = now
	}
	f := l.keys[key]
	if f != nil && now.Sub(f.last) > forgetLoginFail {
		f = nil
	}
	if f == nil {
		if len(l.keys) >= maxLoginKeys {
			key = "overflow"
			f = l.keys[key]
		}
		if f == nil {
			f = &loginFails{}
			l.keys[key] = f
		}
	}
	if d := loginDelay(f.n); d > 0 && now.Sub(f.last) < d {
		return d - now.Sub(f.last), 0
	}
	f.n++
	f.last = now
	return 0, f.n
}

// done clears a key after the right password. take always leaves the key tracked unless it was sent
// to the shared overflow bucket, so an untracked key clears that bucket instead.
func (l *loginLimiter) done(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.keys[key]; !ok {
		key = "overflow"
	}
	delete(l.keys, key)
}

// auditFail reports whether failure number n from one key gets its own audit line: the first few,
// then every tenth, and never more than failAuditsPerHr an hour in all.
func (l *loginLimiter) auditFail(n int, now time.Time) bool {
	if n > freeLoginFails && n%10 != 0 {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.auditAt) > time.Hour {
		l.audits, l.auditAt = 0, now
	}
	if l.audits >= failAuditsPerHr {
		return false
	}
	l.audits++
	return true
}
