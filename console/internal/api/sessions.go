package api

import (
	"context"
	"log"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"patai/console/internal/auth"
	"patai/console/internal/store"
)

// A session is the node's, one for each browser at each of its names and one for each phone, whatever apps it's used
// for (patai_docs notes/people.md, 3). It's kept on /persist, as its token's hash, and lasts 30 days from when it was
// last used. What's kept only in memory: when it was last used and for which apps, written now and then rather than at
// each request, and what's held open on it, which ends with it. An owner's session is the owner's: it reads and does
// everything, and an action that can't be undone asks for the password typed for it (patai_docs
// design/node-ui/plan.md, The password, for dangerous actions only).
const (
	// How often last use goes to disk, and how often what's held open is checked against the sessions there, which
	// another process, patai-console reset-owner, can end.
	flushEvery = 10 * time.Minute
	sweepHeld  = 5 * time.Second
)

const (
	kindBrowser = "browser"
	kindPhone   = "phone"
)

// How a recovery code signed someone in, as Devices and the trail say it: in place of the password, with a second one or
// the authenticator's code where that's on, or in place of the authenticator's code.
const (
	howRecoveryCode        = "recovery code"
	howRecoveryCodes       = "recovery codes"
	howRecoveryAndCode     = "recovery code and code"
	howPasswordAndRecovery = "password and recovery code"
)

// heldOn is a request held open on a session: its cancel, and the app it's for.
type heldOn struct {
	cancel context.CancelFunc
	app    string
}

type signins struct {
	// onEnded hears of every session that ended, after it's gone: back-channel logout (oidc_logout.go).
	onEnded func(hashes []string)
	mu      sync.Mutex
	touched map[string]store.Touch
	held    map[string]map[uint64]heldOn
	next    uint64
	loops   sync.Once
}

// init makes each map a zero signins lacks, on its own: the flush makes touched anew, perhaps before any request has
// come, so touched being there says nothing of held.
func (b *signins) init() {
	if b.touched == nil {
		b.touched = map[string]store.Touch{}
	}
	if b.held == nil {
		b.held = map[string]map[uint64]heldOn{}
	}
}

// touch notes a request on a session, for an app or the console.
func (b *signins) touch(hash, app string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.init()
	t := b.touched[hash]
	t.UsedAt = time.Now().UTC().Format(time.RFC3339)
	if app != "" && !strings.Contains(","+strings.Join(t.Apps, ",")+",", ","+app+",") {
		t.Apps = append(t.Apps, app)
	}
	b.touched[hash] = t
}

// lastUsed is a session's last use as kept in memory, or "".
func (b *signins) lastUsed(hash string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.touched[hash].UsedAt
}

// unwritten is what memory holds of a session's use that isn't on disk yet: its last use, or "", and the apps it used.
func (b *signins) unwritten(hash string) (string, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.touched[hash]
	return t.UsedAt, slices.Clone(t.Apps)
}

// hold counts a request on a session for an app until release, and cancels its context when the session ends or its
// person loses the app.
func (b *signins) hold(ctx context.Context, hash, app string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.init()
	b.next++
	id := b.next
	if b.held[hash] == nil {
		b.held[hash] = map[uint64]heldOn{}
	}
	b.held[hash][id] = heldOn{cancel: cancel, app: app}
	return ctx, func() {
		b.release(hash, id)
		cancel()
	}
}

// release ends one hold. Like every method here it unlocks with defer, so a panic can't leave the lock held and every
// request after it waiting.
func (b *signins) release(hash string, id uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.held[hash], id)
	if len(b.held[hash]) == 0 {
		delete(b.held, hash)
	}
}

