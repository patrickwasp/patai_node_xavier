// Package kept holds answers that are slow to get, so a page never waits on the scripts behind them: the console's
// rootd reads (rootd.Kept) and anything else read often and changed rarely.
//
// A Value is one such answer. Its last good answer is served at once while it's fresh, and while it's merely old it's
// still served and asked for again in the background. Only one ask runs at a time, however many are asking, and an ask
// started before a Forget can't put back what the Forget took away. Each new answer that differs from the last gets
// the next version, and Changed hears of it.
package kept

import (
	"context"
	"sync"
	"time"
)

// Snapshot is a Value's last answer.
type Snapshot[T any] struct {
	Value     T
	UpdatedAt time.Time
	Err       error  // the last ask's failure, when there's no answer to serve
	Version   uint64 // one more each time the answer changes
}

// Value is an answer kept in memory.
type Value[T any] struct {
	// Fetch asks for the answer. It's given its own context, so one asker going away doesn't stop it for the others.
	Fetch func(ctx context.Context) (T, error)
	// Same says whether two answers are the same, so only a real change counts as one. Nil counts every answer new.
	Same func(a, b T) bool
	// Fresh is how long an answer is served without asking again; MaxAge how long it's served at all.
	Fresh, MaxAge time.Duration
	// Timeout bounds each ask. Zero is a minute.
	Timeout time.Duration
	// Changed hears of each new version, outside the lock.
	Changed func(Snapshot[T])

	mu      sync.Mutex
	snap    *Snapshot[T] // nil until the first answer, and after a Forget
	last    *Snapshot[T] // what a Forget dropped, so an answer that's the same after all isn't a change
	version uint64
	gen     uint64 // one more each Forget: an ask from an earlier one is thrown away
	flight  *flight[T]
}

type flight[T any] struct {
	done chan struct{}
	gen  uint64
	val  T
	err  error
}

// Get is the answer: a fresh one at once, an old one at once with an ask in the background, or, with none to serve,
// the answer of an ask, waited for.
func (v *Value[T]) Get(ctx context.Context) (T, error) {
	v.mu.Lock()
	if s := v.snap; s != nil && s.Err == nil {
		age := time.Since(s.UpdatedAt)
		if age < v.Fresh {
			v.mu.Unlock()
			return s.Value, nil
		}
		if v.MaxAge == 0 || age < v.MaxAge {
			v.startLocked()
			v.mu.Unlock()
			return s.Value, nil
		}
	}
	f := v.startLocked()
	v.mu.Unlock()
	return v.wait(ctx, f)
}

// Refresh asks again and waits for that answer, or the one already being asked for.
func (v *Value[T]) Refresh(ctx context.Context) (T, error) {
	v.mu.Lock()
	f := v.startLocked()
	v.mu.Unlock()
	return v.wait(ctx, f)
}

// Kick asks again in the background, unless an ask is already running.
func (v *Value[T]) Kick() {
	v.mu.Lock()
	v.startLocked()
	v.mu.Unlock()
}

// Forget drops the answer: the next Get waits for a new one, and an ask already running can't bring it back.
func (v *Value[T]) Forget() {
	v.mu.Lock()
	if v.snap != nil && v.snap.Err == nil {
		v.last = v.snap
	}
	v.snap = nil
	v.gen++
	v.flight = nil
	v.mu.Unlock()
}

// Stale keeps the answer to serve, but asks for a new one at the next Get.
func (v *Value[T]) Stale() {
	v.mu.Lock()
	if v.snap != nil {
		s := *v.snap
		s.UpdatedAt = s.UpdatedAt.Add(-v.Fresh)
		v.snap = &s
	}
	v.mu.Unlock()
}

// Peek is the last answer without asking, nil if there's none.
func (v *Value[T]) Peek() *Snapshot[T] {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.snap
}

// startLocked is the ask now running, starting one if none is.
func (v *Value[T]) startLocked() *flight[T] {
	if v.flight != nil {
		return v.flight
	}
	f := &flight[T]{done: make(chan struct{}), gen: v.gen}
	v.flight = f
	go v.run(f)
	return f
}

func (v *Value[T]) run(f *flight[T]) {
	timeout := v.Timeout
	if timeout == 0 {
		timeout = time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	val, err := v.Fetch(ctx)
	cancel()
	f.val, f.err = val, err

	v.mu.Lock()
	if v.flight == f {
		v.flight = nil
	}
	var changed *Snapshot[T]
	if f.gen == v.gen {
		switch {
		case err != nil && v.snap != nil && v.snap.Err == nil:
			// A failed ask leaves the last good answer to serve until it's too old.
		case err != nil:
			v.snap = &Snapshot[T]{UpdatedAt: time.Now(), Err: err, Version: v.version}
		default:
			before := v.snap
			if before == nil || before.Err != nil {
				before = v.last
			}
			v.last = nil
			if before == nil || v.Same == nil || !v.Same(before.Value, val) {
				v.version++
				changed = &Snapshot[T]{Value: val, UpdatedAt: time.Now(), Version: v.version}
				v.snap = changed
			} else {
				v.snap = &Snapshot[T]{Value: val, UpdatedAt: time.Now(), Version: v.version}
			}
		}
	}
	v.mu.Unlock()
	close(f.done)
	if changed != nil && v.Changed != nil {
		v.Changed(*changed)
	}
}

func (v *Value[T]) wait(ctx context.Context, f *flight[T]) (T, error) {
	select {
	case <-f.done:
		return f.val, f.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// Every kicks each of kicks every interval while watched says so, until ctx ends.
func Every(ctx context.Context, interval time.Duration, watched func() bool, kicks ...func()) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if watched == nil || watched() {
				for _, kick := range kicks {
					kick()
				}
			}
		}
	}
}
