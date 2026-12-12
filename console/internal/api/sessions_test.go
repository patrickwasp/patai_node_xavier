package api

import (
	"context"
	"testing"
	"time"
)

// The flush can come before any request, on a quiet node 10 minutes after a start. The first event stream after it
// still holds, and the lock is free after it: a nil held map once panicked under the lock and hung every request.
func TestAFlushBeforeAnyRequestLeavesHoldWorking(t *testing.T) {
	var b signins
	b.takeTouched()
	ctx, release := b.hold(context.Background(), "h", "events")
	if len(b.heldHashes()) != 1 {
		t.Fatal("not held")
	}
	done := make(chan struct{})
	go func() {
		b.touch("h", "console")
		b.lastUsed("h")
		release()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the lock stayed held")
	}
	if ctx.Err() == nil || len(b.heldHashes()) != 0 {
		t.Fatal("release left the hold")
	}
}
