package kept

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// slow is a Value whose asks take a while and count themselves.
func slow(asks *atomic.Int32, answer func(n int32) (string, error)) *Value[string] {
	return &Value[string]{
		Fetch: func(ctx context.Context) (string, error) {
			n := asks.Add(1)
			time.Sleep(20 * time.Millisecond)
			return answer(n)
		},
		Same:   func(a, b string) bool { return a == b },
		Fresh:  time.Hour,
		MaxAge: 2 * time.Hour,
	}
}

func TestOneAskForEveryoneAskingAtOnce(t *testing.T) {
	var asks atomic.Int32
	v := slow(&asks, func(int32) (string, error) { return "up", nil })
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, err := v.Get(context.Background()); got != "up" || err != nil {
				t.Errorf("got %q, %v", got, err)
			}
		}()
	}
	wg.Wait()
	if n := asks.Load(); n != 1 {
		t.Fatalf("%d asks, want 1", n)
	}
	// Fresh, it's answered from memory.
	start := time.Now()
	v.Get(context.Background())
	if took := time.Since(start); took > 5*time.Millisecond || asks.Load() != 1 {
		t.Fatalf("a fresh answer took %v and %d asks", took, asks.Load())
	}
}

func TestAnOldAnswerIsServedWhileANewOneIsAsked(t *testing.T) {
	var asks atomic.Int32
	v := slow(&asks, func(n int32) (string, error) { return map[int32]string{1: "a", 2: "b"}[n], nil })
	v.Get(context.Background())
	v.Stale()
	start := time.Now()
	if got, _ := v.Get(context.Background()); got != "a" || time.Since(start) > 5*time.Millisecond {
		t.Fatalf("got %q after %v: the old answer should come at once", got, time.Since(start))
	}
	deadline := time.Now().Add(time.Second)
	for v.Peek().Value != "b" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := v.Peek().Value; got != "b" {
		t.Fatalf("the new answer didn't come: %q", got)
	}
}

func TestAnAskFromBeforeAForgetIsThrownAway(t *testing.T) {
	release := make(chan struct{})
	var asks atomic.Int32
	v := &Value[string]{Fresh: time.Hour, Fetch: func(ctx context.Context) (string, error) {
		if asks.Add(1) == 1 {
			<-release
			return "before", nil
		}
		return "after", nil
	}}
	v.Kick()
	for asks.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	v.Forget()
	close(release)
	if got, _ := v.Get(context.Background()); got != "after" {
		t.Fatalf("got %q: an answer from before the change came back", got)
	}
	time.Sleep(20 * time.Millisecond)
	if got := v.Peek().Value; got != "after" {
		t.Fatalf("kept %q", got)
	}
}

func TestOnlyARealChangeIsNew(t *testing.T) {
	var asks atomic.Int32
	var changes []uint64
	var mu sync.Mutex
	v := slow(&asks, func(n int32) (string, error) {
		if n < 3 {
			return "same", nil
		}
		return "new", nil
	})
	v.Changed = func(s Snapshot[string]) {
		mu.Lock()
		changes = append(changes, s.Version)
		mu.Unlock()
	}
	for range 3 {
		v.Refresh(context.Background())
	}
	// Forgotten and asked again, the same answer isn't a change either.
	v.Forget()
	v.Get(context.Background())
	mu.Lock()
	defer mu.Unlock()
	if len(changes) != 2 || changes[0] != 1 || changes[1] != 2 {
		t.Fatalf("changes %v, want [1 2]", changes)
	}
}

func TestAFailureLeavesTheLastGoodAnswer(t *testing.T) {
	var asks atomic.Int32
	v := slow(&asks, func(n int32) (string, error) {
		if n == 1 {
			return "good", nil
		}
		return "", errors.New("down")
	})
	v.Get(context.Background())
	if _, err := v.Refresh(context.Background()); err == nil {
		t.Fatal("the failed ask's own caller should hear of it")
	}
	if got, err := v.Get(context.Background()); got != "good" || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
	// With nothing good to serve, a failure is waited for and said.
	var none atomic.Int32
	w := slow(&none, func(int32) (string, error) { return "", errors.New("down") })
	if _, err := w.Get(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

func TestAnAskerGivingUpDoesntStopTheAsk(t *testing.T) {
	var asks atomic.Int32
	v := slow(&asks, func(int32) (string, error) { return "up", nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := v.Get(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if got, err := v.Get(context.Background()); got != "up" || err != nil || asks.Load() != 1 {
		t.Fatalf("got %q, %v after %d asks", got, err, asks.Load())
	}
}

func TestEveryKicksOnlyWhileWatched(t *testing.T) {
	var kicks atomic.Int32
	var watched atomic.Bool
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Every(ctx, 5*time.Millisecond, watched.Load, func() { kicks.Add(1) })
	time.Sleep(30 * time.Millisecond)
	if kicks.Load() != 0 {
		t.Fatal("kicked with nobody watching")
	}
	watched.Store(true)
	time.Sleep(30 * time.Millisecond)
	if kicks.Load() == 0 {
		t.Fatal("not kicked while watched")
	}
}
