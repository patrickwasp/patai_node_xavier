package auth

import (
	"sync"
	"time"
)

// Throttle slows guessing: a few free attempts, then a delay that doubles up to 15 minutes.
type Throttle struct {
	mu   sync.Mutex
	seen map[string]*attempts
}

type attempts struct {
	fails int
	until time.Time
}

const (
	freeAttempts = 5
	baseDelay    = 5 * time.Second
	maxDelay     = 15 * time.Minute
	maxTracked   = 4096
)

func NewThrottle() *Throttle { return &Throttle{seen: map[string]*attempts{}} }

func (t *Throttle) Allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	a := t.seen[key]
	return a == nil || time.Now().After(a.until)
}

func (t *Throttle) Fail(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.seen) >= maxTracked {
		t.seen = map[string]*attempts{}
	}
	a := t.seen[key]
	if a == nil {
		a = &attempts{}
		t.seen[key] = a
	}
	a.fails++
	if a.fails >= freeAttempts {
		delay := baseDelay << (a.fails - freeAttempts)
		if delay > maxDelay || delay <= 0 {
			delay = maxDelay
		}
		a.until = time.Now().Add(delay)
	}
}

func (t *Throttle) Reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.seen, key)
}
