package api

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"patai/console/internal/auth"
	"patai/console/internal/store"
)

// A Connect phone code, or a set-up code an owner shows for someone (patai_docs notes/people.md, 4): 128 random bits,
// kept only as their hash and only in memory, good once for 5 minutes, one at a time for each person. Asking for
// another replaces it, and a restart forgets them all.
const (
	codeLife     = 5 * time.Minute
	pairTries    = 10
	pairAllTries = 100
	pairWindow   = time.Minute
)

type code struct {
	userID  int64
	uid     string
	expires time.Time
	setup   bool
}

type codes struct {
	mu     sync.Mutex
	byHash map[string]code
	theirs map[int64]string
	tries  map[string][]time.Time
}

func (c *codes) init() {
	if c.byHash == nil {
		c.byHash = map[string]code{}
		c.theirs = map[int64]string{}
		c.tries = map[string][]time.Time{}
	}
}

// sweep forgets codes that ran out, and gives them for the trail.
func (c *codes) sweep(now time.Time) []code {
	var gone []code
	for key, cd := range c.byHash {
		if !now.Before(cd.expires) {
			delete(c.byHash, key)
			if c.theirs[cd.userID] == key {
				delete(c.theirs, cd.userID)
			}
			gone = append(gone, cd)
		}
	}
	return gone
}

func (s *Server) noteRunOut(gone []code) {
	for _, cd := range gone {
		what := "connect run out"
		if cd.setup {
			what = "set-up run out"
		}
		s.Store.AddAudit(store.Audit{BootID: s.BootID, Kind: store.KindAccount, Actor: "node", Origin: "local",
			Source: "unit", Way: "unit", Action: "code", Target: what, Person: cd.uid, Result: "ok"})
	}
}

// newCode makes a person's code, replacing any they had, and the patai://connect link a QR carries.
func (s *Server) newCode(r *http.Request, p store.Person, setup bool) (map[string]string, error) {
	info, err := s.nodeDetails(r.Context())
	if err != nil {
		return nil, err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	plain := base64.RawURLEncoding.EncodeToString(b[:])
	expires := time.Now().Add(codeLife)
	s.codes.mu.Lock()
	s.codes.init()
	gone := s.codes.sweep(time.Now())
	if old, ok := s.codes.theirs[p.ID]; ok {
		delete(s.codes.byHash, old)
	}
	key := auth.HashSecret(plain)
	s.codes.byHash[key] = code{userID: p.ID, uid: p.UID, expires: expires, setup: setup}
	s.codes.theirs[p.ID] = key
	s.codes.mu.Unlock()
	s.noteRunOut(gone)
	return map[string]string{"url": connectURL(plain, "https://"+r.Host, p.Name, setup, info),
		"expires_at": expires.UTC().Format(time.RFC3339)}, nil
}

// forgetCodes is for someone removed.
func (s *Server) forgetCodes(userID int64) {
	s.codes.mu.Lock()
	defer s.codes.mu.Unlock()
	s.codes.init()
	if key, ok := s.codes.theirs[userID]; ok {
		delete(s.codes.byHash, key)
		delete(s.codes.theirs, userID)
	}
}

// spendCode uses a code up, whatever happens next, and gives whose it was.
func (s *Server) spendCode(plain string) (code, bool) {
	s.codes.mu.Lock()
	s.codes.init()
	gone := s.codes.sweep(time.Now())
	key := auth.HashSecret(plain)
	cd, ok := s.codes.byHash[key]
	if ok {
		delete(s.codes.byHash, key)
		if s.codes.theirs[cd.userID] == key {
			delete(s.codes.theirs, cd.userID)
		}
	}
	s.codes.mu.Unlock()
	s.noteRunOut(gone)
	return cd, ok
}

// tooSoon is how many seconds until an address may try a code again, or 0: 10 tries a minute from one address and 100
// from all. Each try counts, whether it works or not.
func (s *Server) tooSoon(address string) int {
	s.codes.mu.Lock()
	defer s.codes.mu.Unlock()
	s.codes.init()
	now := time.Now()
	recent := func(key string) []time.Time {
		list := []time.Time{}
		for _, at := range s.codes.tries[key] {
			if now.Sub(at) < pairWindow {
				list = append(list, at)
			}
		}
		return list
	}
	mine, all := recent(address), recent("")
	if len(mine) >= pairTries || len(all) >= pairAllTries {
		oldest := now
		if len(mine) >= pairTries {
			oldest = mine[0]
		}
		if len(all) >= pairAllTries && all[0].Before(oldest) {
			oldest = all[0]
		}
		return max(1, int(pairWindow.Seconds()-now.Sub(oldest).Seconds()+0.999))
	}
	if len(s.codes.tries) > 4096 {
		s.codes.tries = map[string][]time.Time{}
	}
	s.codes.tries[address] = append(mine, now)
	s.codes.tries[""] = append(all, now)
	return 0
}

// origin is an address as an https origin: an IPv6 address in brackets.
func origin(address string) string {
	if strings.Contains(address, ":") && !strings.HasPrefix(address, "https://") {
		return "https://[" + address + "]"
	}
	if strings.HasPrefix(address, "https://") {
		return address
	}
	return "https://" + address
}

// connectURL is patai://connect, for the QR: the format's version, the node's id and name, the person's name to show,
// setup=1 for a set-up code, the code, its keys' pins, and each origin to try, the page's own first. A query may hold
// ":" and "/" as they are, which keeps the QR less dense.
func connectURL(plain, page, person string, setup bool, info nodeDetails) string {
	pairs := [][2]string{{"v", "1"}, {"id", info.ID}, {"name", info.Name}, {"user", person}}
	if setup {
		pairs = append(pairs, [2]string{"setup", "1"})
	}
	pairs = append(pairs, [2]string{"code", plain}, [2]string{"pin", info.Keys["unit"]})
	if key := info.Keys["node"]; key != "" {
		pairs = append(pairs, [2]string{"key", key})
	}
	seen := map[string]bool{}
	for _, u := range append([]string{page}, info.URLs()...) {
		if !seen[u] {
			seen[u] = true
			pairs = append(pairs, [2]string{"url", u})
		}
	}
	parts := make([]string, len(pairs))
	for i, kv := range pairs {
		value := strings.NewReplacer("%3A", ":", "%2F", "/").Replace(url.QueryEscape(kv[1]))
		parts[i] = kv[0] + "=" + strings.ReplaceAll(value, "+", "%20")
	}
	return "patai://connect?" + strings.Join(parts, "&")
}
