package router_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func sqlExec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := nerdz.Db().DB().Exec(query, args...); err != nil {
		t.Fatalf("%s: %s", query, err)
	}
}

func sqlID(t *testing.T, query string, args ...any) (id uint64) {
	t.Helper()
	if err := nerdz.Db().DB().QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %s", query, err)
	}
	return
}

func wantStatus(t *testing.T, what string, res *httptest.ResponseRecorder, status int) {
	t.Helper()
	if res.Code != status {
		t.Errorf("%s: status %d, want %d: %s", what, res.Code, status, res.Body.String())
	}
}

// newUser creates a user that no other test and no blacklist knows
func newUser(t *testing.T, name string) uint64 {
	t.Helper()
	id := sqlID(t, `INSERT INTO users (username, password, name, surname, email, birth_date, lang, board_lang)
		VALUES ($1::text, crypt('password', gen_salt('bf', 4)), 'A', 'B', $1::text || '@example.com', '1990-01-01', 'en', 'en') RETURNING counter`, name)
	sqlExec(t, `INSERT INTO profiles (counter) VALUES ($1) ON CONFLICT DO NOTHING`, id)
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM users WHERE counter = $1`, id) })
	return id
}

// Only the author edits a post or a comment on a profile; the owner of the board deletes them.
func TestOnlyTheAuthorEdits(t *testing.T) {
	author, owner := newUser(t, "sec_author"), newUser(t, "sec_owner")
	post := sqlID(t, `INSERT INTO posts ("from", "to", message) VALUES ($1, $2, 'original') RETURNING hpid`, author, owner)
	pid := sqlID(t, `SELECT pid FROM posts WHERE hpid = $1`, post)
	comment := sqlID(t, `INSERT INTO comments ("from", hpid, message) VALUES ($1, $2, 'original') RETURNING hcid`, author, post)
	path := fmt.Sprintf("/v1/users/%d/posts/%d", owner, pid)
	commentPath := fmt.Sprintf("%s/comments/%d", path, comment)

	ownerToken, authorToken := tokenFor(t, owner), tokenFor(t, author)
	for _, p := range []string{path, commentPath} {
		if res := PUTRequest(p, ownerToken, `{"message": "forged"}`); res.Code == http.StatusOK {
			t.Errorf("the owner of the board edited %s", p)
		}
		wantStatus(t, "the author edits "+p, PUTRequest(p, authorToken, `{"message": "edited"}`), http.StatusOK)
	}
	wantStatus(t, "the owner of the board deletes the comment", DELETERequest(commentPath, ownerToken), http.StatusOK)
	wantStatus(t, "the owner of the board deletes the post", DELETERequest(path, ownerToken), http.StatusOK)
}

// The id of a project is not the id of a user: who has it can do nothing, the owner deletes.
func TestProjectComments(t *testing.T) {
	author, owner, namesake := newUser(t, "sec_pauthor"), newUser(t, "sec_powner"), newUser(t, "sec_namesake")
	sqlExec(t, `INSERT INTO groups (counter, name, description, visible, open) VALUES ($1, 'sec project', '', TRUE, TRUE)`, namesake)
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM groups WHERE counter = $1`, namesake) })
	sqlExec(t, `INSERT INTO groups_owners ("from", "to") VALUES ($1, $2)`, owner, namesake)
	post := sqlID(t, `INSERT INTO groups_posts ("from", "to", message) VALUES ($1, $2, 'post') RETURNING hpid`, owner, namesake)
	pid := sqlID(t, `SELECT pid FROM groups_posts WHERE hpid = $1`, post)
	comment := sqlID(t, `INSERT INTO groups_comments ("from", hpid, message) VALUES ($1, $2, 'original') RETURNING hcid`, author, post)
	path := fmt.Sprintf("/v1/projects/%d/posts/%d/comments/%d", namesake, pid, comment)

	if res := PUTRequest(path, tokenFor(t, namesake), `{"message": "forged"}`); res.Code == http.StatusOK {
		t.Error("the user with the id of the project edited a comment")
	}
	if res := DELETERequest(path, tokenFor(t, namesake)); res.Code == http.StatusOK {
		t.Error("the user with the id of the project deleted a comment")
	}
	if res := PUTRequest(path, tokenFor(t, owner), `{"message": "forged"}`); res.Code == http.StatusOK {
		t.Error("the owner of the project edited a comment")
	}
	wantStatus(t, "the owner deletes the comment", DELETERequest(path, tokenFor(t, owner)), http.StatusOK)
}

