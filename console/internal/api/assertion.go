package api

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"patai/console/internal/store"
)

// The person's assertion (patai_docs notes/people.md, 2): a JWT the node signs with a key of its own, ES256, good for 60
// seconds and made for one app, which the proxy sends with each request to an app whose people sign in to the node, as
// X-Patai-Person. The app checks it against GET /keys on the gateway for apps. Its port is on loopback and only the
// proxy calls it; the signature means a container beside it, or a request the app is tricked into making to itself,
// can't claim to be someone.
const (
	assertionHeader = "X-Patai-Person"
	assertionLife   = 60 * time.Second
	// One made for a session and an app is used again until it has this long left.
	assertionReuse = 30 * time.Second
)

type assertions struct {
	mu   sync.Mutex
	made map[string]madeAssertion
}

type madeAssertion struct {
	token   string
	expires time.Time
}

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

// jwk is the public half of the signing key as a JSON Web Key, and its RFC 7638 thumbprint for kid.
func jwk(key *ecdsa.PrivateKey) (map[string]string, string) {
	pad := func(n *big.Int) string {
		b := make([]byte, 32)
		n.FillBytes(b)
		return b64(b)
	}
	x, y := pad(key.PublicKey.X), pad(key.PublicKey.Y)
	sum := sha256.Sum256([]byte(`{"crv":"P-256","kty":"EC","x":"` + x + `","y":"` + y + `"}`))
	kid := b64(sum[:])
	return map[string]string{"kty": "EC", "crv": "P-256", "x": x, "y": y, "kid": kid, "alg": "ES256", "use": "sig"}, kid
}

// assertionFor is the assertion of who p is, for app.
func (s *Server) assertionFor(p *Principal, app string) (string, error) {
	key := p.Session + "\x00" + app
	s.asserted.mu.Lock()
	if m, ok := s.asserted.made[key]; ok && time.Until(m.expires) > assertionReuse {
		s.asserted.mu.Unlock()
		return m.token, nil
	}
	s.asserted.mu.Unlock()
	if s.PeopleKey == nil {
		return "", fmt.Errorf("no key to sign with")
	}
	signer, err := s.PeopleKey.Get()
	if err != nil {
		return "", err
	}
	_, kid := jwk(signer)
	now := time.Now()
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "typ": "JWT", "kid": kid})
	claims, _ := json.Marshal(map[string]any{
		"iss": "patai:" + s.NodeID, "aud": app, "sub": p.UID, "preferred_username": p.Name, "name": p.Display,
		"role": p.Role, "sid": store.ShortID(p.Session), "kind": p.SessionKind, "iat": now.Unix(),
		"exp": now.Add(assertionLife).Unix(),
	})
	signing := b64(header) + "." + b64(claims)
	digest := sha256.Sum256([]byte(signing))
	r, sig, err := ecdsa.Sign(rand.Reader, signer, digest[:])
	if err != nil {
		return "", err
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	sig.FillBytes(raw[32:])
	token := signing + "." + b64(raw)
	s.asserted.mu.Lock()
	if s.asserted.made == nil || len(s.asserted.made) > 4096 {
		s.asserted.made = map[string]madeAssertion{}
	}
	s.asserted.made[key] = madeAssertion{token: token, expires: now.Add(assertionLife)}
	s.asserted.mu.Unlock()
	return token, nil
}

// forgetAssertions drops those made for sessions that ended, or for an app a person lost, so none is sent again.
func (s *Server) forgetAssertions() {
	s.asserted.mu.Lock()
	s.asserted.made = map[string]madeAssertion{}
	s.asserted.mu.Unlock()
}

// keys is GET /keys on the gateway for apps: the public key apps check assertions with, as a JSON Web Key Set.
func (s *Server) keys(w http.ResponseWriter, r *http.Request) {
	if s.PeopleKey == nil {
		fail(w, http.StatusServiceUnavailable, "node", "no key now")
		return
	}
	signer, err := s.PeopleKey.Get()
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "node", "no key now")
		return
	}
	key, _ := jwk(signer)
	writeJSON(w, http.StatusOK, map[string]any{"keys": []any{key}})
}
