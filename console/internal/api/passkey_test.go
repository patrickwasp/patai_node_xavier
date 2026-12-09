package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"

	"patai/console/internal/store"
)

// softKey is a passkey on a software authenticator, as a phone or a password manager keeps one: it checks the person
// (user verification), makes the credential, and signs each sign-in with a count that goes up.
type softKey struct {
	t      *testing.T
	key    *ecdsa.PrivateKey
	id     []byte
	user   []byte
	rpID   string
	origin string
	count  uint32
}

var rawURL = base64.RawURLEncoding

func newSoftKey(t *testing.T, rpID string) *softKey {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	id := make([]byte, 16)
	rand.Read(id)
	return &softKey{t: t, key: key, id: id, rpID: rpID, origin: "https://" + rpID}
}

func (k *softKey) clientData(kind, challenge string) []byte {
	data, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": k.origin, "crossOrigin": false})
	return data
}

// create answers a page's navigator.credentials.create with the node's options.
func (k *softKey) create(options json.RawMessage) map[string]any {
	k.t.Helper()
	var o struct {
		PublicKey struct {
			Challenge string
			RP        struct{ ID string }
			User      struct{ ID string }
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(options, &o); err != nil || o.PublicKey.RP.ID != k.rpID {
		k.t.Fatalf("options %s: %v", options, err)
	}
	k.user, _ = rawURL.DecodeString(o.PublicKey.User.ID)
	x, y := k.key.PublicKey.X.FillBytes(make([]byte, 32)), k.key.PublicKey.Y.FillBytes(make([]byte, 32))
	cose, _ := webauthncbor.Marshal(webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{KeyType: 2, Algorithm: -7}, Curve: 1, XCoord: x, YCoord: y})
	rp := sha256.Sum256([]byte(k.rpID))
	auth := append(rp[:], 0x45, 0, 0, 0, 0) // user present, verified, with its credential
	auth = append(auth, make([]byte, 16)...)
	auth = binary.BigEndian.AppendUint16(auth, uint16(len(k.id)))
	auth = append(append(auth, k.id...), cose...)
	object, _ := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": auth})
	return map[string]any{"id": rawURL.EncodeToString(k.id), "rawId": rawURL.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{"clientDataJSON": rawURL.EncodeToString(k.clientData("webauthn.create", o.PublicKey.Challenge)),
			"attestationObject": rawURL.EncodeToString(object), "transports": []string{"internal"}},
		"clientExtensionResults": map[string]any{}, "authenticatorAttachment": "platform"}
}

// get answers a page's navigator.credentials.get, signing the node's challenge.
func (k *softKey) get(options json.RawMessage) map[string]any {
	k.t.Helper()
	var o struct {
		PublicKey struct{ Challenge string } `json:"publicKey"`
	}
	json.Unmarshal(options, &o)
	k.count++
	rp := sha256.Sum256([]byte(k.rpID))
	auth := binary.BigEndian.AppendUint32(append(rp[:], 0x05), k.count) // user present and verified
	client := k.clientData("webauthn.get", o.PublicKey.Challenge)
	hash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, auth...), hash[:]...))
	signature, _ := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	return map[string]any{"id": rawURL.EncodeToString(k.id), "rawId": rawURL.EncodeToString(k.id), "type": "public-key",
		"response": map[string]any{"clientDataJSON": rawURL.EncodeToString(client), "authenticatorData": rawURL.EncodeToString(auth),
			"signature": rawURL.EncodeToString(signature), "userHandle": rawURL.EncodeToString(k.user)},
		"clientExtensionResults": map[string]any{}, "authenticatorAttachment": "platform"}
}

type ceremony struct {
	Ticket  string          `json:"ticket"`
	Options json.RawMessage `json:"options"`
}

