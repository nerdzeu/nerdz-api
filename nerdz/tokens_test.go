package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/openshift/osin"
)

// The website (OAuth2Test) and the media host check the same value.
func TestHashToken(t *testing.T) {
	const want = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := nerdz.HashToken("abc"); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestStoredTokens(t *testing.T) {
	issue := func(name string, from *osin.AccessData) *osin.AccessData {
		t.Helper()
		data := &osin.AccessData{Client: client2, AccessData: from, AccessToken: "access " + name, RefreshToken: "refresh " + name,
			ExpiresIn: 60, Scope: "profile:read", RedirectUri: "http://localhost/", UserData: me.Counter}
		if err := store.SaveAccess(data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	renew := func(name, refresh string) {
		t.Helper()
		from, err := store.LoadRefresh(refresh)
		if err != nil {
			t.Fatal(err)
		}
		issue(name, from)
	}
	valid := func(name string, want bool) {
		t.Helper()
		if _, err := store.LoadAccess("access " + name); (err == nil) != want {
			t.Errorf("access %s: %v", name, err)
		}
		if _, err := store.LoadRefresh("refresh " + name); (err == nil) != want {
			t.Errorf("refresh %s: %v", name, err)
		}
	}

	issue("1", nil)
	if n := count(t, `SELECT count(*) FROM oauth2_access a, oauth2_refresh r WHERE a.access_token LIKE 'access %' OR r.token LIKE 'refresh %'`); n != 0 {
		t.Error("the tokens are stored as they are")
	}
	valid("1", true)
	// who reads the database can't use what is there
	if _, err := store.LoadAccess(nerdz.HashToken("access 1")); err == nil {
		t.Error("the hash of an access token is accepted as a token")
	}
	if _, err := store.LoadRefresh(nerdz.HashToken("refresh 1")); err == nil {
		t.Error("the hash of a refresh token is accepted as a token")
	}

	// the tokens renewed stay until their successors are renewed: the answer may be lost
	renew("2", "refresh 1")
	valid("1", true)
	renew("2 again", "refresh 1")
	valid("1", true)
	renew("3", "refresh 2 again")
	valid("1", false)
	valid("2 again", true)
	valid("3", true)

	// the tokens issued before the hashes, until the migration
	execute(t, `UPDATE oauth2_access SET access_token = 'access 3' WHERE access_token = $1`, nerdz.HashToken("access 3"))
	execute(t, `UPDATE oauth2_refresh SET token = 'refresh 3' WHERE token = $1`, nerdz.HashToken("refresh 3"))
	valid("3", true)
	renew("4", "refresh 3")
	valid("4", true)
	if err := store.Revoke("refresh 3"); err != nil {
		t.Fatal(err)
	}
	valid("3", false)
	if err := store.Revoke("access 4"); err != nil {
		t.Fatal(err)
	}
	valid("4", false)
}

func TestClientScopes(t *testing.T) {
	client := &nerdz.OAuth2Client{Scope: "messages:read profile:read,write"}
	for scope, ok := range map[string]bool{
		"profile:read,write": true, "profile_comments:read messages:read": true,
		"messages:write": false, "profile:read pms:read": false, "base:read": false,
	} {
		if err := client.AllowsScope(scope); (err == nil) != ok {
			t.Errorf("%s: %v", scope, err)
		}
	}
}

// The new tokens are saved: when the old ones can't be deleted, the client gets the new ones anyway
func TestRenewWithoutCleanup(t *testing.T) {
	execute(t, `CREATE FUNCTION keep_tokens() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'kept'; END $$`)
	execute(t, `CREATE TRIGGER keep_tokens BEFORE DELETE ON oauth2_access FOR EACH ROW EXECUTE FUNCTION keep_tokens()`)
	t.Cleanup(func() { execute(t, `DROP FUNCTION keep_tokens() CASCADE`) })
	var from *osin.AccessData
	for _, name := range []string{"k1", "k2", "k3"} {
		data := &osin.AccessData{Client: client2, AccessData: from, AccessToken: name, RefreshToken: "r" + name,
			ExpiresIn: 60, Scope: "profile:read", RedirectUri: "http://localhost/", UserData: me.Counter}
		if err := store.SaveAccess(data); err != nil {
			t.Fatalf("%s: %s", name, err)
		}
		var err error
		if from, err = store.LoadRefresh("r" + name); err != nil {
			t.Fatal(err)
		}
	}
}
