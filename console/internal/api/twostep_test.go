package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"patai/console/internal/sealing"
	"patai/console/internal/store"
)

func TestCodesAreRFC6238s(t *testing.T) {
	// RFC 6238's SHA-1 vectors, to their last 6 digits.
	secret := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if got := totpAt(secret, at/totpPeriod); got != want {
			t.Fatalf("at %d: %s, want %s", at, got, want)
		}
	}
	for typed, want := range map[string]string{"123 456": "123456", "123-456": "123456", "12345": "", "12345a": ""} {
		if got, _ := typedCode(typed); got != want {
			t.Fatalf("%q: %q", typed, got)
		}
	}
}

// authenticator sets up someone's authenticator from their session, and gives its secret and any recovery codes.
func authenticator(t *testing.T, r *rig, cookie string) ([]byte, []string) {
	t.Helper()
	w := r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{"current_password": password}, opts{cookie: cookie})
	want(t, w, 200)
	var started struct{ Secret, URI string }
	json.Unmarshal(w.Body.Bytes(), &started)
	if !strings.HasPrefix(started.URI, "otpauth://totp/patai:") || !strings.Contains(started.URI, "secret="+started.Secret) ||
		!strings.Contains(started.URI, "issuer=patai") {
		t.Fatalf("%s", started.URI)
	}
	secret, err := base32NoPad.DecodeString(started.Secret)
	if err != nil || len(secret) != 20 {
		t.Fatalf("%v %d", err, len(secret))
	}
	// Nothing changes until its first code.
	want(t, r.do("POST", "/_patai/api/two-step/authenticator/confirm", map[string]string{"code": "000000"}, opts{cookie: cookie}), 400)
	w = r.do("POST", "/_patai/api/two-step/authenticator/confirm", map[string]string{"code": totpAt(secret, stepAt(clock()))},
		opts{cookie: cookie})
	want(t, w, 200)
	var on struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	json.Unmarshal(w.Body.Bytes(), &on)
	return secret, on.RecoveryCodes
}

// signInWith signs a browser in by password and code, and gives its cookie, or the answer that refused it.
func signInWith(t *testing.T, r *rig, name, code string, recovery bool) (string, *httpRecorder) {
	t.Helper()
	w := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": name, "password": password}, opts{})
	want(t, w, 200)
	var asked struct {
		SecondStep string `json:"second_step"`
		Ticket     string
	}
	json.Unmarshal(w.Body.Bytes(), &asked)
	if asked.SecondStep != "code" || asked.Ticket == "" || strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
		t.Fatalf("no second step: %s", w.Body.String())
	}
	body := map[string]string{"ticket": asked.Ticket, "code": code}
	if recovery {
		body = map[string]string{"ticket": asked.Ticket, "recovery_code": code}
	}
	w = r.do("POST", "/_patai/api/sign-in/code", body, opts{})
	if w.Code != 200 {
		return "", w
	}
	return cookieOf(t, w), w
}

type httpRecorder = httptest.ResponseRecorder

// signIn signs someone in at the node's page with the rig's password, and gives the browser's cookie.
func (r *rig) signIn(name string) string {
	r.t.Helper()
	w := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": name, "password": password}, opts{})
	want(r.t, w, 200)
	return cookieOf(r.t, w)
}

