package events

import (
	"testing"
	"time"
)

func TestFollowersGetWhatTheyWant(t *testing.T) {
	var b Broker
	all, stopAll := b.Follow(nil)
	defer stopAll()
	apps, stopApps := b.Follow(func(topic string) bool { return topic == "apps" })
	defer stopApps()
	b.Publish("network", nil)
	b.Publish("apps", map[string]string{"x": "y"})
	if e := <-all; e.Topic != "network" || string(e.Data) != `{"v":1}` {
		t.Fatalf("%s %s", e.Topic, e.Data)
	}
	if e := <-all; e.Topic != "apps" || string(e.Data) != `{"x":"y"}` {
		t.Fatalf("%s %s", e.Topic, e.Data)
	}
	if e := <-apps; e.Topic != "apps" {
		t.Fatalf("a member heard %s", e.Topic)
	}
	select {
	case e := <-apps:
		t.Fatalf("heard %s too", e.Topic)
	default:
	}
	if v := b.Versions(nil); v["network"] != 1 || v["apps"] != 1 {
		t.Fatal(v)
	}
	if v := b.Versions(func(t string) bool { return t == "apps" }); len(v) != 1 {
		t.Fatal(v)
	}
}

func TestAFollowerThatFallsBehindIsDropped(t *testing.T) {
	var b Broker
	stalled, stop := b.Follow(nil)
	defer stop()
	start := time.Now()
	for range Backlog * 4 {
		b.Publish("network", nil)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("a stalled follower held up publishing")
	}
	n := 0
	for range stalled {
		n++
	}
	if n != Backlog || b.Following() != 0 {
		t.Fatalf("read %d, %d still following", n, b.Following())
	}
}

func TestStoppingEndsAFollower(t *testing.T) {
	var b Broker
	ch, stop := b.Follow(nil)
	stop()
	stop() // twice is harmless
	if _, open := <-ch; open {
		t.Fatal("still open")
	}
	if b.Following() != 0 {
		t.Fatal("still following")
	}
	b.Publish("apps", nil)
}

func TestWatch(t *testing.T) {
	w := Watch{For: 20 * time.Millisecond}
	if w.Watched() {
		t.Fatal("watched before anyone came")
	}
	w.Seen()
	if !w.Watched() {
		t.Fatal("a request isn't watching")
	}
	time.Sleep(30 * time.Millisecond)
	if w.Watched() {
		t.Fatal("still watched long after")
	}
	done := w.Follow()
	time.Sleep(30 * time.Millisecond)
	if !w.Watched() {
		t.Fatal("a follower isn't watching")
	}
	done()
	done()
	time.Sleep(30 * time.Millisecond)
	if w.Watched() {
		t.Fatal("watched after the follower left")
	}
}
