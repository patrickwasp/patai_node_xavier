package api

import (
	"strings"
	"testing"
)

// The password tier (patai_docs design/node-ui/plan.md, The password, for dangerous actions only; Patrick,
// 2026-12-07): what removes data with no easy undo, or hands out a way in, asks for the password typed for it, and an
// owner's session does everything else with no password.
func TestOnlyDangerousActionsAskForThePassword(t *testing.T) {
	r := newRig(t)
	owner, _ := r.claim()
	sam := r.person(owner, "sam", "member", "ai-api")
	wrong := "not the password"

	asks := []struct {
		method, path string
		body         map[string]any
	}{
		// Removes data, with no easy undo.
		{"POST", "/api/v1/factory-reset", map[string]any{"name": "patai-test"}},
		{"DELETE", "/api/v1/people/" + sam, map[string]any{"username": "sam"}},
		// Hands out a way in.
		{"POST", "/api/v1/people", map[string]any{"username": "kim", "name": "Kim", "role": "member", "apps": []string{}}},
		{"PATCH", "/api/v1/people/" + sam, map[string]any{"role": "owner"}},
		{"POST", "/api/v1/people/" + sam + "/password", map[string]any{}},
		{"POST", "/api/v1/people/" + sam + "/setup-code", map[string]any{}},
		{"POST", "/api/v1/tokens", map[string]any{"name": "script", "scope": "viewer"}},
		{"POST", "/api/v1/keys", map[string]any{"name": "laptop"}},
		{"POST", "/api/v1/ssh-keys", map[string]any{"key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl test"}},
		{"PUT", "/api/v1/clock", map[string]any{"time_ms": 1796700000000}},
		// Sends people's data off the node (Tailscale's logs are tailscale_test's: the rig has no Tailscale).
		{"POST", "/api/v1/support-bundle", map[string]any{}},
		{"PUT", "/api/v1/outside/services/lan/data", map[string]any{"data": "node"}},
	}
	for _, a := range asks {
		// Each is the first try: wrong passwords in a row are throttled, which is another test's.
		r.s.throttle.Reset("confirm:ada")
		a.body["current_password"] = wrong
		w := r.do(a.method, a.path, a.body, opts{cookie: owner})
		if w.Code != 403 || !strings.Contains(w.Body.String(), `"bad-password"`) {
			t.Errorf("%s %s with the wrong password: %d %s", a.method, a.path, w.Code, w.Body.String())
		}
	}

	// Everything else is the session's: no password, and none asked for. (The stand-in for the node's helper can't
	// answer every one, so what's checked is that none is refused for a password.)
	r.rootd.disk = "undecided"
	plain := []struct {
		method, path string
		body         any
	}{
		{"PATCH", "/api/v1/people/" + sam, map[string]any{"apps": []string{}}},
		{"PUT", "/api/v1/power-mode", map[string]any{"mode": 0}},
		{"PUT", "/api/v1/updates/settings", map[string]any{"channel": "", "channel_name": "", "auto_install": true, "auto_restart": false}},
		{"POST", "/api/v1/disk/keep", nil},
		{"POST", "/api/v1/rename", map[string]any{"name": "patai-two"}},
	}
	for i, a := range plain {
		w := r.do(a.method, a.path, a.body, opts{cookie: owner, idem: string(rune('a' + i))})
		if w.Code == 403 || w.Code == 401 || strings.Contains(w.Body.String(), `"bad-password"`) {
			t.Errorf("%s %s without a password: %d %s", a.method, a.path, w.Code, w.Body.String())
		}
	}
}
