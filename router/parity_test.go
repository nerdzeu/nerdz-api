package router_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/router"
)

// tokenFor returns a valid access token of the user, with every scope, and removes it when the
// test ends
func tokenFor(t *testing.T, user uint64) string {
	t.Helper()
	token := fmt.Sprintf("test-token-%d-%d", user, time.Now().UnixNano())
	var id uint64
	if err := nerdz.Db().DB().QueryRow(`INSERT INTO oauth2_access (client_id, access_token, created_at,
		expires_in, redirect_uri, scope, user_id) VALUES (1, $1, $2, 3600, 'http://localhost/', 'base:read,write', $3)
		RETURNING id`, nerdz.HashToken(token), time.Now().UTC(), user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM oauth2_access WHERE id = $1`, id) })
	return token
}

type apiResponse struct {
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
	Success bool            `json:"success"`
}

// check requires the status of the response and decodes its data into data, when not nil
func check(t *testing.T, res *httptest.ResponseRecorder, status int, data interface{}) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("status %d, want %d: %s", res.Code, status, res.Body.String())
	}
	var r apiResponse
	if err := json.Unmarshal(res.Body.Bytes(), &r); err != nil {
		t.Fatalf("invalid response %q: %s", res.Body.String(), err)
	}
	if data != nil {
		if err := json.Unmarshal(r.Data, data); err != nil {
			t.Fatalf("invalid data %s: %s", r.Data, err)
		}
	}
}

type postData struct {
	Hpid      uint64 `json:"hpid"`
	Pid       uint64 `json:"pid"`
	Message   string `json:"message"`
	News      bool   `json:"news"`
	Closed    bool   `json:"closed"`
	Revisions int    `json:"revisions"`
	Comment   bool   `json:"canComment"`
}

type revisionData struct {
	RevNo     int    `json:"revNo"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

func TestClosePost(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell := tokenFor(t, 3)

	for _, board := range []string{"/v1/users/admin/posts", "/v1/me/posts", "/v1/projects/1/posts"} {
		t.Run(board, func(t *testing.T) {
			var post postData
			check(t, POSTRequest(board, admin, `{"message": "close me `+board+`"}`), http.StatusOK, &post)
			endpoint := fmt.Sprintf("%s/%d", board, post.Pid)

			check(t, POSTRequest(endpoint+"/close", admin, ``), http.StatusOK, &post)
			if !post.Closed || post.Comment {
				t.Fatalf("closed post: %+v", post)
			}
			check(t, GETRequest(endpoint, admin), http.StatusOK, &post)
			if !post.Closed {
				t.Fatal("the post is not closed")
			}
			if res := POSTRequest(endpoint+"/comments", admin, `{"message": "on a closed post"}`); res.Code == http.StatusOK {
				t.Fatalf("comment on a closed post: %s", res.Body.String())
			}
			// another user can't open it, nor close it again
			if !strings.Contains(board, "/me/") {
				check(t, DELETERequest(endpoint+"/close", mitchell), http.StatusForbidden, nil)
			}

			check(t, DELETERequest(endpoint+"/close", admin), http.StatusOK, &post)
			if post.Closed || !post.Comment {
				t.Fatalf("open post: %+v", post)
			}
			check(t, POSTRequest(endpoint+"/comments", admin, `{"message": "on an open post"}`), http.StatusOK, nil)
			check(t, DELETERequest(endpoint, admin), http.StatusOK, nil)
		})
	}
}

func TestRevisions(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	for _, board := range []string{"/v1/users/admin/posts", "/v1/projects/1/posts"} {
		t.Run(board, func(t *testing.T) {
			var post postData
			check(t, POSTRequest(board, admin, `{"message": "first <version>"}`), http.StatusOK, &post)
			endpoint := fmt.Sprintf("%s/%d", board, post.Pid)
			defer DELETERequest(endpoint, admin)

			var revisions []revisionData
			check(t, GETRequest(endpoint+"/revisions", admin), http.StatusOK, &revisions)
			if len(revisions) != 0 {
				t.Fatalf("revisions of a new post: %+v", revisions)
			}
			check(t, PUTRequest(endpoint, admin, `{"message": "second version"}`), http.StatusOK, &post)
			check(t, PUTRequest(endpoint, admin, `{"message": "third version"}`), http.StatusOK, &post)
			check(t, GETRequest(endpoint+"/revisions", admin), http.StatusOK, &revisions)
			if len(revisions) != 2 || revisions[0].RevNo != 1 || revisions[0].Message != "first <version>" ||
				revisions[1].Message != "second version" || revisions[0].Timestamp == 0 {
				t.Fatalf("revisions: %+v", revisions)
			}
			check(t, GETRequest(endpoint, admin), http.StatusOK, &post)
			if post.Revisions != 2 || post.Message != "third version" {
				t.Fatalf("post: %+v", post)
			}

			var comment struct {
				Hcid uint64 `json:"hcid"`
			}
			check(t, POSTRequest(endpoint+"/comments", admin, `{"message": "a comment"}`), http.StatusOK, &comment)
			commentURL := fmt.Sprintf("%s/comments/%d", endpoint, comment.Hcid)
			check(t, GETRequest(commentURL+"/revisions", admin), http.StatusOK, &revisions)
			if len(revisions) != 0 {
				t.Fatalf("revisions of a new comment: %+v", revisions)
			}
			check(t, PUTRequest(commentURL, admin, `{"message": "an edited comment"}`), http.StatusOK, nil)
			check(t, GETRequest(commentURL+"/revisions", admin), http.StatusOK, &revisions)
			if len(revisions) != 1 || revisions[0].Message != "a comment" {
				t.Fatalf("comment revisions: %+v", revisions)
			}
			var edited struct {
				Revisions int `json:"revisions"`
			}
			check(t, GETRequest(commentURL, admin), http.StatusOK, &edited)
			if edited.Revisions != 1 {
				t.Fatalf("comment revisions count %d, want 1", edited.Revisions)
			}
		})
	}
}

// The comments of a muted user on a post don't notify: the lock stores the muted user in "from"
// and who muted in "to", as the database triggers read it
func TestMutes(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell := tokenFor(t, 3)

	var post postData
	check(t, POSTRequest("/v1/me/posts", admin, `{"message": "mute test"}`), http.StatusOK, &post)
	endpoint := fmt.Sprintf("/v1/users/admin/posts/%d", post.Pid)
	defer DELETERequest(endpoint, admin)

	var muted []struct {
		ID uint64 `json:"id"`
	}
	check(t, GETRequest(endpoint+"/mutes", admin), http.StatusOK, &muted)
	if len(muted) != 0 {
		t.Fatalf("muted: %+v", muted)
	}
	check(t, POSTRequest(endpoint+"/locks/3", admin, ``), http.StatusOK, nil)
	check(t, GETRequest(endpoint+"/mutes", admin), http.StatusOK, &muted)
	if len(muted) != 1 || muted[0].ID != 3 {
		t.Fatalf("muted: %+v", muted)
	}
	var from, to uint64
	if err := nerdz.Db().DB().QueryRow(`SELECT "from", "to" FROM comments_no_notify WHERE hpid = $1`, post.Hpid).Scan(&from, &to); err != nil {
		t.Fatal(err)
	}
	if from != 3 || to != 1 {
		t.Fatalf("comments_no_notify from %d to %d, want from 3 to 1", from, to)
	}

	// a comment of the muted user doesn't notify the author; another user's does
	count := func() (n int) {
		_ = nerdz.Db().DB().QueryRow(`SELECT COUNT(*) FROM comments_notify WHERE hpid = $1 AND "to" = 1`, post.Hpid).Scan(&n)
		return
	}
	check(t, POSTRequest(endpoint+"/comments", mitchell, `{"message": "muted comment"}`), http.StatusOK, nil)
	if n := count(); n != 0 {
		t.Fatalf("%d notifications from a muted user", n)
	}
	check(t, POSTRequest(endpoint+"/comments", tokenFor(t, 4), `{"message": "not muted"}`), http.StatusOK, nil)
	if n := count(); n != 1 {
		t.Fatalf("%d notifications, want 1", n)
	}

	check(t, DELETERequest(endpoint+"/locks/3", admin), http.StatusOK, nil)
	check(t, GETRequest(endpoint+"/mutes", admin), http.StatusOK, &muted)
	if len(muted) != 0 {
		t.Fatalf("muted after the unlock: %+v", muted)
	}
}

func TestNews(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	for _, c := range []struct {
		board string
		news  bool
	}{
		{"/v1/me/posts", true},
		{"/v1/users/3/posts", false},    // the board of another user
		{"/v1/projects/6/posts", true},  // a project of the user
		{"/v1/projects/4/posts", false}, // an open project of another user
	} {
		var post postData
		check(t, POSTRequest(c.board, admin, `{"message": "news? `+c.board+`", "news": true}`), http.StatusOK, &post)
		if post.News != c.news {
			t.Errorf("%s: news %v, want %v", c.board, post.News, c.news)
		}
		var stored bool
		table := "posts"
		if strings.Contains(c.board, "projects") {
			table = "groups_posts"
		}
		if err := nerdz.Db().DB().QueryRow(`SELECT news FROM `+table+` WHERE hpid = $1`, post.Hpid).Scan(&stored); err != nil || stored != c.news {
			t.Errorf("%s: stored news %v (%v)", c.board, stored, err)
		}
		check(t, POSTRequest(c.board, admin, `{"message": "not news `+c.board+`"}`), http.StatusOK, &post)
		if post.News {
			t.Errorf("%s: a post without news is news", c.board)
		}
	}
}

type settingsData struct {
	nerdz.Settings
	Languages []string `json:"languages"`
	Timezones []string `json:"timezones"`
}

func TestSettings(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	var original settingsData
	check(t, GETRequest("/v1/me/settings", admin), http.StatusOK, &original)
	if len(original.Languages) == 0 || len(original.Timezones) < 100 || original.Timezone == "" || original.BirthDate == "" {
		t.Fatalf("settings: %+v", original)
	}
	for _, z := range original.Timezones {
		if strings.HasPrefix(z, "posix/") {
			t.Fatalf("time zone %s", z)
		}
	}
	restore, _ := json.Marshal(original.Settings)
	defer func() { check(t, PUTRequest("/v1/me/settings", admin, string(restore)), http.StatusOK, nil) }()

	var s settingsData
	check(t, PUTRequest("/v1/me/settings", admin, `{"biography": "  I <3 [b]NERDZ[/b] & Go  ",
		"interests": ["Go", "go", " Postgres ", "", "C&C"], "timezone": "Europe/Rome", "lang": "it",
		"boardLang": "en", "closed": true, "viewonline": false, "github": "https://github.com/nerdzeu",
		"website": "https://nerdz.eu/", "name": "Paolo", "birthDate": "1990-02-28", "quotes": "one\ntwo",
		"twitter": "https://x.com/nerdz", "jabber": "me@jabber.org", "dateformat": ""}`), http.StatusOK, &s)
	if s.Biography != "I <3 [b]NERDZ[/b] & Go" || s.Timezone != "Europe/Rome" || s.Lang != "it" ||
		s.BoardLang != "en" || !s.Closed || s.Viewonline || s.Github != "https://github.com/nerdzeu" ||
		s.Name != "Paolo" || s.BirthDate != "1990-02-28" || s.Quotes != "one\ntwo" || s.Dateformat != "d/m/Y, H:i" ||
		strings.Join(s.Interests, ",") != "Go,Postgres,C&C" || s.Surname != original.Surname {
		t.Fatalf("settings: %+v", s.Settings)
	}
	// the biography (Markdown) stored as written, the interests escaped: as the website stores them
	var biography, interest string
	_ = nerdz.Db().DB().QueryRow(`SELECT biography FROM profiles WHERE counter = 1`).Scan(&biography)
	_ = nerdz.Db().DB().QueryRow(`SELECT value FROM interests WHERE "from" = 1 AND value LIKE 'C%'`).Scan(&interest)
	if biography != "I <3 [b]NERDZ[/b] & Go" || interest != "C&amp;C" {
		t.Fatalf("stored %q, %q", biography, interest)
	}
	// the profile shows them
	var info struct {
		Personal nerdz.PersonalInfoTO `json:"personal"`
	}
	check(t, GETRequest("/v1/me", admin), http.StatusOK, &info)
	if len(info.Personal.Interests) != 3 || info.Personal.Timezone != "Europe/Rome" {
		t.Fatalf("profile: %+v", info.Personal)
	}

	// only the fields present change; an empty list removes the interests
	check(t, PUTRequest("/v1/me/settings", admin, `{"interests": [], "closed": false}`), http.StatusOK, &s)
	if len(s.Interests) != 0 || s.Closed || s.Timezone != "Europe/Rome" || s.Biography == "" {
		t.Fatalf("settings: %+v", s.Settings)
	}

	for _, body := range []string{
		`{"name": "a"}`,
		`{"surname": "` + strings.Repeat("&", 20) + `"}`,
		`{"birthDate": "2990-01-01"}`,
		`{"birthDate": "1990-02-30"}`,
		`{"timezone": "Mars/Olympus_Mons"}`,
		`{"lang": "xx"}`,
		`{"website": "javascript:alert(1)"}`,
		`{"github": "https://gitlab.com/nerdz"}`,
		`{"jabber": "not an address"}`,
		`{"facebook": "https://example.com/me"}`,
		`{"steam": "` + strings.Repeat("s", 36) + `"}`,
		`{"interests": ["` + strings.Repeat("i", 91) + `"]}`,
		`{"closed": "yes"}`,
	} {
		check(t, PUTRequest("/v1/me/settings", admin, body), http.StatusBadRequest, nil)
	}
	// nothing changed
	check(t, GETRequest("/v1/me/settings", admin), http.StatusOK, &s)
	if s.Name != "Paolo" || s.Timezone != "Europe/Rome" {
		t.Fatalf("settings after the errors: %+v", s.Settings)
	}
}

type projectData struct {
	Info struct {
		ID   uint64 `json:"id"`
		Name string `json:"name"`
	} `json:"info"`
	Details struct {
		Description string `json:"description"`
		Goal        string `json:"goal"`
		Website     string `json:"website"`
		Visible     bool   `json:"visible"`
		Open        bool   `json:"open"`
		Private     bool   `json:"private"`
		Owner       bool   `json:"owner"`
		Members     int    `json:"members"`
	} `json:"details"`
}

func TestProjectAdministration(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell := tokenFor(t, 3)
	defer func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM groups WHERE name LIKE 'API test%'`) }()

	var p projectData
	// visible, as the database and the website default to, when not given
	check(t, POSTRequest("/v1/projects", admin, `{"name": " API test <1> ", "description": "a <b>test</b>",
		"goal": "testing", "website": "https://nerdz.eu"}`), http.StatusOK, &p)
	if p.Info.ID == 0 || p.Info.Name != "API test &lt;1&gt;" || !p.Details.Owner || !p.Details.Visible ||
		p.Details.Open || p.Details.Description != "a <b>test</b>" || p.Details.Website != "https://nerdz.eu" {
		t.Fatalf("new project: %+v", p)
	}
	endpoint := fmt.Sprintf("/v1/projects/%d", p.Info.ID)

	for _, body := range []string{
		`{"name": "api TEST <1>", "description": "same name"}`,
		`{"name": "PROGETTO", "description": "the name of an existing project"}`,
		`{"name": "API test 2"}`,
		`{"name": "1234", "description": "a number"}`,
		`{"name": "~API test", "description": "tilde"}`,
		`{"name": "API test #1", "description": "hash"}`,
		`{"name": "API test [b]", "description": "bbcode"}`,
		`{"name": "a", "description": "short"}`,
		`{"name": "API test ` + strings.Repeat("x", 30) + `", "description": "long"}`,
		`{"name": "API test 3", "description": "photo", "photo": "file:///etc/passwd"}`,
	} {
		check(t, POSTRequest("/v1/projects", admin, body), http.StatusBadRequest, nil)
	}

	// only the owner changes it
	check(t, PUTRequest(endpoint, mitchell, `{"description": "mine"}`), http.StatusForbidden, nil)
	check(t, PUTRequest(endpoint, admin, `{"goal": "", "open": true, "website": ""}`), http.StatusOK, &p)
	if p.Details.Goal != "" || !p.Details.Open || p.Details.Website != "" || p.Details.Description != "a <b>test</b>" {
		t.Fatalf("updated project: %+v", p)
	}
	check(t, PUTRequest(endpoint, admin, `{"description": "  "}`), http.StatusBadRequest, nil)

	// members
	var members []struct {
		Info struct {
			ID uint64 `json:"id"`
		} `json:"info"`
	}
	check(t, POSTRequest(endpoint+"/members/3", mitchell, ``), http.StatusForbidden, nil)
	check(t, POSTRequest(endpoint+"/members/1", admin, ``), http.StatusBadRequest, nil)
	check(t, POSTRequest(endpoint+"/members/mitchell", admin, ``), http.StatusOK, &members)
	if len(members) != 1 || members[0].Info.ID != 3 {
		t.Fatalf("members: %+v", members)
	}
	check(t, POSTRequest(endpoint+"/members/4", admin, ``), http.StatusOK, &members)
	check(t, POSTRequest(endpoint+"/members/4", admin, ``), http.StatusOK, &members) // again: nothing changes
	if len(members) != 2 {
		t.Fatalf("members: %+v", members)
	}
	// a member can edit the posts, and leave; not remove the others
	check(t, DELETERequest(endpoint+"/members/4", mitchell), http.StatusForbidden, nil)
	check(t, DELETERequest(endpoint+"/members/3", mitchell), http.StatusOK, &members)
	check(t, DELETERequest(endpoint+"/members/4", admin), http.StatusOK, &members)
	if len(members) != 0 {
		t.Fatalf("members: %+v", members)
	}

	// an invisible project is only for the owner and the members
	check(t, PUTRequest(endpoint, admin, `{"visible": false}`), http.StatusOK, &p)
	check(t, GETRequest(endpoint, mitchell), http.StatusForbidden, nil)
	var projects []projectData
	listed := func(token string) bool {
		check(t, GETRequest("/v1/search/projects?order=newest&n=50", token), http.StatusOK, &projects)
		for _, q := range projects {
			if q.Info.ID == p.Info.ID {
				return true
			}
		}
		return false
	}
	if !listed(admin) || listed(mitchell) {
		t.Fatal("the invisible project is listed to a user that can't see it, or not to its owner")
	}

	check(t, DELETERequest(endpoint, mitchell), http.StatusForbidden, nil) // can't see it
	check(t, PUTRequest(endpoint, admin, `{"visible": true}`), http.StatusOK, &p)
	check(t, DELETERequest(endpoint, mitchell), http.StatusForbidden, nil)
	check(t, DELETERequest(endpoint, admin), http.StatusOK, nil)
	check(t, GETRequest(endpoint, admin), http.StatusNotFound, nil)

	// at most 3 new projects a day
	for i := 2; i <= 4; i++ {
		check(t, POSTRequest("/v1/projects", admin, fmt.Sprintf(`{"name": "API test %d", "description": "d"}`, i)), http.StatusOK, nil)
	}
	check(t, POSTRequest("/v1/projects", admin, `{"name": "API test 5", "description": "d"}`), http.StatusTooManyRequests, nil)
}

func TestDirectory(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	type user struct {
		Info struct {
			ID       uint64 `json:"id"`
			Username string `json:"username"`
		} `json:"info"`
	}
	var users, page []user
	check(t, GETRequest("/v1/search/users?n=5", admin), http.StatusOK, &users)
	if len(users) != 5 {
		t.Fatalf("%d users", len(users))
	}
	for i := 1; i < len(users); i++ {
		if strings.ToLower(users[i-1].Info.Username) > strings.ToLower(users[i].Info.Username) {
			t.Fatalf("not ordered by name: %+v", users)
		}
	}
	check(t, GETRequest("/v1/search/users?n=2&offset=3", admin), http.StatusOK, &page)
	if len(page) != 2 || page[0].Info.ID != users[3].Info.ID {
		t.Fatalf("page: %+v", page)
	}
	check(t, GETRequest("/v1/search/users?n=3&order=newest", admin), http.StatusOK, &page)
	var newest uint64
	_ = nerdz.Db().DB().QueryRow(`SELECT counter FROM users ORDER BY registration_time DESC, counter DESC LIMIT 1`).Scan(&newest)
	if len(page) != 3 || page[0].Info.ID != newest {
		t.Fatalf("newest: %+v, want %d first", page, newest)
	}
	check(t, GETRequest("/v1/search/users?order=last", admin), http.StatusOK, &page)
	if len(page) == 0 {
		t.Fatal("no users by last seen")
	}
	// the users that blacklisted the user are not listed
	var blacklisters []uint64
	rows, _ := nerdz.Db().DB().Query(`SELECT "from" FROM blacklist WHERE "to" = 1`)
	for rows.Next() {
		var id uint64
		_ = rows.Scan(&id)
		blacklisters = append(blacklisters, id)
	}
	_ = rows.Close()
	check(t, GETRequest("/v1/search/users?n=50", admin), http.StatusOK, &page)
	for _, u := range page {
		for _, b := range blacklisters {
			if u.Info.ID == b {
				t.Fatalf("user %d blacklisted admin and is listed", b)
			}
		}
	}
	// with q, it's the search
	check(t, GETRequest("/v1/search/users?q=gab", admin), http.StatusOK, &page)
	if len(page) != 1 || page[0].Info.Username != "Gaben" {
		t.Fatalf("search: %+v", page)
	}

	var projects []projectData
	check(t, GETRequest("/v1/search/projects?n=3", admin), http.StatusOK, &projects)
	if len(projects) != 3 {
		t.Fatalf("%d projects", len(projects))
	}
}

func TestTrends(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	var post postData
	check(t, POSTRequest("/v1/me/posts", admin, `{"message": "a #BrandNewTag"}`), http.StatusOK, &post)
	defer DELETERequest(fmt.Sprintf("/v1/me/posts/%d", post.Pid), admin)

	var trends struct {
		Trending []struct {
			Tag    string  `json:"tag"`
			People int     `json:"people"`
			Score  float64 `json:"score"`
		} `json:"trending"`
		Popular []struct {
			Tag   string `json:"tag"`
			Posts int    `json:"posts"`
		} `json:"popular"`
		Newest []struct {
			Tag       string `json:"tag"`
			Timestamp int64  `json:"timestamp"`
		} `json:"newest"`
	}
	check(t, GETRequest("/v1/search/trends", admin), http.StatusOK, &trends)
	if len(trends.Popular) == 0 || len(trends.Popular) > 10 || len(trends.Newest) == 0 || len(trends.Newest) > 10 {
		t.Fatalf("trends: %+v", trends)
	}
	for i := 1; i < len(trends.Popular); i++ {
		if trends.Popular[i-1].Posts < trends.Popular[i].Posts {
			t.Fatalf("popular not ordered: %+v", trends.Popular)
		}
	}
	if trends.Newest[0].Tag != "#BrandNewTag" {
		t.Fatalf("newest: %+v", trends.Newest)
	}
	found := false
	for _, trend := range trends.Trending {
		found = found || trend.Tag == "#brandnewtag" && trend.People == 1 && trend.Score > 0.6
	}
	if !found {
		t.Fatalf("trending: %+v", trends.Trending)
	}
}

func TestHashtags(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	var post postData
	check(t, POSTRequest("/v1/me/posts", admin, `{"message": "one #MyOwnTag"}`), http.StatusOK, &post)
	defer DELETERequest(fmt.Sprintf("/v1/me/posts/%d", post.Pid), admin)

	var me struct {
		Info struct {
			ID uint64 `json:"id"`
		} `json:"info"`
	}
	check(t, GETRequest("/v1/me", admin), http.StatusOK, &me)
	for _, endpoint := range []string{"/v1/me/hashtags", fmt.Sprintf("/v1/users/%d/hashtags", me.Info.ID)} {
		var hashtags, first []struct {
			Tag       string `json:"tag"`
			Posts     int    `json:"posts"`
			Timestamp int64  `json:"timestamp"`
		}
		check(t, GETRequest(endpoint+"?n=50", admin), http.StatusOK, &hashtags)
		found := false
		for _, h := range hashtags {
			found = found || h.Tag == "#myowntag" && h.Posts == 1 && h.Timestamp > 0
		}
		if !found {
			t.Fatalf("%s: %+v", endpoint, hashtags)
		}
		check(t, GETRequest(endpoint+"?n=1", admin), http.StatusOK, &first)
		if len(first) != 1 {
			t.Fatalf("%s?n=1: %+v", endpoint, first)
		}
	}
}

// Every response names the format of the messages, the ones without a valid token too: the
// app renders and writes the messages of a server without the header as BBCode.
func TestMessageFormatHeader(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	for _, token := range []string{admin, "invalid"} {
		res := GETRequest("/v1/me", token)
		if got := res.Header().Get(router.MessageFormatHeader); got != "markdown" {
			t.Errorf("%s with token %q: %q (status %d)", router.MessageFormatHeader, token, got, res.Code)
		}
	}
}

func TestSearchPosts(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell := tokenFor(t, 3)

	var post postData
	check(t, POSTRequest("/v1/me/posts", admin, `{"message": "a post to search in", "lang": "en"}`), http.StatusOK, &post)
	var comment struct {
		Hcid uint64 `json:"hcid"`
		Lang string `json:"lang"`
	}
	check(t, POSTRequest(fmt.Sprintf("/v1/users/admin/posts/%d/comments", post.Pid), mitchell,
		`{"message": "the platypuses swim", "lang": "it"}`), http.StatusOK, &comment)
	if comment.Lang != "en" {
		t.Fatalf("the comment should have the language of the post (en), got %q", comment.Lang)
	}

	type result struct {
		Hpid            uint64 `json:"hpid"`
		MatchedComments []struct {
			Hcid uint64 `json:"hcid"`
		} `json:"matchedComments"`
	}
	for _, query := range []string{"q=platypus", "q=platypus&order=relevance", "q=PLATYPUSES+swim&order=newest"} {
		var results []result
		check(t, GETRequest("/v1/search/posts?"+query, admin), http.StatusOK, &results)
		found := false
		for _, r := range results {
			if r.Hpid == post.Hpid {
				found = len(r.MatchedComments) == 1 && r.MatchedComments[0].Hcid == comment.Hcid
			}
		}
		if !found {
			t.Fatalf("%s: the post %d should be found with the comment %d: %+v", query, post.Hpid, comment.Hcid, results)
		}
	}

	// the post that matches has no matched comments, but the list is there
	var results []map[string]json.RawMessage
	check(t, GETRequest("/v1/search/posts?q=search+in", admin), http.StatusOK, &results)
	if len(results) == 0 || string(results[0]["matchedComments"]) != "[]" {
		t.Fatalf("matchedComments should be an empty list: %+v", results)
	}

	check(t, GETRequest("/v1/search/posts?q=platypus&order=best", admin), http.StatusBadRequest, nil)
}

// the files of the media host in a user's posts and comments: the ones the reader can read
func TestUserMedia(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell := tokenFor(t, 3)

	saved := nerdz.Configuration.MediaURL
	nerdz.Configuration.MediaURL = "https://i.nerdz.test/"
	t.Cleanup(func() { nerdz.Configuration.MediaURL = saved })

	db := nerdz.Db().DB()
	// the table of nerdzeu/nerdz-media (db/migrations/001_media.sql there)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS media (
		id varchar(16) PRIMARY KEY, owner bigint NOT NULL, kind varchar(8) NOT NULL,
		status varchar(16) NOT NULL DEFAULT 'processing', error text NOT NULL DEFAULT '',
		upload_size bigint NOT NULL DEFAULT 0, size bigint NOT NULL DEFAULT 0,
		width integer NOT NULL DEFAULT 0, height integer NOT NULL DEFAULT 0,
		duration double precision NOT NULL DEFAULT 0,
		created_at timestamp NOT NULL DEFAULT timezone('utc', now()))`); err != nil {
		t.Fatal(err)
	}
	var me uint64
	if err := db.QueryRow(`SELECT counter FROM users WHERE username = 'admin'`).Scan(&me); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct {
		id, kind, status string
		owner            uint64
		age              int
	}{
		{"imgPost", "image", "ready", me, 4},      // in a post
		{"vidComm", "video", "ready", me, 3},      // in a comment
		{"unused1", "image", "ready", me, 2},      // nowhere
		{"process", "video", "processing", me, 1}, // in a post, not ready
		{"notMine", "image", "ready", 3, 0},       // in a post of admin, of mitchell
		{"profPic", "avatar", "ready", me, 0},     // in a post, a profile picture
	} {
		if _, err := db.Exec(`INSERT INTO media (id, owner, kind, status, width, height, duration, created_at)
			VALUES ($1, $2, $3, $4, 10, 20, 1.5, timezone('utc', now()) - $5 * INTERVAL '1 minute')`,
			m.id, m.owner, m.kind, m.status, m.age); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM media WHERE id IN ('imgPost', 'vidComm', 'unused1', 'process', 'notMine', 'profPic')`)
	})

	var post postData
	check(t, POSTRequest("/v1/me/posts", admin, `{"message": "look ![](https://i.nerdz.test/imgPost.webp) and https://i.nerdz.test/process.webm and ![](https://i.nerdz.test/notMine.webp) and ![](https://i.nerdz.test/profPic.256.webp)", "lang": "en"}`), http.StatusOK, &post)
	check(t, POSTRequest(fmt.Sprintf("/v1/users/admin/posts/%d/comments", post.Pid), admin,
		`{"message": "https://i.nerdz.test/vidComm.webm"}`), http.StatusOK, nil)

	type file struct {
		ID        string `json:"id"`
		Type      string `json:"type"`
		URL       string `json:"url"`
		Thumbnail string `json:"thumbnail"`
		Poster    string `json:"poster"`
		Post      struct {
			Project bool   `json:"project"`
			Board   string `json:"board"`
			Pid     uint64 `json:"pid"`
		} `json:"post"`
	}
	ids := func(files []file) string {
		var s []string
		for _, f := range files {
			s = append(s, f.ID)
		}
		return strings.Join(s, ",")
	}

	var files []file
	for _, endpoint := range []string{"/v1/me/media", fmt.Sprintf("/v1/users/%d/media", me)} {
		check(t, GETRequest(endpoint, admin), http.StatusOK, &files)
		if ids(files) != "vidComm,imgPost" {
			t.Fatalf("%s: %s, want vidComm,imgPost", endpoint, ids(files))
		}
	}
	if f := files[0]; f.Type != "video" || f.URL != "https://i.nerdz.test/vidComm.webm" || f.Poster != "https://i.nerdz.test/vidComm.poster.webp" ||
		f.Thumbnail != "https://i.nerdz.test/vidComm.thumb.webp" || f.Post.Board != "admin" || f.Post.Pid != post.Pid || f.Post.Project {
		t.Fatalf("the video: %+v", f)
	}
	if f := files[1]; f.Type != "image" || f.URL != "https://i.nerdz.test/imgPost.webp" || f.Poster != "" {
		t.Fatalf("the image: %+v", f)
	}

	// another reader sees the same; pages
	check(t, GETRequest(fmt.Sprintf("/v1/users/%d/media?n=1", me), mitchell), http.StatusOK, &files)
	if ids(files) != "vidComm" {
		t.Fatalf("n=1: %s", ids(files))
	}
	check(t, GETRequest(fmt.Sprintf("/v1/users/%d/media?older=vidComm", me), mitchell), http.StatusOK, &files)
	if ids(files) != "imgPost" {
		t.Fatalf("older=vidComm: %s", ids(files))
	}
	check(t, GETRequest(fmt.Sprintf("/v1/users/%d/media?older=x'--", me), mitchell), http.StatusOK, &files)
	if len(files) != 0 {
		t.Fatalf("a bad cursor: %s", ids(files))
	}

	// a reader who blacklisted the board does not see what is on it
	if _, err := db.Exec(`INSERT INTO blacklist ("from", "to", motivation) VALUES (3, $1, 'test')`, me); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM blacklist WHERE "from" = 3 AND "to" = $1`, me) })
	check(t, GETRequest(fmt.Sprintf("/v1/users/%d/media", me), mitchell), http.StatusOK, &files)
	if len(files) != 0 {
		t.Fatalf("blacklisted: %s", ids(files))
	}

	// without the media host's address: nothing
	nerdz.Configuration.MediaURL = ""
	check(t, GETRequest("/v1/me/media", admin), http.StatusOK, &files)
	if len(files) != 0 {
		t.Fatalf("no MediaURL: %s", ids(files))
	}
}

