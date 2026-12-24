package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"patai/console/internal/auth"
	"patai/console/internal/sealing"
	"patai/console/internal/store"
)

// Two-step sign-in (patai_docs notes/two-step.md, agreed 2026-12-08): codes from an authenticator app, passkeys at a
// name with a trusted certificate, and what owners require. A password sign-in of someone with an authenticator gives
// a ticket for the second step instead of a session; a recovery code takes either step's place; a passkey is both
// steps in one. Owners can require an authenticator of owners or of everyone.

// TOTP, RFC 6238: HMAC-SHA1, 6 digits, a code every 30 seconds, which every authenticator app reads.
const (
	totpPeriod = 30
	totpDigits = 6
	// While the node's clock isn't synced, a code is looked for up to 30 days either side.
	resyncSteps = 30 * 24 * 3600 / totpPeriod
	// A ticket for the second step lasts 5 minutes and works once.
	stepLife = 5 * time.Minute
)

// totpAt is the code for a step.
func totpAt(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%0*d", totpDigits, v%1_000_000)
}

func stepAt(t time.Time) int64 { return t.Unix() / totpPeriod }

// clock is the time codes are checked at, and a set-up's sign-in is timed by: a test holds it still.
var clock = time.Now

// typedCode is a code as typed: its digits, if it's 6 of them.
func typedCode(typed string) (string, bool) {
	code := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, typed)
	if len(code) != totpDigits {
		return "", false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return code, true
}

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// sealer is the node's own key, beside the store, which backups' credentials are sealed with too: made once, then
// kept.
func (s *Server) sealer() (*sealing.Key, error) {
	s.sealing.Lock()
	defer s.sealing.Unlock()
	if s.sealing.key == nil {
		key, err := sealing.Open(filepath.Join(s.Store.Dir(), sealing.Name))
		if err != nil {
			return nil, err
		}
		s.sealing.key = key
	}
	return s.sealing.key, nil
}

type sealer struct {
	sync.Mutex
	key *sealing.Key
}

// errNoKey is the node's own key failing to open: its file unreadable or damaged. Codes sealed with it can't be checked
// then, so whoever has an authenticator can't sign in with a password until it opens again (fails closed).
var errNoKey = errors.New("the node's sealing key can't be read")

// secretOf opens a person's authenticator secret. One sealed with another node's key, after a restore onto other
// hardware, is sealing.ErrOpen: their codes are off until they set them up again. Any other failure is errNoKey.
func (s *Server) secretOf(uid, sealed string) ([]byte, error) {
	key, err := s.sealer()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errNoKey, err)
	}
	text, err := key.Unseal("authenticator:"+uid, sealed)
	if err != nil {
		return nil, err
	}
	secret, err := base32NoPad.DecodeString(text)
	if err != nil {
		return nil, sealing.ErrOpen
	}
	return secret, nil
}