// ended forgets sessions and closes everything open on them: an event stream, a WebSocket, a download.
func (b *signins) ended(hashes ...string) {
	if b.onEnded != nil && len(hashes) > 0 {
		go b.onEnded(slices.Clone(hashes))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.init()
	for _, hash := range hashes {
		for _, h := range b.held[hash] {
			h.cancel()
		}
		delete(b.held, hash)
		delete(b.touched, hash)
	}
}

// lostApp closes what's held open for an app on sessions whose person no longer has it.
func (b *signins) lostApp(app string, hashes ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, hash := range hashes {
		for id, h := range b.held[hash] {
			if h.app == app {
				h.cancel()
				delete(b.held[hash], id)
			}
		}
	}
}

func (b *signins) heldHashes() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := make([]string, 0, len(b.held))
	for hash := range b.held {
		list = append(list, hash)
	}
	return list
}

func (b *signins) takeTouched() map[string]store.Touch {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.touched
	b.touched = map[string]store.Touch{}
	return t
}

// KeepSessions writes last use to disk now and then, ends sessions unused for 30 days while the clock can be trusted,
// and closes what's held open on a session that's gone from disk, ended by another process.
func (s *Server) KeepSessions(ctx context.Context) {
	s.signins.loops.Do(func() {
		s.oidcAfterRestore()
		go func() {
			flush := time.NewTicker(flushEvery)
			sweep := time.NewTicker(sweepHeld)
			defer flush.Stop()
			defer sweep.Stop()
			var pruned time.Time
			for {
				select {
				case <-ctx.Done():
					s.flushSessions()
					return
				case <-flush.C:
					s.flushSessions()
					// The trail's 90 days, at least daily, so they hold on a quiet node too.
					if time.Since(pruned) > 24*time.Hour && s.clockTrustedCtx(ctx) {
						if err := s.Store.PruneTrail(time.Now()); err != nil {
							log.Printf("trail: %v", err)
						} else {
							pruned = time.Now()
						}
					}
					if s.clockTrustedCtx(ctx) {
						if ended, err := s.Store.EndStaleSessions(time.Now(), s.BootID); err != nil {
							log.Printf("sessions: %v", err)
						} else {
							s.signins.ended(ended...)
						}
					}
				case <-sweep.C:
					for _, hash := range s.signins.heldHashes() {
						if _, err := s.Store.SessionByHash(hash); err == store.ErrNotFound {
							s.signins.ended(hash)
						}
					}
				}
			}
		}()
	})
}

func (s *Server) flushSessions() {
	touched := s.signins.takeTouched()
	if len(touched) == 0 {
		return
	}
	if err := s.Store.TouchSessions(touched); err != nil {
		log.Printf("sessions: %v", err)
	}
}

// sessionPrincipal is who a session token is, or nil if it's no session or one that has run out.
func (s *Server) sessionPrincipal(token string) *Principal {
	if token == "" {
		return nil
	}
	hash := auth.HashSecret(token)
	se, err := s.Store.SessionByHash(hash)
	if err != nil {
		return nil
	}
	used := se.UsedAt
	if mem := s.signins.lastUsed(hash); mem > used {
		used = mem
	}
	if at, err := time.Parse(time.RFC3339, used); err == nil && time.Since(at) > store.SessionLife && s.clockTrustedCtx(context.Background()) {
		s.Store.EndSession(hash, store.Audit{BootID: s.BootID, Kind: store.KindAccount, Actor: "node", Origin: "local",
			Source: "unit", Way: "unit", Action: "sign-out", Target: "unused 30 days", Device: se.Device,
			Session: store.ShortID(hash), Result: "ok"})
		s.signins.ended(hash)
		return nil
	}
	p, err := s.Store.PersonByID(se.UserID)
	if err != nil {
		return nil
	}
	signedIn, _ := time.Parse(time.RFC3339, se.CreatedAt)
	return &Principal{Name: p.Username, UID: p.UID, Display: p.Name, Role: p.Role, UserID: p.ID, Session: hash,
		Kind: "session", SessionKind: se.Kind, Device: se.Device, SessionID: se.ID,
		MustChange: p.MustChange, Setup: se.Setup, TwoStepSetup: se.Kind == kindBrowser && s.setupNeeded(p),
		SignedInAt: signedIn, apps: p.Apps}
}