// the profile picture: the one of Gravatar, the one on the media host, the default one there
func TestUserImage(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	saved := nerdz.Configuration.MediaURL
	db := nerdz.Db().DB()
	t.Cleanup(func() {
		nerdz.Configuration.MediaURL = saved
		_, _ = db.Exec(`UPDATE users SET avatar = '' WHERE username = 'admin'`)
	})

	for _, c := range []struct{ mediaURL, avatar, want string }{
		{"https://i.nerdz.test/", "", "https://www.gravatar.com/avatar/"},
		{"https://i.nerdz.test/", "aB3xK9q", "https://i.nerdz.test/aB3xK9q.256.webp"},
		{"https://i.nerdz.test", "avatar", "https://i.nerdz.test/avatar.256.webp"},
		{"https://i.nerdz.test", "../x", "https://www.gravatar.com/avatar/"},
		{"", "aB3xK9q", "https://www.gravatar.com/avatar/"},
	} {
		nerdz.Configuration.MediaURL = c.mediaURL
		if _, err := db.Exec(`UPDATE users SET avatar = $1 WHERE username = 'admin'`, c.avatar); err != nil {
			t.Fatal(err)
		}
		var me struct {
			Info struct {
				Image string `json:"image"`
			} `json:"info"`
			Personal struct {
				Gravatar string `json:"gravatar"`
			} `json:"personal"`
		}
		check(t, GETRequest("/v1/me", admin), http.StatusOK, &me)
		if !strings.HasPrefix(me.Info.Image, c.want) || me.Personal.Gravatar != me.Info.Image {
			t.Errorf("avatar %q with MediaURL %q: %+v, want %s", c.avatar, c.mediaURL, me, c.want)
		}
	}
}
