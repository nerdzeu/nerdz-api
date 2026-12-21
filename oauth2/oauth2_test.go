package oauth2_test

import (
	"testing"
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/oauth2"
)

func TestAuthorizedCode(t *testing.T) {
	user := &nerdz.User{Counter: 1, Password: "$2a$07$hash"}
	now := time.Unix(1800000000, 0)
	expires := now.Add(10 * time.Minute).Unix()
	code := oauth2.AuthorizedCode(user, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", expires)

	// the website (User::authorizedCode in nerdz.eu) signs the same string: keep the two in step
	// (hash_hmac('sha256', "1|14|https://app.example/cb?a=1&b=2|base:read profile:write|1800000600", '$2a$07$hash'))
	const php = "1800000600.0b3193327e0b353cc50ca2f58997bccb2d23a8cd97e26c93072d52bcc479998f"
	if code != php {
		t.Fatalf("got %s, the website signs %s", code, php)
	}

	valid := func(code string, user *nerdz.User, client, redirect, scope string, at time.Time) bool {
		return oauth2.ValidAuthorizedCode(code, user, client, redirect, scope, at)
	}
	if !valid(code, user, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now) {
		t.Fatal("the code of the request is not valid")
	}
	for name, ok := range map[string]bool{
		"other client":   valid(code, user, "15", "https://app.example/cb?a=1&b=2", "base:read profile:write", now),
		"other redirect": valid(code, user, "14", "https://evil.example/cb", "base:read profile:write", now),
		"other scope":    valid(code, user, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write pms:write", now),
		"other user":     valid(code, &nerdz.User{Counter: 2, Password: user.Password}, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now),
		"other password": valid(code, &nerdz.User{Counter: 1, Password: "$2a$07$other"}, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now),
		"expired":        valid(code, user, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now.Add(11*time.Minute)),
		"no password":    valid(code, &nerdz.User{Counter: 1}, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now),
		"garbage":        valid("x", user, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now),
		"empty":          valid("", user, "14", "https://app.example/cb?a=1&b=2", "base:read profile:write", now),
	} {
		if ok {
			t.Errorf("%s: accepted", name)
		}
	}

	// an expiry further than the TTL (a code signed to last forever) is refused
	far := oauth2.AuthorizedCode(user, "14", "https://app.example/cb", "base:read", now.Add(24*time.Hour).Unix())
	if valid(far, user, "14", "https://app.example/cb", "base:read", now) {
		t.Error("a code expiring after the TTL is accepted")
	}
}
