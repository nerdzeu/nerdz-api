package router_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// an application gets the scopes it was registered with, not others
func TestAuthorizeScope(t *testing.T) {
	owner := newUser(t, "scope_owner")
	client := sqlID(t, `INSERT INTO oauth2_clients (name, scope, secret, redirect_uri, user_id)
		VALUES ('scope test', 'messages:read', '', 'https://app.example/cb', $1) RETURNING id`, owner)
	t.Cleanup(func() { sqlExec(t, `DELETE FROM oauth2_clients WHERE id = $1`, client) })
	location := func(scope string) string {
		t.Helper()
		res := GETRequest("/v1/oauth2/authorize?"+url.Values{"client_id": {fmt.Sprint(client)}, "response_type": {"code"},
			"redirect_uri": {"https://app.example/cb"}, "scope": {scope}, "state": {"s1"}}.Encode(), "")
		wantStatus(t, scope, res, http.StatusFound)
		return res.Header().Get("Location")
	}
	if l := location("profile_messages:read"); !strings.Contains(l, "/oauth2/authorize.php?") {
		t.Errorf("a registered scope: %s", l)
	}
	l := location("messages:read pms:read")
	if !strings.HasPrefix(l, "https://app.example/cb?") || !strings.Contains(l, "error=invalid_scope") || !strings.Contains(l, "state=s1") {
		t.Errorf("another scope: %s", l)
	}
}

// a missing scope is 403: with 401 the clients renew a token that is valid
func TestMissingScope(t *testing.T) {
	user := newUser(t, "scope_user")
	token := tokenFor(t, user)
	sqlExec(t, `UPDATE oauth2_access SET scope = 'profile_messages:read' WHERE access_token = $1`, nerdz.HashToken(token))
	wantStatus(t, "granted", GETRequest(fmt.Sprintf("/v1/users/%d/posts", user), token), http.StatusOK)
	res := GETRequest("/v1/me/pms", token)
	wantStatus(t, "missing", res, http.StatusForbidden)
	var body struct{ Status int }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.Status != http.StatusForbidden {
		t.Errorf("status in the body: %d, %v", body.Status, err)
	}
}

// who has no private messages gets an empty list, not an error
func TestNoConversations(t *testing.T) {
	res := GETRequest("/v1/me/pms", tokenFor(t, newUser(t, "no_pms")))
	wantStatus(t, "no conversations", res, http.StatusOK)
	var body struct{ Data json.RawMessage }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || string(body.Data) != "[]" {
		t.Errorf("data: %s, %v", body.Data, err)
	}
}

func TestListPages(t *testing.T) {
	user := newUser(t, "page_user")
	token := tokenFor(t, user)
	ids := map[uint64]bool{}
	for i := range 5 {
		follower := newUser(t, fmt.Sprintf("page_follower_%d", i))
		ids[follower] = true
		sqlExec(t, `INSERT INTO followers ("from", "to") VALUES ($1, $2)`, follower, user)
	}
	page := func(query string) (ret []uint64) {
		t.Helper()
		var users []struct {
			Info struct{ ID uint64 }
		}
		check(t, GETRequest(fmt.Sprintf("/v1/users/%d/followers%s", user, query), token), http.StatusOK, &users)
		for _, u := range users {
			ret = append(ret, u.Info.ID)
		}
		return ret
	}
	if all := page(""); len(all) != 5 {
		t.Errorf("without n: %v", all)
	}
	for offset, want := range map[int]int{0: 2, 2: 2, 4: 1, 6: 0} {
		got := page(fmt.Sprintf("?n=2&offset=%d", offset))
		if len(got) != want {
			t.Errorf("offset %d: %v", offset, got)
		}
		for _, id := range got {
			if !ids[id] {
				t.Errorf("offset %d: %d is not a follower, or is in another page", offset, id)
			}
			delete(ids, id)
		}
	}
	if len(ids) != 0 {
		t.Errorf("in no page: %v", ids)
	}
}

// a refresh token or a code that does not exist is an error of the client, as OAuth2 says it
func TestInvalidGrant(t *testing.T) {
	owner := newUser(t, "grant_owner")
	client := sqlID(t, `INSERT INTO oauth2_clients (name, scope, secret, redirect_uri, user_id)
		VALUES ('grant test', 'messages:read', '', 'https://app.example/cb', $1) RETURNING id`, owner)
	t.Cleanup(func() { sqlExec(t, `DELETE FROM oauth2_clients WHERE id = $1`, client) })
	for grant, parameter := range map[string]string{"refresh_token": "refresh_token", "authorization_code": "code"} {
		req := httptest.NewRequest(http.MethodPost, "/v1/oauth2/token", strings.NewReader(url.Values{
			"client_id": {fmt.Sprint(client)}, "client_secret": {""}, "grant_type": {grant}, parameter: {"nope"},
			"redirect_uri": {"https://app.example/cb"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		e.ServeHTTP(res, req)
		wantStatus(t, grant, res, http.StatusBadRequest)
		if !strings.Contains(res.Body.String(), `"invalid_grant"`) {
			t.Errorf("%s: %s", grant, res.Body)
		}
	}
}
