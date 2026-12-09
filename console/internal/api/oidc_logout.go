package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	jose "github.com/go-jose/go-jose/v4"

	idp "patai/console/internal/provider"
	"patai/console/internal/store"
	"patai/console/internal/workloads"
)

// Signing out reaches upstream apps (patai_docs notes/app-sign-in.md, 5, decision 6): when one of the node's sessions
// ends, however it ends, each app it signed in to that takes OpenID Connect Back-Channel Logout gets a logout token for
// that session, by its sid. When someone is signed out everywhere, given a new password, reset, removed, loses an app, or
// a restore signs everyone out, each such app gets one for the person, by their sub, and an app that takes no logout
// token is told through its adapter (OIDCAdapter), as Home Assistant's turns its person off. Sending never holds up a
// sign-out, and the trail says whether each app answered.

// OIDCAdapter ends a person's sessions in an upstream app that takes no logout token, through its own admin API. gone
// says the person was removed, or lost the app, rather than signed out everywhere.
type OIDCAdapter interface {
	EndPerson(ctx context.Context, uid string, gone bool) error
}

const (
	backchannelEvent = "http://schemas.openid.net/event/backchannel-logout"
	logoutTokenLife  = 2 * time.Minute
	logoutWait       = 5 * time.Second
)

// logoutToken is a logout token for an app (Back-Channel Logout 1.0, 2.4): sid for one session, sub for a person.
func (s *Server) logoutToken(client, sid, sub string) (string, error) {
	key, err := s.oidcKey()
	if err != nil {
		return "", err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256,
		Key: jose.JSONWebKey{Key: key, KeyID: keyID(&key.PublicKey), Algorithm: string(jose.RS256), Use: "sig"}},
		(&jose.SignerOptions{}).WithType("logout+jwt"))
	if err != nil {
		return "", err
	}
	now := time.Now()
	claims := map[string]any{"iss": s.issuer(), "aud": client, "iat": now.Unix(),
		"exp": now.Add(logoutTokenLife).Unix(), "jti": idp.Random(),
		"events": map[string]any{backchannelEvent: map[string]any{}}}
	if sid != "" {
		claims["sid"] = sid
	}
	if sub != "" {
		claims["sub"] = sub
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		return "", err
	}
	return signed.CompactSerialize()
}

// sendLogout posts a logout token to an app's back-channel and says whether it took it.
func (s *Server) sendLogout(c idp.Client, sid, sub string) error {
	token, err := s.logoutToken(c.ID, sid, sub)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), logoutWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Backchannel,
		strings.NewReader(url.Values{"logout_token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := s.OIDCLogoutClient
	if client == nil {
		client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("the app answered %d", resp.StatusCode)
	}
	return nil
}

// logoutEntry is the trail's word that an app was, or wasn't, told of a sign-out.
func (s *Server) logoutEntry(app, uid, sid string, err error) {
	result := "ok"
	if err != nil {
		result = "failed"
	}
	s.Store.AddAudit(store.Audit{BootID: s.BootID, Kind: store.KindAccount, Origin: "local", Source: "node",
		Actor: "node", Person: uid, Action: "sign-out", Target: "app", Session: sid, App: app, Result: result})
}

// oidcSessionsEnded tells each app a session that ended had signed in to: called whenever the node's sessions end.
func (s *Server) oidcSessionsEnded(hashes []string) {
	p, _, err := s.oidcProvider()
	if err != nil {
		return
	}
	clients := s.oidcClients(context.Background())
	for _, hash := range hashes {
		sid := store.ShortID(hash)
		for app, uid := range p.TakeSignedTo(sid) {
			c, ok := clients[app]
			if !ok || c.Backchannel == "" {
				continue
			}
			s.logoutEntry(app, uid, sid, s.sendLogout(c, sid, uid))
		}
	}
}

// oidcEverywhere tells every upstream app that someone was signed out everywhere, or removed (gone), or, with only, lost
// that app: by a logout token for their sub, or the app's adapter.
func (s *Server) oidcEverywhere(uid string, gone bool, only string) {
	if uid == "" {
		return
	}
	go func() {
		for _, c := range s.oidcClients(context.Background()) {
			if only != "" && c.ID != only {
				continue
			}
			switch adapter := s.OIDCAdapters[c.ID]; {
			case c.Backchannel != "":
				s.logoutEntry(c.ID, uid, "", s.sendLogout(c, "", uid))
			case adapter != nil:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				s.logoutEntry(c.ID, uid, "", adapter.EndPerson(ctx, uid, gone))
				cancel()
			}
		}
	}()
}

// oidcAfterRestore signs everyone out of upstream apps once after a restore, which signed them out of the node: the
// apps' own sessions came through it. It tries for 10 minutes, as the apps start after the console.
func (s *Server) oidcAfterRestore() {
	restored, _ := s.Store.Meta("restore_id")
	seen, _ := s.Store.Meta("oidc_restore_seen")
	if restored == "" || restored == seen {
		return
	}
	people, err := s.Store.People()
	if err != nil {
		return
	}
	go func() {
		pending := map[string][]string{} // app -> people not yet told
		for _, c := range s.oidcClients(context.Background()) {
			if c.Backchannel == "" && s.OIDCAdapters[c.ID] == nil {
				continue
			}
			for _, person := range people {
				pending[c.ID] = append(pending[c.ID], person.UID)
			}
		}
		deadline := time.Now().Add(10 * time.Minute)
		for len(pending) > 0 && time.Now().Before(deadline) {
			clients := s.oidcClients(context.Background())
			for app, uids := range pending {
				c := clients[app]
				var left []string
				for _, uid := range uids {
					var err error
					if c.Backchannel != "" {
						err = s.sendLogout(c, "", uid)
					} else if adapter := s.OIDCAdapters[app]; adapter != nil {
						ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
						err = adapter.EndPerson(ctx, uid, false)
						cancel()
					}
					if err != nil {
						left = append(left, uid)
						continue
					}
					s.logoutEntry(app, uid, "", nil)
				}
				if len(left) == 0 {
					delete(pending, app)
				} else {
					pending[app] = left
				}
			}
			if len(pending) > 0 {
				time.Sleep(30 * time.Second)
			}
		}
		for app, uids := range pending {
			for _, uid := range uids {
				s.logoutEntry(app, uid, "", fmt.Errorf("not answering"))
			}
		}
		s.Store.SetMeta("oidc_restore_seen", restored)
	}()
}

// oidcRemember reads which apps the node's sessions signed in to, at start, so their logouts outlive a restart.
func (s *Server) oidcRemember(p *idp.Provider) {
	list, err := s.Store.AllSessionApps()
	if err != nil {
		return
	}
	var oidcApps []string
	for _, app := range workloads.ReadApps(s.AppsPath) {
		if app.People != nil && app.People.SignIn == workloads.SignInOIDC {
			oidcApps = append(oidcApps, app.Name)
		}
	}
	for _, sa := range list {
		for _, app := range sa.Apps {
			if slices.Contains(oidcApps, app) {
				p.NoteSignedIn(store.ShortID(sa.Hash), app, sa.UID)
			}
		}
	}
}
