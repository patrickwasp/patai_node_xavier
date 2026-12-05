// Package provider is the node's OpenID provider's own state (patai_docs notes/app-sign-in.md, 2): the sign-in requests
// upstream apps start, the codes they trade, and the tokens they get, for the node's people and sessions. It knows no
// OpenID library: internal/api adapts it to zitadel/oidc, and another library would take the same.
//
// What's in memory goes with a restart, which signs nothing out that matters: a request or a code lives minutes, and an
// access token 5 minutes, after which an app refreshes. Refresh tokens are on /persist, kept as their SHA-256 and tied
// to the node's session that made them, so every way a session ends ends them too (the store's foreign key).
package provider

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"time"
)

// How long each lives. A refresh token lives as long as the node's session.
const (
	RequestLife = 10 * time.Minute
	CodeLife    = time.Minute
	AccessLife  = 5 * time.Minute
	// At most this many sign-ins waiting at once: nothing else bounds what an address can start.
	maxRequests = 1000
)

var (
	ErrNotFound = errors.New("not found")
	ErrExpired  = errors.New("expired")
	ErrReused   = errors.New("a refresh token used twice")
	ErrBusy     = errors.New("too many sign-ins waiting")
)

// Client is an app that signs its people in with the node: its id is the app's name.
type Client struct {
	ID    string
	Title string
	// Public is a client with no secret, which PKCE alone holds to its request. SecretHash is the SHA-256 of a
	// confidential one's secret, in hex.
	Public     bool
	SecretHash string
	// Auth is how a confidential client sends its secret: "basic" or "post".
	Auth string
	// RedirectURIs and PostLogoutURIs are whole: the app's paths at each of the node's names, and its phone app's.
	RedirectURIs   []string
	PostLogoutURIs []string
	// Backchannel is where its server takes a logout token, or "".
	Backchannel string
	// Roles is a claim of the app's own, by the person's role, such as immich_role: owner -> admin.
	Roles map[string]map[string]string
}

// Person is who signed in, as the node knows them.
type Person struct {
	UserID   int64
	UID      string
	Username string
	Name     string
	Role     string
}

// Request is an app's sign-in, from the authorize endpoint until its code is traded.
type Request struct {
	ID            string
	ClientID      string
	RedirectURI   string
	State         string
	Nonce         string
	ResponseType  string
	ResponseMode  string
	Scopes        []string
	CodeChallenge string
	CodeMethod    string
	Prompt        []string
	MaxAge        *uint
	Created       time.Time

	// Once the node knows who it is.
	Person    *Person
	SessionID int64
	SID       string
	AuthTime  time.Time

	code string // the SHA-256 of its code, once it has one
}

type spentCode struct {
	access []string
	chain  string
	at     time.Time
}

// Done says whether a person signed in to it.
func (r *Request) Done() bool { return r.Person != nil }

// Access is an access token, by its id: the token itself is a JWT the library signs with the id in it.
type Access struct {
	ClientID  string
	Person    Person
	SessionID int64
	SID       string
	Scopes    []string
	AuthTime  time.Time
	Expires   time.Time
}

// Grant is what a refresh token stands for.
type Grant struct {
	Chain     string
	ClientID  string
	UserID    int64
	SessionID int64
	Scopes    []string
	AuthTime  time.Time
}

// Store keeps refresh tokens on /persist, by their SHA-256.
type Store interface {
	AddRefresh(hash string, g Grant) error
	// UseRefresh takes a refresh token once: one already used ends its whole chain and answers ErrReused.
	UseRefresh(hash string) (Grant, error)
	RefreshByHash(hash string) (Grant, error)
	DeleteRefreshChain(chain string) error
}