// codesOf is whether a person's authenticator is on and its secret opens here. Where the store or the node's key
// can't be read it fails rather than say off.
func (s *Server) codesOf(p store.Person) (bool, error) {
	a, err := s.Store.AuthenticatorOf(p.ID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil || !a.On() {
		return false, err
	}
	if _, err := s.secretOf(p.UID, a.Secret); err != nil {
		if errors.Is(err, sealing.ErrOpen) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// hasCodes is codesOf for what only shows it or asks for it: one that can't be read counts as on.
func (s *Server) hasCodes(p store.Person) bool {
	on, err := s.codesOf(p)
	return on || err != nil
}

// noKey answers a sign-in that needs a code the node can't check now.
func noKey(w http.ResponseWriter) {
	fail(w, http.StatusServiceUnavailable, "no-key", "two-step sign-in can't be checked now")
}

// setupNeeded is whether owners require an authenticator of someone who hasn't one.
func (s *Server) setupNeeded(p store.Person) bool {
	return store.RequiredOf(s.Store.TwoStepRequired(), p.Role) && !s.hasCodes(p)
}

// A second step under way: a password sign-in waiting for its code, or a passkey's ceremony.
type secondStep struct {
	purpose    string // code, passkey or passkey-add
	uid        string
	kind       string // the session it makes: browser or phone
	expires    time.Time
	candidates []resync              // offsets a first code matched while the clock wasn't synced
	ceremony   *webauthn.SessionData // a passkey's
	name       string                // the name a passkey works at
}

type resync struct{ offset, step int64 }

type secondSteps struct {
	sync.Mutex
	open map[string]*secondStep
}

func (s *Server) openStep(st *secondStep) string {
	ticket := auth.NewToken()
	st.expires = time.Now().Add(stepLife)
	s.steps.Lock()
	defer s.steps.Unlock()
	if s.steps.open == nil || len(s.steps.open) > 4096 {
		s.steps.open = map[string]*secondStep{}
	}
	s.steps.open[auth.HashSecret(ticket)] = st
	return ticket
}

// stepFor is the step a ticket is for, if it's for that purpose and hasn't run out. done spends it.
func (s *Server) stepFor(ticket, purpose string) (*secondStep, func(), bool) {
	hash := auth.HashSecret(ticket)
	s.steps.Lock()
	defer s.steps.Unlock()
	st, ok := s.steps.open[hash]
	if !ok || st.purpose != purpose || time.Now().After(st.expires) {
		return nil, nil, false
	}
	return st, func() {
		s.steps.Lock()
		delete(s.steps.open, hash)
		s.steps.Unlock()
	}, true
}

// askSecondStep answers a password sign-in of someone with an authenticator: a ticket for the code, not a session. A
// phone of someone who must set one up is refused: that's done in a browser. It says whether it answered.
func (s *Server) askSecondStep(w http.ResponseWriter, p store.Person, kind string) bool {
	on, err := s.codesOf(p)
	if err != nil {
		noKey(w)
		return true
	}
	if on {
		ticket := s.openStep(&secondStep{purpose: "code", uid: p.UID, kind: kind})
		out := map[string]any{"second_step": "code", "ticket": ticket}
		// Wrong codes since they last signed in, said where they type theirs: someone else may have their password.
		if unseen, err := s.Store.UnseenWrongCodes(p.ID); err == nil && unseen > 0 {
			out["wrong_codes"] = unseen
		}
		writeJSON(w, http.StatusOK, out)
		return true
	}
	if kind == kindPhone && s.setupNeeded(p) {
		fail(w, http.StatusForbidden, "two-step-setup", "Set up two-step sign-in in a browser first.")
		return true
	}
	return false
}

// checkCode checks a code against a person's authenticator, and spends its step. While the node's clock isn't synced
// (a unit with no battery and no internet), a code a step either side of the person's last offset works; one that
// doesn't is looked for up to 30 days away, and where it's found the next code at the same offset is asked for
// (RFC 6238, resynchronisation): two codes in a row by chance is about 2 in 10 million.
// It fails where the store or the node's key can't be read.
func (s *Server) checkCode(ctx context.Context, p store.Person, st *secondStep, typed, next string) (bool, []resync, error) {
	a, err := s.Store.AuthenticatorOf(p.ID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil, nil
	}
	if err != nil || !a.On() {
		return false, nil, err
	}
	secret, err := s.secretOf(p.UID, a.Secret)
	if errors.Is(err, sealing.ErrOpen) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	synced := s.clockTrustedCtx(ctx)
	offset := int64(0)
	if !synced {
		offset = a.Offset
	}
	now := stepAt(clock())
	if next != "" && st != nil && len(st.candidates) > 0 {
		code, valid := typedCode(next)
		if !valid {
			return false, nil, nil
		}
		for _, c := range st.candidates {
			for step := c.step + 1; step <= now+c.offset+1; step++ {
				if step > a.LastStep && hmac.Equal([]byte(totpAt(secret, step)), []byte(code)) {
					used, _ := s.Store.UseStep(p.ID, step, c.offset)
					return used, nil, nil
				}
			}
		}
		return false, nil, nil
	}
	code, valid := typedCode(typed)
	if !valid {
		return false, nil, nil
	}
	for d := int64(-1); d <= 1; d++ {
		step := now + offset + d
		if step > a.LastStep && hmac.Equal([]byte(totpAt(secret, step)), []byte(code)) {
			used, _ := s.Store.UseStep(p.ID, step, offset)
			return used, nil, nil
		}
	}
	if synced {
		return false, nil, nil
	}
	var found []resync
	for off := int64(-resyncSteps); off <= resyncSteps && len(found) < 16; off++ {
		step := now + off
		if step > a.LastStep && totpAt(secret, step) == code {
			found = append(found, resync{offset: off, step: step})
		}
	}
	return false, found, nil
}

// wrongCode counts a wrong code against the person, and writes it to the trail once an hour for each person.
func (s *Server) wrongCode(w http.ResponseWriter, r *http.Request, p store.Person, what string) {
	until, err := s.Store.WrongCode(p.ID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	key := "code\x00" + p.UID
	s.refusals.mu.Lock()
	if s.refusals.seen == nil || len(s.refusals.seen) > 4096 {
		s.refusals.seen = map[string]time.Time{}
	}
	at, seen := s.refusals.seen[key]
	if !seen || time.Since(at) >= time.Hour {
		s.refusals.seen[key] = time.Now()
	}
	s.refusals.mu.Unlock()
	if !seen || time.Since(at) >= time.Hour {
		a := s.accountEntry(r)
		a.Actor, a.Person, a.Action, a.Target, a.Result = "person:"+p.UID, p.UID, "sign-in", what, "wrong code"
		s.Store.AddAudit(a)
	}
	if !until.IsZero() {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(time.Until(until).Seconds()))))
	}
	fail(w, http.StatusUnauthorized, "bad-code", "that code isn't right")
}

// waiting answers a person who has to wait before another code, and says whether they do.
func (s *Server) waiting(w http.ResponseWriter, p store.Person) bool {
	until, err := s.Store.CodeWait(p.ID)
	if err != nil || until.IsZero() || time.Now().After(until) {
		return false
	}
	w.Header().Set("Retry-After", strconv.Itoa(max(1, int(time.Until(until).Seconds()))))
	fail(w, http.StatusTooManyRequests, "throttled", "too many wrong codes; wait and try again")
	return true
}

// signInCode is a password sign-in's second step: the authenticator's code, the next one while the clock is being
// found, or a recovery code in its place.
func (s *Server) signInCode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ticket       string `json:"ticket"`
		Code         string `json:"code"`
		NextCode     string `json:"next_code"`
		RecoveryCode string `json:"recovery_code"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	st, done, ok := s.stepFor(body.Ticket, "code")
	if !ok {
		fail(w, http.StatusUnauthorized, "expired", "sign in again")
		return
	}
	p, err := s.Store.PersonByUID(st.uid)
	if err != nil {
		done()
		fail(w, http.StatusUnauthorized, "expired", "sign in again")
		return
	}
	if s.waiting(w, p) {
		return
	}
	how := "password and code"
	if body.RecoveryCode != "" {
		a := s.accountEntry(r)
		a.Actor, a.Person, a.Action, a.Target, a.Result = "person:"+p.UID, p.UID, "sign-in", "recovery code for a code", "ok"
		err := s.Store.UseRecoveryCode(p.ID, auth.HashSecret(auth.NormalizeCode(body.RecoveryCode)), a)
		if errors.Is(err, store.ErrNotFound) {
			s.wrongCode(w, r, p, "recovery code")
			return
		}
		if err != nil {
			s.failStore(w, err)
			return
		}
		how = howPasswordAndRecovery
	} else {
		right, found, err := s.checkCode(r.Context(), p, st, body.Code, body.NextCode)
		if err != nil {
			noKey(w)
			return
		}
		if len(found) > 0 {
			st.candidates = found
			writeJSON(w, http.StatusOK, map[string]any{"second_step": "next_code", "ticket": body.Ticket})
			return
		}
		if !right {
			s.wrongCode(w, r, p, "code")
			return
		}
	}
	done()
	s.finishSignIn(w, r, p, st.kind, how)
}

// finishSignIn starts the session a second step was for, and answers as a sign-in does, with how many wrong codes
// came since the person last signed in.
func (s *Server) finishSignIn(w http.ResponseWriter, r *http.Request, p store.Person, kind, how string) {
	unseen, err := s.Store.RightCode(p.ID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	token, err := s.startSession(w, r, p, kind, how, false)
	if err != nil {
		s.failStore(w, err)
		return
	}
	if kind == kindBrowser {
		token = ""
	}
	s.signedInWith(w, p, token, false, map[string]any{"wrong_codes": unseen})
}

// twoStepOf is a person's own two-step sign-in, for Account.
func (s *Server) twoStepOf(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, err := s.Store.PersonByUID(p.UID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	out := map[string]any{"authenticator": nil, "required": store.RequiredOf(s.Store.TwoStepRequired(), person.Role),
		"set_up_needed": s.setupNeeded(person), "passkeys_here": passkeyName(r) != "", "passkey_names": []string{}}
	if s.TLS != nil {
		out["passkey_names"] = s.TLS.TrustedNames()
	}
	if a, err := s.Store.AuthenticatorOf(person.ID); err == nil && a.On() && s.hasCodes(person) {
		out["authenticator"] = map[string]any{"since": a.OnSince, "set_up_again": a.Recovered}
	}
	keys, err := s.Store.PasskeysOf(person.ID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	out["passkeys"] = keys
	if left, err := s.Store.RecoveryCodesLeft(person.ID); err == nil {
		out["recovery_codes_left"] = left
	}
	writeJSON(w, http.StatusOK, out)
}

// startAuthenticator makes a new secret for a person's authenticator, which works once its first code is typed. The
// app reads it from the QR of the uri, the uri as a link on the phone itself, or the key as text. It takes the
// password, as turning it off does: a signed-in browser alone could otherwise put its own authenticator in, and with
// its recovery codes set a new password. The set-up owners require, right after the sign-in that asked for it, needs
// nothing more.
func (s *Server) startAuthenticator(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if !justSignedIn(p) {
		// The sign-in page asks again, rather than count a password nobody typed as a wrong one.
		if body.CurrentPassword == "" {
			fail(w, http.StatusForbidden, "password-needed", "give your password")
			return
		}
		if !s.confirmPassword(w, p, body.CurrentPassword) {
			return
		}
	}
	raw := make([]byte, 20)
	rand.Read(raw)
	secret := base32NoPad.EncodeToString(raw)
	key, err := s.sealer()
	if err != nil {
		s.failStore(w, err)
		return
	}
	if err := s.Store.StartAuthenticator(p.UserID, key.Seal("authenticator:"+p.UID, secret)); err != nil {
		s.failStore(w, err)
		return
	}
	label := url.PathEscape("patai:" + p.Name + "@" + s.Hostname)
	uri := "otpauth://totp/" + label + "?" + url.Values{"secret": {secret}, "issuer": {"patai"}, "algorithm": {"SHA1"},
		"digits": {strconv.Itoa(totpDigits)}, "period": {strconv.Itoa(totpPeriod)}}.Encode()
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "uri": uri})
}

// justSignedIn is a browser that must set up two-step sign-in, within a few minutes of the sign-in that said so.
func justSignedIn(p *Principal) bool {
	return p.TwoStepSetup && !p.SignedInAt.IsZero() && clock().Sub(p.SignedInAt) < stepLife
}

// confirmAuthenticator turns a new authenticator on with its first code. Someone who has never had recovery codes gets
// them now, shown once.
func (s *Server) confirmAuthenticator(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	a, err := s.Store.AuthenticatorOf(p.UserID)
	if errors.Is(err, store.ErrNotFound) || err == nil && a.Pending == "" {
		fail(w, http.StatusConflict, "not-started", "start setting it up first")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	key, err := s.sealer()
	if err != nil {
		s.failStore(w, err)
		return
	}
	text, err := key.Unseal("authenticator:"+p.UID, a.Pending)
	secret, decodeErr := base32NoPad.DecodeString(text)
	code, valid := typedCode(body.Code)
	if err != nil || decodeErr != nil || !valid {
		fail(w, http.StatusBadRequest, "bad-code", "that code isn't right")
		return
	}
	now := stepAt(clock())
	step := int64(-1)
	for d := int64(-1); d <= 1; d++ {
		if hmac.Equal([]byte(totpAt(secret, now+d)), []byte(code)) {
			step = now + d
		}
	}
	if step < 0 {
		fail(w, http.StatusBadRequest, "bad-code", "that code isn't right")
		return
	}
	var plain, hashes []string
	if !s.Store.HadRecoveryCodes(p.UID) {
		plain, hashes = newRecoveryCodes()
	}
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), p.UID, "two-step",
		"authenticator on", p.Device, "ok"
	if err := s.Store.ConfirmAuthenticator(p.UserID, p.UID, step, hashes, entry); err != nil {
		s.failStore(w, err)
		return
	}
	out := map[string]any{"on": true}
	if plain != nil {
		out["recovery_codes"] = plain
	}
	writeJSON(w, http.StatusOK, out)
}

// stopAuthenticator turns a person's authenticator off, with their password, unless owners require it of them.
func (s *Server) stopAuthenticator(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	if store.RequiredOf(s.Store.TwoStepRequired(), p.Role) {
		fail(w, http.StatusConflict, "required", "your node requires two-step sign-in")
		return
	}
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), p.UID, "two-step",
		"authenticator off", p.Device, "ok"
	if err := s.Store.TurnOffAuthenticator(store.Person{ID: p.UserID, UID: p.UID, Role: p.Role}, entry); err != nil {
		s.failStore(w, err)
		return
	}
	if person, err := s.Store.PersonByUID(p.UID); err == nil {
		s.accountChanged(person, changeTwoStepOff, p.Device, false)
	}
	w.WriteHeader(http.StatusNoContent)
}

// newOwnRecoveryCodes replaces a person's recovery codes, with their password, shown once.
func (s *Server) newOwnRecoveryCodes(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	if !s.hasCodes(store.Person{ID: p.UserID, UID: p.UID}) && p.Role != store.RoleOwner {
		fail(w, http.StatusConflict, "no-two-step", "turn on two-step sign-in first")
		return
	}
	plain, hashes := newRecoveryCodes()
	if err := s.Store.SetRecoveryCodes(p.UserID, hashes); err != nil {
		s.failStore(w, err)
		return
	}
	s.Store.MarkRecoveryCodes(p.UID)
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), p.UID, "two-step",
		"new recovery codes", p.Device, "ok"
	s.Store.AddAudit(entry)
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": plain})
}

// twoStepRequired is what owners require of whom.
func (s *Server) twoStepRequired(w http.ResponseWriter, r *http.Request, p *Principal) {
	writeJSON(w, http.StatusOK, map[string]string{"required": s.Store.TwoStepRequired()})
}

// requireTwoStep sets whom owners require an authenticator of: nobody, owners or everyone. An owner sets up their own
// first.
func (s *Server) requireTwoStep(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Required        string `json:"required"`
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	switch body.Required {
	case store.RequireOff, store.RequireOwners, store.RequireEveryone:
	default:
		fail(w, http.StatusBadRequest, "bad-level", "off, owners or everyone")
		return
	}
	if body.Required != store.RequireOff && !s.hasCodes(store.Person{ID: p.UserID, UID: p.UID}) {
		fail(w, http.StatusConflict, "yours-first", "set up your own two-step sign-in first")
		return
	}
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), p.UID, "two-step",
		"required of "+body.Required, p.Device, "ok"
	if err := s.Store.SetTwoStepRequired(body.Required, entry); err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"required": body.Required})
}

// resetTwoStep is an owner's reset of someone's two-step sign-in, for a lost phone: their authenticator, passkeys and
// recovery codes go, and they're signed out everywhere. Where it's required of them, they set it up at their next
// sign-in. An owner's own is theirs to recover, with their codes or over SSH.
func (s *Server) resetTwoStep(w http.ResponseWriter, r *http.Request, p *Principal) {
	person, ok := s.personFor(w, r)
	if !ok {
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	if person.UID == p.UID {
		fail(w, http.StatusConflict, "yourself", "use your recovery codes")
		return
	}
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), person.UID, "two-step",
		"reset", p.Device, "ok"
	ended, err := s.Store.ResetTwoStep(person.ID, person.UID, entry)
	if err != nil {
		s.failStore(w, err)
		return
	}
	s.accountChanged(person, changeTwoStepOff, "", true)
	s.endSessions(ended)
	w.WriteHeader(http.StatusNoContent)
}

// Passkeys work only at a name a browser trusts the node's certificate at: not at `.local`, whose certificate is the
// node's own, nor at an address. A passkey belongs to the name it was made at.

// passkeyName is the name a request came in at, if passkeys can work there.
func passkeyName(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "" || net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") ||
		host == "localhost" {
		return ""
	}
	return host
}

// relyingParty is WebAuthn at the name a request came in at, for pages at its origin.
func relyingParty(r *http.Request, name string) (*webauthn.WebAuthn, error) {
	origin := "https://" + name
	if _, port, err := net.SplitHostPort(r.Host); err == nil && port != "443" {
		origin += ":" + port
	}
	return webauthn.New(&webauthn.Config{RPID: name, RPDisplayName: "patai", RPOrigins: []string{origin}})
}

// passkeyUser is a person as WebAuthn knows them: by the node's id for them, with their passkeys at a name.
type passkeyUser struct {
	person store.Person
	keys   []store.Passkey
}

func (u passkeyUser) WebAuthnID() []byte          { return []byte(u.person.UID) }
func (u passkeyUser) WebAuthnName() string        { return u.person.Username }
func (u passkeyUser) WebAuthnDisplayName() string { return u.person.Name }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential {
	list := []webauthn.Credential{}
	for _, k := range u.keys {
		var c webauthn.Credential
		if json.Unmarshal([]byte(k.Credential), &c) == nil {
			list = append(list, c)
		}
	}
	return list
}

func (s *Server) passkeyUserAt(p store.Person, name string) (passkeyUser, error) {
	keys, err := s.Store.PasskeysOf(p.ID)
	if err != nil {
		return passkeyUser{}, err
	}
	here := []store.Passkey{}
	for _, k := range keys {
		if k.Name == name {
			here = append(here, k)
		}
	}
	return passkeyUser{person: p, keys: here}, nil
}

func noPasskeysHere(w http.ResponseWriter) {
	fail(w, http.StatusBadRequest, "no-passkeys-here", "passkeys work at the node's tailnet name or your own domain")
}

// newPasskeyOptions starts adding a passkey at the name the page is at, after the person's password.
func (s *Server) newPasskeyOptions(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		CurrentPassword string `json:"current_password"`
	}
	if !readJSON(w, r, &body) || !s.confirmPassword(w, p, body.CurrentPassword) {
		return
	}
	name := passkeyName(r)
	if name == "" {
		noPasskeysHere(w)
		return
	}
	person, err := s.Store.PersonByUID(p.UID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	user, err := s.passkeyUserAt(person, name)
	if err != nil {
		s.failStore(w, err)
		return
	}
	rp, err := relyingParty(r, name)
	if err != nil {
		noPasskeysHere(w)
		return
	}
	exclude := []protocol.CredentialDescriptor{}
	for _, c := range user.WebAuthnCredentials() {
		exclude = append(exclude, c.Descriptor())
	}
	options, ceremony, err := rp.BeginRegistration(user,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{ResidentKey: protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired}),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation), webauthn.WithExclusions(exclude))
	if err != nil {
		fail(w, http.StatusBadRequest, "passkey", err.Error())
		return
	}
	ticket := s.openStep(&secondStep{purpose: "passkey-add", uid: p.UID, ceremony: ceremony, name: name})
	writeJSON(w, http.StatusOK, map[string]any{"ticket": ticket, "options": options})
}

// addPasskey keeps the passkey a person's device made, at the name it was made at.
func (s *Server) addPasskey(w http.ResponseWriter, r *http.Request, p *Principal) {
	var body struct {
		Ticket     string          `json:"ticket"`
		Credential json.RawMessage `json:"credential"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	st, done, ok := s.stepFor(body.Ticket, "passkey-add")
	if !ok || st.uid != p.UID || passkeyName(r) != st.name {
		fail(w, http.StatusBadRequest, "expired", "start again")
		return
	}
	done()
	person, err := s.Store.PersonByUID(p.UID)
	if err != nil {
		s.failStore(w, err)
		return
	}
	user, err := s.passkeyUserAt(person, st.name)
	if err != nil {
		s.failStore(w, err)
		return
	}
	rp, err := relyingParty(r, st.name)
	if err != nil {
		noPasskeysHere(w)
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBody(bytes.NewReader(body.Credential))
	if err != nil {
		fail(w, http.StatusBadRequest, "passkey", "that isn't a passkey")
		return
	}
	credential, err := rp.CreateCredential(user, *st.ceremony, parsed)
	if err != nil {
		fail(w, http.StatusBadRequest, "passkey", "that passkey didn't check out")
		return
	}
	kept := keptCredential(*credential)
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), p.UID, "two-step",
		"passkey added at "+st.name, p.Device, "ok"
	key, err := s.Store.AddPasskey(store.Passkey{UserID: p.UserID, CredentialID: base64.RawURLEncoding.EncodeToString(credential.ID),
		Name: st.name, Credential: kept, Device: deviceWords(r.UserAgent())}, entry)
	if errors.Is(err, store.ErrExists) {
		fail(w, http.StatusConflict, "exists", "that passkey is here already")
		return
	}
	if err != nil {
		s.failStore(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, key)
}

// keptCredential is what's kept of a passkey: what signing in with it reads (its id, public key, flags, the
// authenticator's model and sign count, its transports and attestation format), not what its registration sent, such
// as the attestation object, the client's data or the extensions' results. Its name, the browser's words and the dates
// are the store's.
func keptCredential(credential webauthn.Credential) string {
	credential.Attestation = webauthn.CredentialAttestation{}
	credential.Extensions = webauthn.CredentialExtensions{}
	kept, _ := json.Marshal(credential)
	return string(kept)
}

// removePasskey takes one of a person's own passkeys away.
func (s *Server) removePasskey(w http.ResponseWriter, r *http.Request, p *Principal) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, "not-found", "no such passkey")
		return
	}
	entry := s.accountEntry(r)
	entry.Actor, entry.Person, entry.Action, entry.Target, entry.Device, entry.Result = p.Actor(), p.UID, "two-step",
		"passkey removed", p.Device, "ok"
	if err := s.Store.RemovePasskey(p.UserID, id, entry); errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not-found", "no such passkey")
		return
	} else if err != nil {
		s.failStore(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// passkeyOptions starts a sign-in by passkey at the name the page is at: any of the node's passkeys there, which the
// browser offers as the username field's autofill.
func (s *Server) passkeyOptions(w http.ResponseWriter, r *http.Request) {
	name := passkeyName(r)
	if name == "" {
		noPasskeysHere(w)
		return
	}
	rp, err := relyingParty(r, name)
	if err != nil {
		noPasskeysHere(w)
		return
	}
	options, ceremony, err := rp.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		fail(w, http.StatusBadRequest, "passkey", err.Error())
		return
	}
	ticket := s.openStep(&secondStep{purpose: "passkey", kind: kindBrowser, ceremony: ceremony, name: name})
	writeJSON(w, http.StatusOK, map[string]any{"ticket": ticket, "options": options})
}

// signInPasskey signs a browser in with a passkey: both steps in one, as the device checked the person.
func (s *Server) signInPasskey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ticket     string          `json:"ticket"`
		Credential json.RawMessage `json:"credential"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	st, done, ok := s.stepFor(body.Ticket, "passkey")
	if !ok || passkeyName(r) != st.name {
		fail(w, http.StatusUnauthorized, "expired", "sign in again")
		return
	}
	done()
	if !s.throttle.Allow("passkey:" + source(r)) {
		fail(w, http.StatusTooManyRequests, "throttled", "too many attempts; wait and try again")
		return
	}
	refuse := func() {
		s.throttle.Fail("passkey:" + source(r))
		a := s.accountEntry(r)
		a.Action, a.Target, a.Result = "sign-in", "passkey", "refused"
		s.Store.AddAudit(a)
		fail(w, http.StatusUnauthorized, "bad-passkey", "that passkey isn't one of this node's")
	}
	rp, err := relyingParty(r, st.name)
	if err != nil {
		noPasskeysHere(w)
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBody(bytes.NewReader(body.Credential))
	if err != nil {
		refuse()
		return
	}
	var key store.Passkey
	user, credential, err := rp.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		found, err := s.Store.PasskeyByCredential(base64.RawURLEncoding.EncodeToString(rawID), st.name)
		if err != nil {
			return nil, err
		}
		person, err := s.Store.PersonByUID(string(userHandle))
		if err != nil || person.ID != found.UserID {
			return nil, store.ErrNotFound
		}
		key = found
		return s.passkeyUserAt(person, st.name)
	}, *st.ceremony, parsed)
	if err != nil {
		refuse()
		return
	}
	person := user.(passkeyUser).person
	if err := s.Store.UsePasskey(key.ID, keptCredential(*credential)); err != nil {
		s.failStore(w, err)
		return
	}
	s.throttle.Reset("passkey:" + source(r))
	s.finishSignIn(w, r, person, kindBrowser, "passkey")
}

// beforeTwoStep is what someone who must set up two-step sign-in may do first: what someone who must choose a
// password may, and setting up their authenticator.
func beforeTwoStep(r *http.Request) bool {
	switch r.Method + " " + r.URL.Path {
	case "GET /_patai/api/two-step", "POST /_patai/api/two-step/authenticator", "POST /_patai/api/two-step/authenticator/confirm":
		return true
	}
	return beforePassword(r)
}