func TestZeroIDs(t *testing.T) {
	user := newUser(t, "sec_zero")
	sqlExec(t, `INSERT INTO posts ("from", "to", message) VALUES ($1, $1, 'post')`, user)
	token := tokenFor(t, user)
	wantStatus(t, "DELETE /me/posts/0", DELETERequest("/v1/me/posts/0", token), http.StatusBadRequest)
	wantStatus(t, "GET /users/0", GETRequest("/v1/users/0", token), http.StatusBadRequest)
	wantStatus(t, "GET /projects/0", GETRequest("/v1/projects/0", token), http.StatusBadRequest)
	if n := sqlID(t, `SELECT count(*) FROM posts WHERE "to" = $1`, user); n != 1 {
		t.Errorf("%d posts, want 1", n)
	}
}

func TestTokensEnd(t *testing.T) {
	t.Run("ban", func(t *testing.T) {
		user := newUser(t, "sec_banned")
		sqlExec(t, `INSERT INTO ban ("user", motivation) VALUES ($1, 'test')`, user)
		// a token issued after the ban too
		wantStatus(t, "banned", GETRequest("/v1/me", tokenFor(t, user)), http.StatusUnauthorized)
	})
	t.Run("password", func(t *testing.T) {
		user := newUser(t, "sec_password")
		token := tokenFor(t, user)
		refresh := sqlID(t, `INSERT INTO oauth2_refresh (token) VALUES ($1) RETURNING id`, nerdz.HashToken("sec-refresh"))
		sqlExec(t, `UPDATE oauth2_access SET refresh_token_id = $1 WHERE access_token = $2`, refresh, nerdz.HashToken(token))
		sqlExec(t, `UPDATE users SET last = now() WHERE counter = $1`, user)
		wantStatus(t, "before", GETRequest("/v1/me", token), http.StatusOK)
		sqlExec(t, `UPDATE users SET password = crypt('new', gen_salt('bf', 4)) WHERE counter = $1`, user)
		wantStatus(t, "after", GETRequest("/v1/me", token), http.StatusUnauthorized)
		if n := sqlID(t, `SELECT count(*) FROM oauth2_refresh WHERE id = $1`, refresh); n != 0 {
			t.Error("the refresh token is still there")
		}
	})
	t.Run("revoke", func(t *testing.T) {
		token := tokenFor(t, newUser(t, "sec_revoke"))
		refresh := sqlID(t, `INSERT INTO oauth2_refresh (token) VALUES ($1) RETURNING id`, nerdz.HashToken("sec-revoke"))
		sqlExec(t, `UPDATE oauth2_access SET refresh_token_id = $1 WHERE access_token = $2`, refresh, nerdz.HashToken(token))
		req := httptest.NewRequest(http.MethodPost, "/v1/oauth2/revoke", strings.NewReader(url.Values{"token": {"sec-revoke"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		e.ServeHTTP(res, req)
		wantStatus(t, "revoke", res, http.StatusOK)
		wantStatus(t, "after", GETRequest("/v1/me", token), http.StatusUnauthorized)
		if n := sqlID(t, `SELECT count(*) FROM oauth2_refresh WHERE id = $1`, refresh); n != 0 {
			t.Error("the refresh token is still there")
		}
	})
}

func TestPrivateLists(t *testing.T) {
	me, other := newUser(t, "sec_me"), newUser(t, "sec_other")
	token := tokenFor(t, me)
	for _, list := range []string{"whitelist", "whitelisting", "blacklist", "blacklisting"} {
		wantStatus(t, list+" of another", GETRequest(fmt.Sprintf("/v1/users/%d/%s", other, list), token), http.StatusForbidden)
		wantStatus(t, "my "+list, GETRequest(fmt.Sprintf("/v1/users/%d/%s", me, list), token), http.StatusOK)
	}
	follow := POSTRequest(fmt.Sprintf("/v1/me/following/users/%d", other), token, "")
	wantStatus(t, "follow", follow, http.StatusOK)
	for _, field := range []string{"notify", "last", "userscript"} {
		if strings.Contains(strings.ToLower(follow.Body.String()), `"`+field) {
			t.Errorf("following a user answers their %s: %s", field, follow.Body.String())
		}
	}
	// who blacklisted me can still leave my lists
	sqlExec(t, `INSERT INTO blacklist ("from", "to", motivation) VALUES ($1, $2, ''), ($2, $1, '')`, me, other)
	wantStatus(t, "unblacklist", DELETERequest(fmt.Sprintf("/v1/me/blacklist/%d", other), token), http.StatusOK)
}

func TestBookmarksOfHiddenPosts(t *testing.T) {
	reader, owner := newUser(t, "sec_reader"), newUser(t, "sec_bowner")
	project := sqlID(t, `INSERT INTO groups (name, description, visible, open) VALUES ('sec hidden', '', TRUE, TRUE) RETURNING counter`)
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM groups WHERE counter = $1`, project) })
	sqlExec(t, `INSERT INTO groups_owners ("from", "to") VALUES ($1, $2)`, owner, project)
	post := sqlID(t, `INSERT INTO groups_posts ("from", "to", message) VALUES ($1, $2, 'top secret') RETURNING hpid`, owner, project)
	sqlExec(t, `INSERT INTO groups_bookmarks ("from", hpid) VALUES ($1, $2), ($3, $2)`, reader, post, owner)
	bookmarks := func(user uint64) bool {
		return strings.Contains(GETRequest("/v1/me/bookmarks", tokenFor(t, user)).Body.String(), "top secret")
	}
	if !bookmarks(reader) {
		t.Error("the bookmark of a visible post is missing")
	}
	sqlExec(t, `UPDATE groups SET visible = FALSE WHERE counter = $1`, project)
	if bookmarks(reader) {
		t.Error("the post of an invisible project is in the bookmarks")
	}
	if !bookmarks(owner) {
		t.Error("the owner does not see the bookmark")
	}
}

func TestAppendToClosedPost(t *testing.T) {
	author, owner := newUser(t, "sec_cauthor"), newUser(t, "sec_cowner")
	post := sqlID(t, `INSERT INTO posts ("from", "to", message) VALUES ($1, $1, 'post') RETURNING hpid`, owner)
	pid := sqlID(t, `SELECT pid FROM posts WHERE hpid = $1`, post)
	sqlExec(t, `INSERT INTO comments ("from", hpid, message) VALUES ($1, $2, 'first')`, author, post)
	path := fmt.Sprintf("/v1/users/%d/posts/%d/comments", owner, pid)
	token := tokenFor(t, author)
	wantStatus(t, "open", POSTRequest(path, token, `{"message": "second"}`), http.StatusOK)
	sqlExec(t, `UPDATE posts SET closed = TRUE WHERE hpid = $1`, post)
	if res := POSTRequest(path, token, `{"message": "third"}`); res.Code == http.StatusOK {
		t.Error("commented on a closed post")
	}
}

func TestPmsOlder(t *testing.T) {
	a, b := newUser(t, "sec_pma"), newUser(t, "sec_pmb")
	first := sqlID(t, `INSERT INTO pms ("from", "to", message) VALUES ($1, $2, 'one') RETURNING pmid`, a, b)
	var pms []struct{}
	check(t, GETRequest(fmt.Sprintf("/v1/me/pms/%d?older=%d", b, first), tokenFor(t, a)), http.StatusOK, &pms)
	if len(pms) != 0 {
		t.Errorf("%d messages older than the first", len(pms))
	}
}

// A name with a quote is found as it is read and as the API answers it.
func TestNamesWithQuotes(t *testing.T) {
	user := newUser(t, "sec_quote")
	id := sqlID(t, `INSERT INTO groups (name, description, visible, open) VALUES ('sec l&#039;altro', '', TRUE, TRUE) RETURNING counter`)
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM groups WHERE counter = $1`, id) })
	sqlExec(t, `INSERT INTO groups_owners ("from", "to") VALUES ($1, $2)`, user, id)
	for _, name := range []string{"sec l'altro", "sec l&#039;altro"} {
		wantStatus(t, name, GETRequest("/v1/projects/"+url.PathEscape(name), tokenFor(t, user)), http.StatusOK)
	}
}