func TestAnAuthenticatorIsTheSecondStep(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	ben := r.signIn("ben")
	secret, codes := authenticator(t, r, ben)
	if len(codes) != recoveryCodes {
		t.Fatalf("a member gets recovery codes with their authenticator: %v", codes)
	}
	// It's sealed with the node's own key, not kept as it is.
	person, _ := r.s.Store.PersonByUsername("ben")
	a, _ := r.s.Store.AuthenticatorOf(person.ID)
	if !strings.HasPrefix(a.Secret, "sealed1.") || strings.Contains(a.Secret, base32NoPad.EncodeToString(secret)) {
		t.Fatalf("not sealed: %q", a.Secret)
	}

	// A password alone is no longer a sign-in, and a code works once.
	now := stepAt(clock())
	used := totpAt(secret, now)
	if _, w := signInWith(t, r, "ben", used, false); w.Code != 401 {
		t.Fatalf("the code the authenticator was turned on with worked again: %d", w.Code)
	}
	// The code step says so before the code, where it's typed.
	asked := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{})
	if !strings.Contains(asked.Body.String(), `"wrong_codes":1`) {
		t.Fatalf("the code step doesn't say: %s", asked.Body.String())
	}
	cookie, w := signInWith(t, r, "ben", totpAt(secret, now+1), false)
	if cookie == "" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"wrong_codes":1`) {
		t.Fatalf("not told of the wrong code: %s", w.Body.String())
	}
	devices := r.do("GET", "/_patai/api/devices", nil, opts{cookie: cookie})
	want(t, devices, 200)
	if !strings.Contains(devices.Body.String(), `"how":"password and code"`) {
		t.Fatalf("%s", devices.Body.String())
	}

	// A recovery code takes the code's place, once, and Account then asks to set the authenticator up again.
	cookie, w = signInWith(t, r, "ben", codes[0], true)
	if cookie == "" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if _, w := signInWith(t, r, "ben", codes[0], true); w.Code != 401 {
		t.Fatalf("a recovery code worked twice: %d", w.Code)
	}
	status := r.do("GET", "/_patai/api/two-step", nil, opts{cookie: cookie})
	want(t, status, 200)
	if !strings.Contains(status.Body.String(), `"set_up_again":true`) || !strings.Contains(status.Body.String(), `"recovery_codes_left":7`) {
		t.Fatalf("%s", status.Body.String())
	}

	// A ticket is for its own step, and runs out.
	want(t, r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": "made-up", "code": "123456"}, opts{}), 401)

	// Turning it off takes the password.
	want(t, r.do("DELETE", "/_patai/api/two-step/authenticator", map[string]string{"current_password": "wrong one"}, opts{cookie: cookie}), 403)
	want(t, r.do("DELETE", "/_patai/api/two-step/authenticator", map[string]string{"current_password": password}, opts{cookie: cookie}), 204)
	want(t, r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{}), 200)
	if r.s.hasCodes(person) {
		t.Fatal("still on")
	}
	// A member's recovery codes went with it, and turning it on again gives new ones.
	if left, _ := r.s.Store.RecoveryCodesLeft(person.ID); left != 0 || r.s.Store.HadRecoveryCodes(person.UID) {
		t.Fatalf("%d codes left", left)
	}
	if unseen, _ := r.s.Store.UnseenWrongCodes(person.ID); unseen != 0 {
		t.Fatalf("%d wrong codes kept", unseen)
	}
	want(t, r.do("POST", "/_patai/api/recover", map[string]string{"username": "ben", "code": codes[1], "password": "another fine password"}, opts{}), 403)
	if _, again := authenticator(t, r, r.signIn("ben")); len(again) != recoveryCodes {
		t.Fatalf("no new codes: %v", again)
	}
}

func TestSettingUpAnAuthenticatorTakesThePassword(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	ben := r.signIn("ben")
	// A signed-in browser alone can't put its own authenticator in (and get recovery codes to set a password with).
	want(t, r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{}, opts{cookie: ben}), 403)
	want(t, r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{"current_password": "wrong one"}, opts{cookie: ben}), 403)
	want(t, r.do("POST", "/_patai/api/two-step/authenticator/confirm", map[string]string{"code": "123456"}, opts{cookie: ben}), 409)

	// Required of everyone: right after the sign-in that asks for it, set-up takes nothing more.
	authenticator(t, r, owner)
	want(t, r.do("PUT", "/api/v1/two-step", map[string]string{"required": "everyone", "current_password": password}, opts{cookie: owner}), 200)
	fresh := r.signIn("ben")
	want(t, r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{}, opts{cookie: fresh}), 200)
	// A browser signed in before it was required, or minutes ago, gives the password.
	later := clock().Add(stepLife + time.Minute)
	clock = func() time.Time { return later }
	want(t, r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{}, opts{cookie: fresh}), 403)
	want(t, r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{}, opts{cookie: ben}), 403)
	want(t, r.do("POST", "/_patai/api/two-step/authenticator", map[string]any{"current_password": password}, opts{cookie: fresh}), 200)
}

func TestARecoveryCodeTakesTheAuthenticatorToo(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, codes := r.claim()
	// The new password is the rig's again, which setting the authenticator up takes.
	recoverWith := func(body map[string]string) *httpRecorder {
		body["username"], body["password"] = "ada", password
		return r.do("POST", "/_patai/api/recover", body, opts{})
	}
	// Without an authenticator, an owner's code alone sets a password, and signs the browser in.
	w := recoverWith(map[string]string{"code": codes[0]})
	want(t, w, 200)
	cookie := cookieOf(t, w)
	want(t, r.do("GET", "/api/v1/status", nil, opts{cookie: owner}), 401)
	devices := r.do("GET", "/_patai/api/devices", nil, opts{cookie: cookie})
	if !strings.Contains(devices.Body.String(), `"how":"recovery code"`) {
		t.Fatalf("%s", devices.Body.String())
	}

	// With one, a code is no way in alone: the authenticator's code, or a second recovery code for a lost phone.
	secret, _ := authenticator(t, r, cookie)
	ada, _ := r.s.Store.PersonByUsername("ada")
	w = recoverWith(map[string]string{"code": codes[1]})
	want(t, w, 401)
	if !strings.Contains(w.Body.String(), "second-step") {
		t.Fatalf("%s", w.Body.String())
	}
	if left, _ := r.s.Store.RecoveryCodesLeft(ada.ID); left != 7 {
		t.Fatalf("asking spent a code: %d left", left)
	}
	want(t, recoverWith(map[string]string{"code": "AAAAA-AAAAA-AAAAA-AAAAA", "authenticator_code": totpAt(secret, stepAt(clock())+1)}), 403)
	want(t, recoverWith(map[string]string{"code": codes[1], "authenticator_code": "000000"}), 401)
	want(t, recoverWith(map[string]string{"code": codes[1], "second_code": codes[1]}), 401)
	w = recoverWith(map[string]string{"code": codes[1], "authenticator_code": totpAt(secret, stepAt(clock())+1)})
	want(t, w, 200)
	devices = r.do("GET", "/_patai/api/devices", nil, opts{cookie: cookieOf(t, w)})
	if !strings.Contains(devices.Body.String(), `"how":"recovery code and code"`) {
		t.Fatalf("%s", devices.Body.String())
	}
	w = recoverWith(map[string]string{"code": codes[2], "second_code": codes[3]})
	want(t, w, 200)
	status := r.do("GET", "/_patai/api/two-step", nil, opts{cookie: cookieOf(t, w)})
	if !strings.Contains(status.Body.String(), `"set_up_again":true`) || !strings.Contains(status.Body.String(), `"recovery_codes_left":4`) {
		t.Fatalf("%s", status.Body.String())
	}
	want(t, recoverWith(map[string]string{"code": codes[2], "second_code": codes[4]}), 403)
}

func TestCodesStayOnWhenTheNodesKeyCantBeRead(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	secret, codes := authenticator(t, r, r.signIn("ben"))
	// The key's file damaged: nobody with an authenticator signs in by password alone, or by password and code.
	key := filepath.Join(r.s.Store.Dir(), sealing.Name)
	if err := os.WriteFile(key, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.s.sealing.key = nil
	want(t, r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{}), 503)
	want(t, r.do("POST", "/api/v1/session", map[string]string{"name": "ben", "password": password,
		"code": totpAt(secret, stepAt(clock())+1)}, opts{}), 503)
	recover := map[string]string{"username": "ben", "code": codes[0], "password": "another fine password"}
	want(t, r.do("POST", "/_patai/api/recover", recover, opts{}), 401)
	recover["authenticator_code"] = totpAt(secret, stepAt(clock())+1)
	want(t, r.do("POST", "/_patai/api/recover", recover, opts{}), 503)
	// Owners still see it on, and someone without one signs in as before.
	list := r.do("GET", "/api/v1/people", nil, opts{cookie: owner})
	person, _ := r.s.Store.PersonByUsername("ben")
	if !strings.Contains(list.Body.String(), `"`+person.UID+`":{"authenticator":true`) {
		t.Fatalf("%s", list.Body.String())
	}
	want(t, r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ada", "password": password}, opts{}), 200)
}

func TestWrongCodesWaitForEachPerson(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	secret, _ := authenticator(t, r, r.signIn("ben"))
	for i := range 5 {
		if _, w := signInWith(t, r, "ben", "000000", false); w.Code != 401 {
			t.Fatalf("try %d: %d", i, w.Code)
		}
	}
	// From another address, with the right code, it still waits: the count is the person's.
	w := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{remote: "10.9.9.9"})
	want(t, w, 200)
	var asked struct{ Ticket string }
	json.Unmarshal(w.Body.Bytes(), &asked)
	w = r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": asked.Ticket, "code": totpAt(secret, stepAt(clock())+1)},
		opts{remote: "10.9.9.9"})
	want(t, w, 429)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	// The trail has the wrong codes once an hour, not each.
	entries := 0
	trail, _ := r.s.Store.AuditList(500, 0)
	for _, e := range trail {
		if e.Result == "wrong code" {
			entries++
		}
	}
	if entries != 1 {
		t.Fatalf("%d trail entries", entries)
	}
}

func TestACodeFindsTheClockWhenItIsntSynced(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	secret, _ := authenticator(t, r, r.signIn("ben"))
	// The node's clock is 8 hours behind the phone's, after a power cut with no battery and no internet.
	ahead := int64(8 * 3600 / totpPeriod)
	now := stepAt(clock())
	if _, w := signInWith(t, r, "ben", totpAt(secret, now+ahead), false); w.Code != 401 {
		t.Fatalf("a code 8 hours off worked on a synced clock: %d", w.Code)
	}
	clockSays(r, `{"synced":false,"set":null}`)
	ticket := func() string {
		w := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{})
		var asked struct{ Ticket string }
		json.Unmarshal(w.Body.Bytes(), &asked)
		return asked.Ticket
	}
	// The code the phone shows now is found 8 hours away, and the one after it is asked for.
	first := ticket()
	w := r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": first, "code": totpAt(secret, now+ahead)}, opts{})
	want(t, w, 200)
	if !strings.Contains(w.Body.String(), `"second_step":"next_code"`) {
		t.Fatalf("%s", w.Body.String())
	}
	// One that isn't the next is refused.
	want(t, r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": first, "next_code": totpAt(secret, now+ahead+9)}, opts{}), 401)
	second := ticket()
	want(t, r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": second, "code": totpAt(secret, now+ahead)}, opts{}), 200)
	w = r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": second, "next_code": totpAt(secret, now+ahead+1)}, opts{})
	want(t, w, 200)
	if !strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
		t.Fatalf("not signed in: %s", w.Body.String())
	}
	// The offset is kept for ben while the clock isn't synced, and a code still works once.
	person, _ := r.s.Store.PersonByUsername("ben")
	if a, _ := r.s.Store.AuthenticatorOf(person.ID); a.Offset != ahead {
		t.Fatalf("offset %d, want %d", a.Offset, ahead)
	}
	// Spent, it signs nobody in. While the clock isn't synced the node looks for a code 30 days either side, so a
	// spent one can match another step by chance, about one time in twenty, and the node asks for the next code: that's
	// no sign-in either.
	third := ticket()
	w = r.do("POST", "/_patai/api/sign-in/code", map[string]string{"ticket": third, "code": totpAt(secret, now+ahead+1)}, opts{})
	if strings.Contains(w.Header().Get("Set-Cookie"), sessionCookie) {
		t.Fatalf("a code worked twice: %d %s", w.Code, w.Body.String())
	}
	if w.Code != 401 && !(w.Code == 200 && strings.Contains(w.Body.String(), `"second_step":"next_code"`)) {
		t.Fatalf("a spent code: %d %s", w.Code, w.Body.String())
	}
}

func TestOwnersCanRequireAnAuthenticator(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	ben := r.signIn("ben")
	phone := r.signInPhone("ben", password)
	want(t, r.do("PUT", "/api/v1/two-step", map[string]string{"required": "everyone", "current_password": password}, opts{cookie: owner}), 409)
	authenticator(t, r, owner)
	want(t, r.do("PUT", "/api/v1/two-step", map[string]string{"required": "nobody", "current_password": password}, opts{cookie: owner}), 400)
	want(t, r.do("PUT", "/api/v1/two-step", map[string]string{"required": "everyone", "current_password": password}, opts{cookie: ben}), 403)
	want(t, r.do("PUT", "/api/v1/two-step", map[string]string{"required": "everyone", "current_password": password}, opts{cookie: owner}), 200)

	// ben's browser: setting it up first, before anything else.
	w := r.do("GET", "/_patai/api/devices", nil, opts{cookie: ben})
	want(t, w, 403)
	if !strings.Contains(w.Body.String(), "set-up-two-step") {
		t.Fatalf("%s", w.Body.String())
	}
	for _, path := range []string{"/_patai/api/me", "/api/v1/session"} {
		w := r.do("GET", path, nil, opts{cookie: ben})
		want(t, w, 200)
		if !strings.Contains(w.Body.String(), `"two_step_setup":true`) {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
	}
	// Owners see whose is on, and what's required.
	list := r.do("GET", "/api/v1/people", nil, opts{cookie: owner})
	want(t, list, 200)
	var listed struct {
		People   []store.Person
		TwoStep  map[string]struct{ Authenticator bool } `json:"two_step"`
		Required string
	}
	json.Unmarshal(list.Body.Bytes(), &listed)
	adaNow, _ := r.s.Store.PersonByUsername("ada")
	benNow, _ := r.s.Store.PersonByUsername("ben")
	if listed.Required != "everyone" || !listed.TwoStep[adaNow.UID].Authenticator || listed.TwoStep[benNow.UID].Authenticator {
		t.Fatalf("%s", list.Body.String())
	}
	status := r.do("GET", "/_patai/api/two-step", nil, opts{cookie: ben})
	want(t, status, 200)
	if !strings.Contains(status.Body.String(), `"set_up_needed":true`) || !strings.Contains(status.Body.String(), `"required":true`) {
		t.Fatalf("%s", status.Body.String())
	}
	// A sign-in says so; a phone already signed in stays; a phone's new sign-in is refused until it's set up.
	signed := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{})
	want(t, signed, 200)
	if !strings.Contains(signed.Body.String(), `"two_step_setup":true`) {
		t.Fatalf("%s", signed.Body.String())
	}
	want(t, r.do("GET", "/_patai/api/devices", nil, opts{bearer: phone, noOrigin: true}), 200)
	refused := r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password},
		opts{noOrigin: true, headers: map[string]string{"User-Agent": "patai-ios/1.0 (iPhone; iOS 26.1)"}})
	want(t, refused, 403)
	if !strings.Contains(refused.Body.String(), "two-step-setup") {
		t.Fatalf("%s", refused.Body.String())
	}
	secret, _ := authenticator(t, r, ben)
	want(t, r.do("GET", "/_patai/api/devices", nil, opts{cookie: ben}), 200)
	// Required, it can't be turned off.
	want(t, r.do("DELETE", "/_patai/api/two-step/authenticator", map[string]string{"current_password": password}, opts{cookie: ben}), 409)

	// An owner's reset, for a lost phone: everything of it goes, and ben is signed out everywhere.
	people, _ := r.s.Store.PersonByUsername("ben")
	want(t, r.do("DELETE", "/api/v1/people/"+people.UID+"/two-step", map[string]string{"current_password": password}, opts{cookie: ben}), 403)
	ada, _ := r.s.Store.PersonByUsername("ada")
	want(t, r.do("DELETE", "/api/v1/people/"+ada.UID+"/two-step", map[string]string{"current_password": password}, opts{cookie: owner}), 409)
	want(t, r.do("DELETE", "/api/v1/people/"+people.UID+"/two-step", map[string]string{"current_password": password}, opts{cookie: owner}), 204)
	want(t, r.do("GET", "/_patai/api/me", nil, opts{cookie: ben}), 401)
	want(t, r.do("GET", "/_patai/api/me", nil, opts{bearer: phone, noOrigin: true}), 401)
	if r.s.hasCodes(people) {
		t.Fatal("still on")
	}
	if left, _ := r.s.Store.RecoveryCodesLeft(people.ID); left != 0 {
		t.Fatalf("%d codes left", left)
	}
	_ = secret
	// And, required, they set it up again at their next sign-in.
	signed = r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{})
	if !strings.Contains(signed.Body.String(), `"two_step_setup":true`) {
		t.Fatalf("%s", signed.Body.String())
	}
}

func TestARestoreOntoOtherHardwareTurnsCodesOff(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	authenticator(t, r, r.signIn("ben"))
	person, _ := r.s.Store.PersonByUsername("ben")
	if !r.s.hasCodes(person) {
		t.Fatal("not on")
	}
	// Another unit's key: what was sealed doesn't open, so a password is a sign-in again.
	key := filepath.Join(r.s.Store.Dir(), sealing.Name)
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	r.s.sealing.key = nil
	if r.s.hasCodes(person) {
		t.Fatal("opened with another key")
	}
	want(t, r.do("POST", "/_patai/api/sign-in", map[string]string{"username": "ben", "password": password}, opts{}), 200)
}

func TestTheConsolesOwnSignInTakesTheCodeToo(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	secret, _ := authenticator(t, r, owner)
	w := r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password}, opts{})
	want(t, w, 401)
	if !strings.Contains(w.Body.String(), "second-step") {
		t.Fatalf("%s", w.Body.String())
	}
	want(t, r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password, "code": "000000"}, opts{}), 401)
	w = r.do("POST", "/api/v1/session", map[string]string{"name": "ada", "password": password,
		"code": totpAt(secret, stepAt(clock())+1)}, opts{})
	want(t, w, 200)
	cookieOf(t, w)
}

var _ = http.StatusOK

// clockSays is what the node's root helper says of its clock.
func clockSays(r *rig, status string) {
	if r.rootd.outputs == nil {
		r.rootd.outputs = map[string]string{}
	}
	r.rootd.outputs["clock-status"] = status
}

// still holds the time codes are checked at in the middle of a step, so a test's codes and the node's agree.
func still(t *testing.T) {
	at := time.Unix(stepAt(time.Now())*totpPeriod+totpPeriod/2, 0)
	clock = func() time.Time { return at }
	t.Cleanup(func() { clock = time.Now })
}