func TestPasskeysWorkAtTrustedNamesOnly(t *testing.T) {
	r := newRig(t)
	still(t)
	clockSays(r, `{"synced":true}`)
	owner, _ := r.claim()
	r.person(owner, "ben", store.RoleMember)
	ben := r.signIn("ben")
	// Names with a certificate browsers trust: the owner's domain, and the tailnet's.
	const name = "patai.example.com"
	r.s.TLS.SetDomain(name, &tls.Certificate{})
	r.s.TLS.SetTailnet("other.example.com", &tls.Certificate{})

	// Account says where they work.
	names := r.do("GET", "/_patai/api/two-step", nil, opts{cookie: ben, host: "patai-0001.local"})
	if !strings.Contains(names.Body.String(), `"passkey_names":["other.example.com","patai.example.com"]`) ||
		!strings.Contains(names.Body.String(), `"passkeys_here":false`) {
		t.Fatalf("%s", names.Body.String())
	}
	// Not at .local, whose certificate browsers warn about, nor at an address.
	for _, host := range []string{"patai-0001.local", "10.0.0.5", "patai-0001"} {
		w := r.do("POST", "/_patai/api/passkeys/options", map[string]string{"current_password": password}, opts{cookie: ben, host: host})
		want(t, w, 400)
		if !strings.Contains(w.Body.String(), "no-passkeys-here") {
			t.Fatalf("%s: %s", host, w.Body.String())
		}
		want(t, r.do("POST", "/_patai/api/passkey/options", map[string]any{}, opts{host: host}), 400)
	}
	// Adding one takes the password, at the name the page is at.
	want(t, r.do("POST", "/_patai/api/passkeys/options", map[string]string{"current_password": "wrong one"}, opts{cookie: ben, host: name}), 403)
	w := r.do("POST", "/_patai/api/passkeys/options", map[string]string{"current_password": password}, opts{cookie: ben, host: name})
	want(t, w, 200)
	var add ceremony
	json.Unmarshal(w.Body.Bytes(), &add)
	for _, needed := range []string{`"residentKey":"required"`, `"userVerification":"required"`, `"id":"` + name + `"`} {
		if !strings.Contains(string(add.Options), needed) {
			t.Fatalf("options lack %s: %s", needed, add.Options)
		}
	}
	key := newSoftKey(t, name)
	w = r.do("POST", "/_patai/api/passkeys", map[string]any{"ticket": add.Ticket, "credential": key.create(add.Options)},
		opts{cookie: ben, host: name})
	want(t, w, 201)
	if !strings.Contains(w.Body.String(), `"name":"`+name+`"`) {
		t.Fatalf("%s", w.Body.String())
	}
	// A ticket works once.
	want(t, r.do("POST", "/_patai/api/passkeys", map[string]any{"ticket": add.Ticket, "credential": key.create(add.Options)},
		opts{cookie: ben, host: name}), 400)
	// What's kept is what signing in reads: not its registration's attestation, client data or extensions.
	person, _ := r.s.Store.PersonByUsername("ben")
	keptOnly := func(when string) {
		t.Helper()
		keys, err := r.s.Store.PasskeysOf(person.ID)
		if err != nil || len(keys) != 1 {
			t.Fatalf("%v %d", err, len(keys))
		}
		var kept map[string]json.RawMessage
		if err := json.Unmarshal([]byte(keys[0].Credential), &kept); err != nil {
			t.Fatal(err)
		}
		if string(kept["attestation"]) != "{}" || kept["extensions"] != nil || kept["publicKey"] == nil || kept["flags"] == nil {
			t.Fatalf("%s, kept: %s", when, keys[0].Credential)
		}
	}
	keptOnly("added")

	// Signing in by passkey: no username, password or code.
	signIn := func(k *softKey, host string) (int, string) {
		w := r.do("POST", "/_patai/api/passkey/options", map[string]any{}, opts{host: host})
		want(t, w, 200)
		var c ceremony
		json.Unmarshal(w.Body.Bytes(), &c)
		w = r.do("POST", "/_patai/api/passkey", map[string]any{"ticket": c.Ticket, "credential": k.get(c.Options)}, opts{host: host})
		if w.Code != 200 {
			return w.Code, ""
		}
		return w.Code, cookieOf(t, w)
	}
	code, cookie := signIn(key, name)
	if code != 200 {
		t.Fatalf("%d", code)
	}
	devices := r.do("GET", "/_patai/api/devices", nil, opts{cookie: cookie, host: name})
	if !strings.Contains(devices.Body.String(), `"how":"passkey"`) {
		t.Fatalf("%s", devices.Body.String())
	}
	if code, _ := signIn(key, name); code != 200 {
		t.Fatalf("its second sign-in: %d", code)
	}
	keptOnly("used")
	// Another name's page, as another site would ask, doesn't take it.
	other := *key
	other.rpID, other.origin = "other.example.com", "https://other.example.com"
	if code, _ := signIn(&other, "other.example.com"); code != 401 {
		t.Fatalf("at another name: %d", code)
	}
	// A key that isn't the one kept doesn't sign in as ben.
	forged := newSoftKey(t, name)
	forged.id, forged.user = key.id, key.user
	if code, _ := signIn(forged, name); code != 401 {
		t.Fatalf("a forged key: %d", code)
	}
	// Removed, it's gone.
	status := r.do("GET", "/_patai/api/two-step", nil, opts{cookie: ben, host: name})
	var two struct{ Passkeys []store.Passkey }
	json.Unmarshal(status.Body.Bytes(), &two)
	if len(two.Passkeys) != 1 || two.Passkeys[0].UsedAt == nil {
		t.Fatalf("%s", status.Body.String())
	}
	want(t, r.do("DELETE", "/_patai/api/passkeys/"+jsonNumber(two.Passkeys[0].ID), nil, opts{cookie: ben, host: name}), 204)
	if code, _ := signIn(key, name); code != 401 {
		t.Fatalf("a removed passkey: %d", code)
	}
}

func jsonNumber(n int64) string {
	data, _ := json.Marshal(n)
	return string(data)
}
