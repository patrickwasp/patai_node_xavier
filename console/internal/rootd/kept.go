package rootd

import (
	"context"
	"encoding/json"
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

// hurry are reads whose answer can say something is under way, a download or an install: while one is, they're asked
// every hurryEvery while someone's looking, so its progress moves.
var hurry = []string{"update-status", "workload-status"}

const hurryEvery = 2 * time.Second

// underWay says an answer has something under way: patai-update running, or a download still getting its image or
// models (workloads.Fetch's steps). A download that's ready, failed or stopped stays in the answer, and isn't.
func underWay(output string) bool {
	var v struct {
		Busy  bool `json:"busy"`
		Fetch *struct {
			Step string `json:"step"`
		} `json:"fetch"`
	}
	if json.Unmarshal([]byte(output), &v) != nil {
		return false
	}
	if v.Busy {
		return true
	}
	if v.Fetch == nil {
		return false
	}
	switch v.Fetch.Step {
	case "image", "model", "checking", "loading":
		return true
	}
	return false
}

// What each verb the helper answers does to the kept reads. Each one is in keptFor, reads, changes or staleBy, and
// TestEveryVerbIsClassified fails on a verb that isn't, so a new one is thought about here. One that's missing anyway
// forgets everything.

// reads change nothing a kept read says, so they don't make Kept forget. A kept read with a target is one too.
var reads = map[string]bool{"ping": true, "resources": true, "logs": true, "workload-logs": true, "person-list": true,
	"backup-disk-files": true, "backup-disk-read": true}

// everything is what most changes can alter: every kept read.
var everything []string

// changes are what each change can alter: the kept reads named, or every one.
var changes = map[string][]string{
	// A person's computers, which only workload-status and apps-shown show.
	"person-start": {"workload-status", "apps-shown"},
	"person-stop":  {"workload-status", "apps-shown"},
	// Checking an uploaded file puts it in place, as the release waiting to be installed; discarding takes it away.
	"update-upload-verify":  {"update-status"},
	"update-upload-discard": {"update-status"},

	"reboot": everything, "shutdown": everything, "rename": everything, "factory-reset": everything,
	"clock-set": everything, "power-mode": everything,
	"workload-start": everything, "workload-stop": everything, "workload-fetch": everything,
	"workload-fetch-cancel": everything, "app-api-on": everything, "app-api-off": everything,
	"person-delete": everything, "service-settings": everything, "service-secret": everything,
	"model-use": everything, "model-fetch": everything, "model-remove": everything, "model-add-url": everything,
	"model-upload-open": everything, "model-upload-take": everything, "model-upload-discard": everything,
	"update-check": everything, "update-install": everything, "update-upload": everything, "update-settings": everything,
	"disk-keep": everything, "disk-erase": everything,
	"tailscale-on": everything, "tailscale-off": everything, "tailscale-sync": everything,
	"ssh-key-add": everything, "ssh-key-remove": everything,
	"network-try": everything, "network-keep": everything, "network-undo": everything,
	"backup-open": everything, "backup-finish": everything, "backup-disk-format": everything,
	"backup-disk-write": everything, "backup-disk-commit": everything, "backup-disk-abort": everything,
	"backup-disk-delete": everything, "restore-open": everything, "restore-check-open": everything,
	"restore-finish": everything, "restore-apply": everything, "restore-discard": everything,
}

// staleBy are changes that make what they touch stale, to ask again, rather than forgotten. person-sweep runs on a
// timer and only removes people's computers, so a page shouldn't wait on it.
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

// Fresh asks the helper itself, not a kept answer: for something that watches a change happen, like an install, or
// decides something on what it hears.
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
	if _, kept := keptFor[verb]; kept || reads[verb] {
		return
	}
	if verbs, ok := staleBy[verb]; ok {
		for _, v := range verbs {
			k.answers[v].Stale()
			k.answers[v].Kick()
		}
		return
	}
	verbs := changes[verb]
	if len(verbs) == 0 {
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

// Age is how old the kept answer to a read is: zero for one not kept, or not yet asked.
func (k *Kept) Age(verb string) time.Duration {
	k.init()
	v, ok := k.answers[verb]
	if !ok {
		return 0
	}
	if snap := v.Peek(); snap != nil && snap.Err == nil {
		return time.Since(snap.UpdatedAt)
	}
	return 0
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
	go kept.Every(ctx, hurryEvery, watched, func() {
		for _, verb := range hurry {
			if snap := k.answers[verb].Peek(); snap != nil && snap.Err == nil && underWay(snap.Value.Output) {
				k.answers[verb].Kick()
			}
		}
	})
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
