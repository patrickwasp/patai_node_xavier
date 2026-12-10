package rootd

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"patai/console/internal/kept"
)

// Kept answers the reads the console's pages ask for most from memory (internal/kept), so a page never waits on the
// scripts and docker calls behind them: rauc, patai-workload, docker ps and image ls, and the network, clock, power and
// data-disk scripts, each 0.1–0.9 s on a node. One ask is shared by everyone asking at once.
//
// Anything else asked of the helper may change what these say, so it forgets them, then asks again at once, so the
// pages watching hear the change. A few changes are known to touch only some of them. Changed hears which read has a
// new answer, so the console can tell the pages (/api/events).
type Kept struct {
	Inner Caller
	// Changed hears the read verb whose answer changed.
	Changed func(verb string)

	once    sync.Once
	answers map[string]*kept.Value[Response]
}

// keptFor is how long each read counts as fresh. Past that it's still served, and asked again in the background, up to
// keptAtMost.
var keptFor = map[string]time.Duration{
	"update-status":   5 * time.Second,
	"workload-status": 5 * time.Second,
	"apps-shown":      5 * time.Second,
	"network-status":  5 * time.Second,
	"disk-status":     10 * time.Second,
	"clock-status":    10 * time.Second,
	"power-status":    10 * time.Second,
	"backup-disks":    10 * time.Second,
	"ssh-keys-list":   30 * time.Second,
	"log-boots":       time.Minute,
}

const keptAtMost = 10 * time.Minute

// Watched are the reads kept warm while someone has the console open, and how often each is asked again.
var Watched = map[string]time.Duration{
	"network-status":  5 * time.Second,
	"update-status":   10 * time.Second,
	"workload-status": 10 * time.Second,
	"apps-shown":      10 * time.Second,
	"disk-status":     30 * time.Second,
	"power-status":    30 * time.Second,
	"clock-status":    30 * time.Second,
}

// reads change nothing, so they don't make Kept forget.
var reads = map[string]bool{"ping": true, "resources": true, "logs": true, "workload-logs": true, "person-list": true,
	"backup-disk-files": true, "backup-disk-read": true, "update-upload-verify": true}

// partly are changes known to touch only some reads. person-sweep runs on a timer and only removes people's computers,
// so it marks what it touches stale, to ask again, rather than forgetting it.
var partly = map[string][]string{
	"person-start": {"workload-status", "apps-shown"},
	"person-stop":  {"workload-status", "apps-shown"},
}
var staleBy = map[string][]string{"person-sweep": {"workload-status", "apps-shown"}}

func (k *Kept) init() {
	k.once.Do(func() {
		k.answers = map[string]*kept.Value[Response]{}
		for verb, fresh := range keptFor {
			k.answers[verb] = &kept.Value[Response]{
				Fetch:   func(ctx context.Context) (Response, error) { return k.Inner.Call(ctx, Request{Verb: verb}) },
				Same:    func(a, b Response) bool { return a.Output == b.Output },
				Fresh:   fresh,
				MaxAge:  keptAtMost,
				Timeout: time.Minute,
				Changed: func(kept.Snapshot[Response]) {
					if k.Changed != nil {
						k.Changed(verb)
					}
				},
			}
		}
	})
}

var errNoPipes = errors.New("the helper here can't hand over a file")

type freshKey struct{}

// Fresh asks the helper itself, not a kept answer: for something that watches a change happen, like an install.
func Fresh(ctx context.Context) context.Context { return context.WithValue(ctx, freshKey{}, true) }

func (k *Kept) Call(ctx context.Context, req Request) (Response, error) {
	k.init()
	if v, ok := k.answers[req.Verb]; ok && req.Target == "" {
		if ctx.Value(freshKey{}) != nil {
			return v.Refresh(ctx)
		}
		return v.Get(ctx)
	}
	resp, err := k.Inner.Call(ctx, req)
	k.changed(req.Verb)
	return resp, err
}

// changed forgets what a change can alter and asks for it again.
func (k *Kept) changed(verb string) {
	if reads[verb] {
		return
	}
	if verbs, ok := staleBy[verb]; ok {
		for _, v := range verbs {
			k.answers[v].Stale()
			k.answers[v].Kick()
		}
		return
	}
	verbs, ok := partly[verb]
	if !ok {
		verbs = make([]string, 0, len(k.answers))
		for v := range k.answers {
			verbs = append(verbs, v)
		}
	}
	for _, v := range verbs {
		k.answers[v].Forget()
		if _, warm := Watched[v]; warm {
			k.answers[v].Kick()
		}
	}
}

// Forget is for a change made other than through the helper, and for tests.
func (k *Kept) Forget() {
	k.init()
	k.changed("")
}

// Keep asks the Watched reads at start, then again at their rate while watched says someone's looking, until ctx ends.
func (k *Kept) Keep(ctx context.Context, watched func() bool) {
	k.init()
	// One at a time at start: a node starting has better things to do than run seven scripts at once.
	for verb := range Watched {
		if ctx.Err() != nil {
			return
		}
		k.answers[verb].Refresh(ctx)
	}
	byRate := map[time.Duration][]func(){}
	var all []func()
	for verb, every := range Watched {
		byRate[every] = append(byRate[every], k.answers[verb].Kick)
		all = append(all, k.answers[verb].Kick)
	}
	for every, kicks := range byRate {
		go kept.Every(ctx, every, watched, kicks...)
	}
	// With nobody looking, now and then, so the first page after a while shows nothing very old.
	kept.Every(ctx, idleEvery, nil, all...)
}

// idleEvery is how often the Watched reads are asked while nobody's looking.
const idleEvery = 5 * time.Minute

// Open is for backups, restores and uploads, which change things.
func (k *Kept) Open(ctx context.Context, req Request) (*os.File, string, error) {
	k.init()
	opener, ok := k.Inner.(Opener)
	if !ok {
		return nil, "", errNoPipes
	}
	defer k.changed(req.Verb)
	return opener.Open(ctx, req)
}

// OpenUpload is a model upload, which changes things.
func (k *Kept) OpenUpload(ctx context.Context, size int64) (*os.File, string, error) {
	k.init()
	uploader, ok := k.Inner.(Uploader)
	if !ok {
		return nil, "", errNoPipes
	}
	defer k.changed("model-upload-open")
	return uploader.OpenUpload(ctx, size)
}
