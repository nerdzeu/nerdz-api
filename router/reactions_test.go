package router_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

type reactionCount struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Still   string `json:"still"`
	Count   int    `json:"count"`
	Reacted bool   `json:"reacted"`
}

type reactionData struct {
	Hpid uint64 `json:"hpid"`
	Hcid uint64 `json:"hcid"`
	From struct {
		ID uint64 `json:"id"`
	} `json:"from"`
	To struct {
		ID uint64 `json:"id"`
	} `json:"to"`
	Reaction string `json:"reaction"`
}

// Reactions on the posts and the comments of a user and of a project: added, listed, counted,
// removed, and refused when they must be
func TestReactions(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell := tokenFor(t, 3)

	saved := nerdz.Configuration.MediaURL
	nerdz.Configuration.MediaURL = "https://i.nerdz.test/"
	t.Cleanup(func() { nerdz.Configuration.MediaURL = saved })
	db := nerdz.Db().DB()
	var me uint64
	if err := db.QueryRow(`SELECT counter FROM users WHERE username = 'admin'`).Scan(&me); err != nil {
		t.Fatal(err)
	}
	// the flood control looks at the last 10 seconds: the tests are faster than a user
	calm := func() {
		for _, table := range []string{"reactions", "groups_reactions", "comment_reactions", "groups_comment_reactions", "pm_reactions"} {
			if _, err := db.Exec(`UPDATE ` + table + ` SET "time" = "time" - INTERVAL '1 minute'`); err != nil {
				t.Fatal(err)
			}
		}
	}

	if _, err := db.Exec(`INSERT INTO reaction_images (name, media, "from", width, height) VALUES ('a_custom', 'aB3xK9q', 3, 128, 64)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM reaction_images WHERE "from" IS NOT NULL`) })

	// the list: the basic set in its order, then the custom ones
	var images []struct {
		Name string `json:"name"`
		URL  string `json:"url"`
		From *struct {
			ID uint64 `json:"id"`
		} `json:"from"`
	}
	check(t, GETRequest("/v1/reactions", admin), http.StatusOK, &images)
	if len(images) != 21 || images[0].Name != "thumbsup" || images[0].From != nil ||
		images[0].URL != "https://i.nerdz.test/reaction-thumbsup.webp" {
		t.Fatalf("the basic set: %d, %+v", len(images), images[0])
	}
	if c := images[20]; c.Name != "a_custom" || c.From == nil || c.From.ID != 3 || c.URL != "https://i.nerdz.test/aB3xK9q.webp" {
		t.Fatalf("the custom reaction: %+v", c)
	}
	if res := GETRequest("/v1/reactions", "nope"); res.Code != http.StatusUnauthorized {
		t.Fatalf("with a bad token: %d", res.Code)
	}

	type message struct {
		Reactions []reactionCount `json:"reactions"`
		Hcid      uint64          `json:"hcid"`
	}
	for _, board := range []string{"/v1/me", fmt.Sprintf("/v1/users/%d", me), "/v1/projects/1"} {
		var post postData
		check(t, POSTRequest(board+"/posts", admin, `{"message": "react to `+board+`"}`), http.StatusOK, &post)
		path := fmt.Sprintf("%s/posts/%d", board, post.Pid)
		var comment message
		check(t, POSTRequest(path+"/comments", admin, `{"message": "react to the comment of `+board+`"}`), http.StatusOK, &comment)
		if comment.Reactions == nil {
			t.Fatal("reactions must be a list, also when empty")
		}

		for _, target := range []string{path, fmt.Sprintf("%s/comments/%d", path, comment.Hcid)} {
			// /me is the board of who asks: mitchell reaches it by its id
			other := target
			if board == "/v1/me" {
				other = fmt.Sprintf("/v1/users/%d", me) + target[len("/v1/me"):]
			}
			var r reactionData
			check(t, POSTRequest(target+"/reactions", admin, `{"reaction": "heart"}`), http.StatusOK, &r)
			if r.Reaction != "heart" || r.From.ID != me || r.To.ID != me || (r.Hpid == 0) == (r.Hcid == 0) {
				t.Fatalf("%s: the new reaction: %+v", target, r)
			}
			// again: nothing changes
			check(t, POSTRequest(target+"/reactions", admin, `{"reaction": "heart"}`), http.StatusOK, nil)
			check(t, POSTRequest(other+"/reactions", mitchell, `{"reaction": "heart"}`), http.StatusOK, &r)
			if r.From.ID != 3 || r.To.ID != me {
				t.Fatalf("%s: the reaction of another: %+v", other, r)
			}
			check(t, POSTRequest(other+"/reactions", mitchell, `{"reaction": "a_custom"}`), http.StatusOK, nil)
			check(t, POSTRequest(target+"/reactions", admin, `{"reaction": "nope"}`), http.StatusBadRequest, nil)
			calm()

			var who []reactionData
			check(t, GETRequest(target+"/reactions", admin), http.StatusOK, &who)
			if len(who) != 3 || who[0].From.ID != me || who[2].Reaction != "a_custom" {
				t.Fatalf("%s: who reacted: %+v", target, who)
			}
			var m message
			check(t, GETRequest(target, admin), http.StatusOK, &m)
			if len(m.Reactions) != 2 || m.Reactions[0].Name != "heart" || m.Reactions[0].Count != 2 || !m.Reactions[0].Reacted ||
				m.Reactions[1].Count != 1 || m.Reactions[1].Reacted || m.Reactions[1].Still != "https://i.nerdz.test/aB3xK9q.thumb.webp" {
				t.Fatalf("%s: the counts: %+v", target, m.Reactions)
			}

			// only one's own is removed
			check(t, DELETERequest(target+"/reactions/a_custom", admin), http.StatusOK, nil)
			check(t, DELETERequest(target+"/reactions/heart", admin), http.StatusOK, nil)
			check(t, GETRequest(target, admin), http.StatusOK, &m)
			if len(m.Reactions) != 2 || m.Reactions[0].Count != 1 || m.Reactions[0].Reacted {
				t.Fatalf("%s: after the removal: %+v", target, m.Reactions)
			}
		}

		// who is in a blacklist can't react, but can take a reaction back
		if _, err := db.Exec(`INSERT INTO blacklist ("from", "to", motivation) VALUES ($1, 3, 'test')`, me); err != nil {
			t.Fatal(err)
		}
		var refused bool
		for _, table := range []string{"reactions", "groups_reactions"} {
			column := "posts"
			if table == "groups_reactions" {
				column = "groups_posts"
			}
			if (table == "groups_reactions") != (board == "/v1/projects/1") {
				continue
			}
			_, err := db.Exec(`INSERT INTO `+table+` (hpid, "from", reaction) SELECT hpid, 3, 1 FROM `+column+` WHERE hpid = $1`, post.Hpid)
			refused = err != nil
		}
		if !refused {
			t.Fatalf("%s: a blacklisted user reacted", board)
		}
		if _, err := db.Exec(`DELETE FROM blacklist WHERE "from" = $1 AND "to" = 3`, me); err != nil {
			t.Fatal(err)
		}
	}

	// too fast, and too many different ones
	var post postData
	check(t, POSTRequest("/v1/me/posts", admin, `{"message": "everything"}`), http.StatusOK, &post)
	target := fmt.Sprintf("/v1/me/posts/%d/reactions", post.Pid)
	react := func(name string) int {
		return POSTRequest(target, admin, `{"reaction": "`+name+`"}`).Code
	}
	for i, image := range images[:20] {
		if i == 10 {
			if code := react(image.Name); code != http.StatusBadRequest {
				t.Fatalf("the 11th in a few seconds: %d", code)
			}
			calm()
		}
		if code := react(image.Name); code != http.StatusOK {
			t.Fatalf("reaction %d: %d", i+1, code)
		}
	}
	calm()
	if code := react("a_custom"); code != http.StatusBadRequest {
		t.Fatalf("the 21st different one: %d", code)
	}
	if code := react("thumbsup"); code != http.StatusOK {
		t.Fatalf("one of the 20: %d", code)
	}

	// a reaction that is deleted leaves the messages, a post its reactions
	if _, err := db.Exec(`DELETE FROM reaction_images WHERE name = 'a_custom'`); err != nil {
		t.Fatal(err)
	}
	check(t, DELETERequest(fmt.Sprintf("/v1/me/posts/%d", post.Pid), admin), http.StatusOK, nil)
	var left int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM reactions WHERE hpid = $1)
		+ (SELECT count(*) FROM comment_reactions r LEFT JOIN reaction_images i ON i.id = r.reaction WHERE i.id IS NULL)`, post.Hpid).Scan(&left); err != nil || left != 0 {
		t.Fatalf("left behind: %d, %v", left, err)
	}
}

// Who can upload custom reactions: from 1000 comments, on profiles and projects together
func TestReactionUploadMissing(t *testing.T) {
	db := nerdz.Db().DB()
	var before, after int
	if err := db.QueryRow(`SELECT reaction_upload_missing(3)`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before <= 0 || before > 1000 {
		t.Fatalf("missing: %d", before)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.Exec(`ALTER TABLE groups_comments DISABLE TRIGGER USER`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`INSERT INTO groups_comments ("from", "to", hpid, message)
		SELECT 3, "to", hpid, 'comment ' || i FROM (SELECT * FROM groups_posts LIMIT 1) p, generate_series(1, 1000) i`); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(`SELECT reaction_upload_missing(3)`).Scan(&after); err != nil || after != 0 {
		t.Fatalf("missing after 1000 comments: %d, %v", after, err)
	}
}

// Votes and reactions on a private message: of the two users of the conversation, and nobody else
func TestPmVotesAndReactions(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()
	mitchell, gaben := tokenFor(t, 3), tokenFor(t, 4)
	saved := nerdz.Configuration.MediaURL
	nerdz.Configuration.MediaURL = "https://i.nerdz.test"
	t.Cleanup(func() { nerdz.Configuration.MediaURL = saved })
	db := nerdz.Db().DB()
	var me uint64
	if err := db.QueryRow(`SELECT counter FROM users WHERE username = 'admin'`).Scan(&me); err != nil {
		t.Fatal(err)
	}

	type pmData struct {
		Pmid      uint64          `json:"pmid"`
		Rate      int             `json:"rate"`
		Vote      int8            `json:"vote"`
		Reactions []reactionCount `json:"reactions"`
	}
	var pm pmData
	check(t, POSTRequest("/v1/me/pms/3", admin, `{"message": "vote this"}`), http.StatusOK, &pm)
	if pm.Reactions == nil {
		t.Fatal("reactions must be a list, also when empty")
	}
	mine, theirs := fmt.Sprintf("/v1/me/pms/3/%d", pm.Pmid), fmt.Sprintf("/v1/me/pms/%d/%d", me, pm.Pmid)

	// votes: 1, then -1 in its place, then none
	var vote struct {
		Pmid uint64 `json:"pmid"`
		Vote int8   `json:"vote"`
		To   struct {
			ID uint64 `json:"id"`
		} `json:"to"`
	}
	for _, v := range []int8{1, -1} {
		check(t, POSTRequest(theirs+"/votes", mitchell, fmt.Sprintf(`{"vote": %d}`, v)), http.StatusOK, &vote)
		if vote.Pmid != pm.Pmid || vote.Vote != v || vote.To.ID != me {
			t.Fatalf("the vote: %+v", vote)
		}
		check(t, GETRequest(mine, admin), http.StatusOK, &pm)
		if pm.Rate != int(v) || pm.Vote != 0 {
			t.Fatalf("seen by the other: %+v", pm)
		}
		check(t, GETRequest(theirs, mitchell), http.StatusOK, &pm)
		if pm.Rate != int(v) || pm.Vote != v {
			t.Fatalf("seen by who voted: %+v", pm)
		}
	}
	var votes []json.RawMessage
	check(t, GETRequest(mine+"/votes", admin), http.StatusOK, &votes)
	if len(votes) != 1 {
		t.Fatalf("votes: %s", votes)
	}
	check(t, POSTRequest(theirs+"/votes", mitchell, `{"vote": 0}`), http.StatusOK, nil)

	// reactions
	var r struct {
		reactionData
		Pmid uint64 `json:"pmid"`
	}
	check(t, POSTRequest(theirs+"/reactions", mitchell, `{"reaction": "heart"}`), http.StatusOK, &r)
	if r.Pmid != pm.Pmid || r.From.ID != 3 || r.To.ID != me || r.Hpid != 0 || r.Hcid != 0 {
		t.Fatalf("the reaction: %+v", r)
	}
	check(t, POSTRequest(mine+"/reactions", admin, `{"reaction": "heart"}`), http.StatusOK, nil)
	var conversation []pmData
	check(t, GETRequest("/v1/me/pms/3", admin), http.StatusOK, &conversation)
	if got := conversation[0]; got.Rate != 0 || len(got.Reactions) != 1 || got.Reactions[0].Count != 2 || !got.Reactions[0].Reacted {
		t.Fatalf("in the conversation: %+v", got)
	}
	check(t, DELETERequest(mine+"/reactions/heart", admin), http.StatusOK, nil)
	var who []reactionData
	check(t, GETRequest(mine+"/reactions", admin), http.StatusOK, &who)
	if len(who) != 1 || who[0].From.ID != 3 {
		t.Fatalf("who reacted: %+v", who)
	}

	// somebody else: neither through the API, nor in the database
	for _, other := range []uint64{me, 3} {
		path := fmt.Sprintf("/v1/me/pms/%d/%d", other, pm.Pmid)
		for _, code := range []int{
			GETRequest(path+"/votes", gaben).Code, GETRequest(path+"/reactions", gaben).Code,
			POSTRequest(path+"/votes", gaben, `{"vote": 1}`).Code,
			POSTRequest(path+"/reactions", gaben, `{"reaction": "heart"}`).Code,
			DELETERequest(path+"/reactions/heart", gaben).Code,
		} {
			if code != http.StatusUnauthorized {
				t.Fatalf("%s for another user: %d", path, code)
			}
		}
	}
	for _, q := range []string{
		`INSERT INTO pm_reactions (pmid, "from", reaction) VALUES ($1, $2, 1)`,
		`INSERT INTO pm_thumbs (pmid, "from", vote) VALUES ($1, $2, 1)`,
		`INSERT INTO pm_thumbs (pmid, "from", vote) VALUES ($1, $2, 0)`,
	} {
		if _, err := db.Exec(q, pm.Pmid, 4); err == nil {
			t.Fatalf("accepted from another user: %s", q)
		}
	}

	// they go with the message
	check(t, DELETERequest(mine, admin), http.StatusOK, nil)
	var left int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM pm_reactions WHERE pmid = $1) + (SELECT count(*) FROM pm_thumbs WHERE pmid = $1)`, pm.Pmid).Scan(&left); err != nil || left != 0 {
		t.Fatalf("left behind: %d, %v", left, err)
	}
}