// startSession signs someone in: a session on disk, its entry in the trail, and for a browser its cookie. It gives the
// token, which a phone keeps.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, p store.Person, kind, how string, setup bool) (string, error) {
	token := auth.NewToken()
	hash := auth.HashSecret(token)
	device := deviceWords(r.UserAgent())
	if kind == kindPhone && device == "" {
		device = "phone"
	}
	a := s.accountEntry(r)
	a.Actor, a.Person, a.Action, a.Target, a.Device, a.Session, a.Result = "person:"+p.UID, p.UID, "sign-in", how, device,
		store.ShortID(hash), "ok"
	if _, err := s.Store.CreateSession(store.Session{Hash: hash, UserID: p.ID, Kind: kind, Device: device,
		Address: addressOf(r), Way: wayOf(r, s), Setup: setup, How: how}, a); err != nil {
		return "", err
	}
	if kind == kindBrowser {
		s.setSession(w, token)
	}
	switch how {
	case howRecoveryCode, howRecoveryCodes, howRecoveryAndCode:
		// recover has told of it already, before the person's other sessions ended.
	case howPasswordAndRecovery:
		s.accountChanged(p, changeRecoveryCode, device, false)
	default:
		s.accountChanged(p, changeSignedIn, device, false)
	}
	return token, nil
}

// endSessions closes what's held open on sessions the store ended.
func (s *Server) endSessions(hashes []string) { s.signins.ended(hashes...) }

// accountEntry is a trail entry about an account, from a request: where it came from and on what.
func (s *Server) accountEntry(r *http.Request) store.Audit {
	return store.Audit{BootID: s.BootID, Kind: store.KindAccount, Origin: "local", Source: addressOf(r), Way: wayOf(r, s),
		Device: deviceWords(r.UserAgent())}
}

// addressOf is where a request came from, as the trail and Devices keep it: an IPv4 address whole, an IPv6 one only to
// its /64.
func addressOf(r *http.Request) string {
	ip := net.ParseIP(source(r))
	if ip == nil {
		return source(r)
	}
	if ip.To4() != nil {
		return ip.String()
	}
	return (&net.IPNet{IP: ip.Mask(net.CIDRMask(64, 128)), Mask: net.CIDRMask(64, 128)}).String()
}

// wayOf is how a request reached the node: its tailnet, the owner's domain, or the LAN.
func wayOf(r *http.Request, s *Server) string {
	if ip := net.ParseIP(source(r)); ip != nil && (tailnets[0].Contains(ip) || tailnets[1].Contains(ip)) {
		return "tailnet"
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if strings.HasSuffix(host, ".ts.net") {
		return "tailnet"
	}
	if name := s.domainName(); name != "" && host == strings.ToLower(name) {
		return "domain"
	}
	return "lan"
}

var (
	pataiApp  = regexp.MustCompile(`^patai-(ios|android|mac|desktop)/[^ ]+ \((iPhone|iPad|[^;)]+)`)
	browsers  = []struct{ token, name string }{{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}}
	platforms = []struct{ token, name string }{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Mac OS X", "Mac"}, {"Windows", "Windows"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}}
)

// deviceWords is how Devices and the trail name a device, from its User-Agent: "Firefox on Linux", "patai on iPhone".
// Never a name the person gave it.
func deviceWords(ua string) string {
	if m := pataiApp.FindStringSubmatch(ua); m != nil {
		return "patai on " + m[2]
	}
	browser, platform := "", ""
	for _, b := range browsers {
		if strings.Contains(ua, b.token) {
			browser = b.name
			break
		}
	}
	for _, p := range platforms {
		if strings.Contains(ua, p.token) {
			platform = p.name
			break
		}
	}
	switch {
	case browser != "" && platform != "":
		return browser + " on " + platform
	case browser != "":
		return browser
	case platform != "":
		return platform
	}
	ua = strings.TrimSpace(ua)
	if len(ua) > 60 {
		ua = ua[:60]
	}
	return ua
}