// Provider holds the sign-ins in progress and the access tokens.
type Provider struct {
	store Store
	now   func() time.Time

	mu       sync.Mutex
	requests map[string]*Request
	codes    map[string]string // the SHA-256 of a code, to its request's id
	access   map[string]*Access
	// signedTo is each of the node's sessions, by its sid, to the apps it signed in to and its person's id: where a
	// back-channel logout goes when it ends.
	signedTo map[string]map[string]string
	// spent are codes already traded, by their SHA-256, with what they were traded for: trying one again revokes it
	// (RFC 6749, 4.1.2). Kept as long as an access token lives.
	spent map[string]*spentCode
	// issued is what each request's code was traded for so far, by request id.
	issued map[string]*spentCode
}

func New(store Store) *Provider {
	return &Provider{store: store, now: time.Now, requests: map[string]*Request{}, codes: map[string]string{},
		access: map[string]*Access{}, signedTo: map[string]map[string]string{}, spent: map[string]*spentCode{},
		issued: map[string]*spentCode{}}
}

// Hash is a secret as it's kept: its SHA-256, in hex.
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Random is 256 bits, as base64url, for a token or an id.
func Random() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// sweep forgets what ran out. Called with mu held.
func (p *Provider) sweep() {
	now := p.now()
	for id, r := range p.requests {
		if now.Sub(r.Created) > RequestLife {
			delete(p.requests, id)
			if r.code != "" {
				delete(p.codes, r.code)
			}
		}
	}
	for id, a := range p.access {
		if now.After(a.Expires) {
			delete(p.access, id)
		}
	}
	for hash, sc := range p.spent {
		if now.Sub(sc.at) > AccessLife {
			delete(p.spent, hash)
		}
	}
	for id := range p.issued {
		if _, ok := p.requests[id]; !ok {
			delete(p.issued, id)
		}
	}
}

// Start keeps a new sign-in request and gives it an id.
func (p *Provider) Start(r Request) (*Request, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sweep()
	if len(p.requests) >= maxRequests {
		return nil, ErrBusy
	}
	r.ID = Random()
	r.Created = p.now()
	p.requests[r.ID] = &r
	copied := r
	return &copied, nil
}

// Request is a sign-in in progress, by its id.
func (p *Provider) Request(id string) (*Request, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sweep()
	r, ok := p.requests[id]
	if !ok {
		return nil, ErrNotFound
	}
	copied := *r
	return &copied, nil
}

// SignedIn records who signed in to a request, on which of the node's sessions.
func (p *Provider) SignedIn(id string, person Person, sessionID int64, sid string, at time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.requests[id]
	if !ok {
		return ErrNotFound
	}
	r.Person, r.SessionID, r.SID, r.AuthTime = &person, sessionID, sid, at
	p.noteSignedIn(sid, r.ClientID, person.UID)
	return nil
}

// NoteSignedIn records that a session signed in to an app before: the node's sessions' apps, read at start.
func (p *Provider) NoteSignedIn(sid, client, uid string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.noteSignedIn(sid, client, uid)
}

func (p *Provider) noteSignedIn(sid, client, uid string) {
	if p.signedTo[sid] == nil {
		p.signedTo[sid] = map[string]string{}
	}
	p.signedTo[sid][client] = uid
}

// TakeSignedTo is the apps a session that ended had signed in to, with its person's id, forgotten as it's given.
func (p *Provider) TakeSignedTo(sid string) map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	apps := p.signedTo[sid]
	delete(p.signedTo, sid)
	return apps
}

// SaveCode gives a signed-in request its code, kept as its SHA-256.
func (p *Provider) SaveCode(id, code string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.requests[id]
	if !ok || !r.Done() {
		return ErrNotFound
	}
	r.code = Hash(code)
	p.codes[r.code] = id
	r.Created = p.now().Add(CodeLife - RequestLife) // the code, and so the request, lives a minute from now
	return nil
}

