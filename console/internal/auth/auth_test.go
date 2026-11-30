package auth

import (
	"strings"
	"testing"
)

func TestPasswords(t *testing.T) {
	hash := HashPassword("correct horse battery")
	if strings.Contains(hash, "correct") || !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatal(hash)
	}
	if !CheckPassword(hash, "correct horse battery") || CheckPassword(hash, "wrong") || CheckPassword("garbage", "x") {
		t.Fatal("password check is wrong")
	}
}

func TestCodes(t *testing.T) {
	code := NewCode()
	if len(code) != 23 || code != NormalizeCode(strings.ToLower(strings.ReplaceAll(code, "-", ""))) {
		t.Fatal(code)
	}
	if NewCode() == code {
		t.Fatal("codes repeat")
	}
}

func TestThrottle(t *testing.T) {
	th := NewThrottle()
	for range freeAttempts - 1 {
		th.Fail("k")
		if !th.Allow("k") {
			t.Fatal("throttled too soon")
		}
	}
	th.Fail("k")
	if th.Allow("k") || !th.Allow("other") {
		t.Fatal("throttle is wrong")
	}
	th.Reset("k")
	if !th.Allow("k") {
		t.Fatal("reset didn't clear")
	}
}
