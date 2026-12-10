// Package events tells open console pages that something changed (GET /api/events): which answer is new, or a job's
// state. A page asks again for what it shows; nothing a person may not read travels here.
package events

import (
	"encoding/json"
	"sync"
	"time"
)

// Event is one change: its topic and a little JSON about it.
type Event struct {
	Topic string
	Data  json.RawMessage
}

// Broker hands each event to everyone following. A follower that falls behind is dropped rather than waited for, so
// a stalled tab can't hold anything up: it reconnects and asks again for what it shows.
type Broker struct {
	mu        sync.Mutex
	followers map[*follower]struct{}
	versions  map[string]uint64
}

type follower struct {
	ch     chan Event
	wants  func(topic string) bool
	closed bool
}

// Backlog is how many events a follower may fall behind by before it's dropped.
const Backlog = 32

// Follow is a channel of the events wants lets through, and the func that stops it. The channel closes when the
// follower is stopped or dropped.
func (b *Broker) Follow(wants func(topic string) bool) (<-chan Event, func()) {
	f := &follower{ch: make(chan Event, Backlog), wants: wants}
	b.mu.Lock()
	if b.followers == nil {
		b.followers = map[*follower]struct{}{}
	}
	b.followers[f] = struct{}{}
	b.mu.Unlock()
	return f.ch, func() {
		b.mu.Lock()
		b.dropLocked(f)
		b.mu.Unlock()
	}
}

func (b *Broker) dropLocked(f *follower) {
	if f.closed {
		return
	}
	f.closed = true
	delete(b.followers, f)
	close(f.ch)
}

// Publish sends an event on topic to everyone who wants it. data is marshalled to JSON; nil sends the topic's new
// version, {"v":n}, which says only that it changed.
func (b *Broker) Publish(topic string, data any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.versions == nil {
		b.versions = map[string]uint64{}
	}
	b.versions[topic]++
	if data == nil {
		data = map[string]uint64{"v": b.versions[topic]}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return
	}
	e := Event{Topic: topic, Data: raw}
	for f := range b.followers {
		if f.wants != nil && !f.wants(topic) {
			continue
		}
		select {
		case f.ch <- e:
		default:
			b.dropLocked(f)
		}
	}
}

// Versions is each topic's version, which a page reconnecting compares with what it last heard.
func (b *Broker) Versions(wants func(topic string) bool) map[string]uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]uint64{}
	for topic, v := range b.versions {
		if wants == nil || wants(topic) {
			out[topic] = v
		}
	}
	return out
}

// Following is how many are following now.
func (b *Broker) Following() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.followers)
}

// Watch says whether anyone is looking: someone following events, or a request lately. Background asks run only
// then, so an idle node runs no scripts for pages nobody has open.
type Watch struct {
	// For is how long a request counts as someone looking.
	For time.Duration

	mu        sync.Mutex
	followers int
	seen      time.Time
}

// Seen notes a request.
func (w *Watch) Seen() {
	w.mu.Lock()
	w.seen = time.Now()
	w.mu.Unlock()
}

// Follow notes someone following events, until the returned func is called.
func (w *Watch) Follow() func() {
	w.mu.Lock()
	w.followers++
	w.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			w.mu.Lock()
			w.followers--
			w.seen = time.Now()
			w.mu.Unlock()
		})
	}
}

// Watched is true while someone follows events, or made a request within For.
func (w *Watch) Watched() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.followers > 0 || (!w.seen.IsZero() && time.Since(w.seen) < w.For)
}