// ByCode is the request a code was given for, once: a second try finds nothing.
func (p *Provider) ByCode(code string) (*Request, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sweep()
	hash := Hash(code)
	if sc, ok := p.spent[hash]; ok {
		// A code traded before: what it was traded for goes too.
		for _, id := range sc.access {
			delete(p.access, id)
		}
		if sc.chain != "" {
			p.store.DeleteRefreshChain(sc.chain)
		}
		delete(p.spent, hash)
		return nil, ErrNotFound
	}
	id, ok := p.codes[hash]
	if !ok {
		return nil, ErrNotFound
	}
	delete(p.codes, hash)
	r, ok := p.requests[id]
	if !ok {
		return nil, ErrNotFound
	}
	sc := &spentCode{at: p.now()}
	p.spent[hash], p.issued[id] = sc, sc
	copied := *r
	return &copied, nil
}

// Traded records what a request's code was traded for: an access token's id, and a refresh token's chain.
func (p *Provider) Traded(requestID, accessID, chain string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if sc, ok := p.issued[requestID]; ok {
		if accessID != "" {
			sc.access = append(sc.access, accessID)
		}
		if chain != "" {
			sc.chain = chain
		}
	}
}

// Forget drops a request, once its code is traded or it failed.
func (p *Provider) Forget(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if r, ok := p.requests[id]; ok {
		if r.code != "" {
			delete(p.codes, r.code)
		}
		delete(p.requests, id)
	}
}

// IssueAccess makes an access token's id, for the library to sign into a JWT.
func (p *Provider) IssueAccess(a Access) (string, time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sweep()
	id := Random()
	a.Expires = p.now().Add(AccessLife)
	p.access[id] = &a
	return id, a.Expires
}

// AccessByID is a live access token, by its id.
func (p *Provider) AccessByID(id string) (*Access, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a, ok := p.access[id]
	if !ok {
		return nil, ErrNotFound
	}
	if p.now().After(a.Expires) {
		delete(p.access, id)
		return nil, ErrExpired
	}
	copied := *a
	return &copied, nil
}

// RevokeAccess ends one access token.
func (p *Provider) RevokeAccess(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.access, id)
}

// IssueRefresh makes a refresh token in a chain, a new one for a sign-in or the next for a refresh, keeps its hash,
// and gives the token and its chain.
func (p *Provider) IssueRefresh(g Grant) (string, string, error) {
	if g.Chain == "" {
		g.Chain = Random()
	}
	token := Random()
	if err := p.store.AddRefresh(Hash(token), g); err != nil {
		return "", "", err
	}
	return token, g.Chain, nil
}

// Refresh takes a refresh token once, for the next in its chain.
func (p *Provider) Refresh(token string) (Grant, error) {
	return p.store.UseRefresh(Hash(token))
}

// RefreshGrant is what a refresh token stands for, without using it.
func (p *Provider) RefreshGrant(token string) (Grant, error) {
	return p.store.RefreshByHash(Hash(token))
}

// RevokeRefresh ends a refresh token's chain.
func (p *Provider) RevokeRefresh(token string) error {
	g, err := p.store.RefreshByHash(Hash(token))
	if err != nil {
		return err
	}
	return p.store.DeleteRefreshChain(g.Chain)
}

// EndSessions drops the access tokens and requests of sessions that ended. Their refresh tokens went with them.
func (p *Provider) EndSessions(ids ...int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, a := range p.access {
		if slices.Contains(ids, a.SessionID) {
			delete(p.access, id)
		}
	}
	for id, r := range p.requests {
		if r.Done() && slices.Contains(ids, r.SessionID) {
			delete(p.requests, id)
			delete(p.codes, r.code)
		}
	}
}

// EndPerson drops a person's access tokens for one app, or every app if client is "".
func (p *Provider) EndPerson(userID int64, client string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, a := range p.access {
		if a.Person.UserID == userID && (client == "" || a.ClientID == client) {
			delete(p.access, id)
		}
	}
}

// EndAll forgets everything in memory: the node's key changed, after a restore.
func (p *Provider) EndAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests, p.codes, p.access = map[string]*Request{}, map[string]string{}, map[string]*Access{}
	p.signedTo = map[string]map[string]string{}
}
