package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// What the website and the API do the same way.

func count(t *testing.T, query string, args ...interface{}) (n int) {
	t.Helper()
	if err := nerdz.Db().DB().QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %s", query, err)
	}
	return n
}

func execute(t *testing.T, query string, args ...interface{}) {
	t.Helper()
	if _, err := nerdz.Db().DB().Exec(query, args...); err != nil {
		t.Fatalf("%s: %s", query, err)
	}
}

// noFloodControl turns off the flood control of the database until the test ends
func noFloodControl(t *testing.T) {
	t.Helper()
	execute(t, `CREATE TABLE IF NOT EXISTS test_flood_limits AS SELECT * FROM flood_limits`)
	execute(t, `UPDATE flood_limits SET "time" = '0'`)
	t.Cleanup(func() {
		execute(t, `UPDATE flood_limits f SET "time" = o."time" FROM test_flood_limits o WHERE o.table_name = f.table_name`)
		execute(t, `DROP TABLE test_flood_limits`)
	})
}

// insert runs an INSERT ... RETURNING id
func insert(t *testing.T, query string, args ...interface{}) (id uint64) {
	t.Helper()
	if err := nerdz.Db().DB().QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %s", query, err)
	}
	return id
}

// blacklists makes user blacklist other until the test ends
func blacklists(t *testing.T, user, other uint64) {
	t.Helper()
	execute(t, `INSERT INTO blacklist("from", "to", motivation) VALUES ($1, $2, '') ON CONFLICT DO NOTHING`, user, other)
	t.Cleanup(func() { execute(t, `DELETE FROM blacklist WHERE "from" = $1 AND "to" = $2`, user, other) })
}

func TestBlacklistedAuthorsOnBoards(t *testing.T) {
	noFloodControl(t)
	const reader, author, owner = 11, 12, 13
	post := insert(t, `INSERT INTO posts("from", "to", pid, message, lang) VALUES ($1, $2, 0, 'of the blacklisted', 'en') RETURNING hpid`, author, owner)
	defer execute(t, `DELETE FROM posts WHERE hpid = $1`, post)
	mine := insert(t, `INSERT INTO posts("from", "to", pid, message, lang) VALUES ($1, $1, 0, 'of the owner', 'en') RETURNING hpid`, owner)
	defer execute(t, `DELETE FROM posts WHERE hpid = $1`, mine)
	comment := insert(t, `INSERT INTO comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'hidden') RETURNING hcid`, author, owner, mine)

	board := newTestUser(t, owner)
	lists := func(viewer, hpid uint64) bool {
		for _, p := range *board.Postlist(nerdz.PostlistOptions{N: 20, Viewer: viewer}) {
			if p.ID() == hpid {
				return true
			}
		}
		return false
	}
	comments := func() (listed int, counted uint64) {
		p, err := nerdz.NewUserPost(mine)
		if err != nil {
			t.Fatal(err)
		}
		return len(*p.Comments(nerdz.CommentlistOptions{N: 20, Viewer: reader})), p.GetTO(newTestUser(t, reader)).CommentsCount
	}

	if !lists(reader, post) || !lists(reader, mine) {
		t.Fatal("without a blacklist every post is on the board")
	}
	if listed, counted := comments(); listed != 1 || counted != 1 {
		t.Fatalf("without a blacklist the comment %d is listed and counted, got %d and %d", comment, listed, counted)
	}

	blacklists(t, reader, author)
	if lists(reader, post) || !lists(reader, mine) {
		t.Fatal("only the posts of the blacklisted author should be hidden")
	}
	if !lists(author, post) {
		t.Fatal("the others still read the post")
	}
	if listed, counted := comments(); listed != 0 || counted != 0 {
		t.Fatalf("the comments of the blacklisted should not be listed nor counted, got %d and %d", listed, counted)
	}
	for _, p := range *newTestUser(t, reader).UserHome(nerdz.PostlistOptions{N: 20}) {
		if p.From == author {
			t.Fatalf("the home shows the post %d of the blacklisted author", p.Hpid)
		}
	}

	blacklists(t, reader, owner)
	if lists(reader, mine) {
		t.Fatal("the board of a blacklisted user should be empty")
	}
}

func TestDeletedCommentTakesItsNotification(t *testing.T) {
	noFloodControl(t)
	const author, owner = 12, 13
	for _, prefix := range []string{"", "groups_"} {
		board := uint64(owner)
		if prefix != "" {
			board = 1
		}
		post := insert(t, `INSERT INTO `+prefix+`posts("from", "to", pid, message, lang) VALUES ($1, $2, 0, 'a post', 'en') RETURNING hpid`, owner, board)
		first := insert(t, `INSERT INTO `+prefix+`comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'first') RETURNING hcid`, author, board, post)
		execute(t, `INSERT INTO `+prefix+`comments_no_notify("from", "to", hpid) VALUES ($1, $2, $3)`, owner, author, post)
		second := insert(t, `INSERT INTO `+prefix+`comments("from", "to", hpid, message, "time")
			VALUES ($1, $2, $3, 'second', timezone('utc', now()) + interval '1 minute') RETURNING hcid`, author, board, post)

		notified := func() int {
			return count(t, `SELECT COUNT(*) FROM `+prefix+`comments_notify WHERE hpid = $1 AND "from" = $2 AND "to" = $3`, post, author, owner)
		}
		muted := func() int {
			return count(t, `SELECT COUNT(*) FROM `+prefix+`comments_no_notify WHERE hpid = $1 AND "to" = $2`, post, author)
		}
		remove := func(hcid uint64) {
			t.Helper()
			var err error
			if prefix == "" {
				c, e := nerdz.NewUserPostComment(hcid)
				if e != nil {
					t.Fatal(e)
				}
				err = newTestUser(t, author).Delete(c)
			} else {
				c, e := nerdz.NewProjectPostComment(hcid)
				if e != nil {
					t.Fatal(e)
				}
				err = newTestUser(t, author).Delete(c)
			}
			if err != nil {
				t.Fatalf("%scomments: delete: %s", prefix, err)
			}
		}

		if notified() != 1 {
			t.Fatalf("%scomments: the first comment should notify the author of the post", prefix)
		}
		remove(second) // not the one of the notification
		if notified() != 1 || muted() != 1 {
			t.Fatalf("%scomments: the first comment keeps its notification and the muted users", prefix)
		}
		remove(first)
		if notified() != 0 || muted() != 0 {
			t.Fatalf("%scomments: the notification and the muted users go with the last comment", prefix)
		}
		execute(t, `DELETE FROM `+prefix+`posts WHERE hpid = $1`, post)
	}
}

func TestTwiceIsNotAnError(t *testing.T) {
	noFloodControl(t)
	user, other := newTestUser(t, 14), newTestUser(t, 13)
	project, err := nerdz.NewProject(1)
	if err != nil {
		t.Fatal(err)
	}
	post, err := nerdz.NewUserPost(6)
	if err != nil {
		t.Fatal(err)
	}
	projectPost, err := nerdz.NewProjectPost(3)
	if err != nil {
		t.Fatal(err)
	}
	bookmarks := map[uint64]bool{}
	actions := map[string]func() error{
		"follow a user":    func() error { return user.Follow(other) },
		"follow a project": func() error { return user.Follow(project) },
		"bookmark": func() error {
			b, e := user.Bookmark(post)
			if e == nil {
				bookmarks[b.(*nerdz.UserPostBookmark).Counter] = true
			}
			return e
		},
		"bookmark in a project": func() error { _, e := user.Bookmark(projectPost); return e },
		"lurk":                  func() error { _, e := user.Lurk(post); return e },
		"lock":                  func() error { _, e := user.Lock(post); return e },
		"mute":                  func() error { _, e := user.Lock(post, other); return e },
	}
	for name, action := range actions {
		for i := 1; i <= 2; i++ {
			if err := action(); err != nil {
				t.Errorf("%s, time %d: %s", name, i, err)
			}
		}
	}
	if len(bookmarks) != 1 {
		t.Errorf("the second bookmark should be the first one, got %v", bookmarks)
	}
	for name, action := range map[string]func() error{
		"unfollow a user":         func() error { return user.Unfollow(other) },
		"unfollow a project":      func() error { return user.Unfollow(project) },
		"unbookmark":              func() error { return user.Unbookmark(post) },
		"unbookmark in a project": func() error { return user.Unbookmark(projectPost) },
		"unlurk":                  func() error { return user.Unlurk(post) },
	} {
		for i := 1; i <= 2; i++ {
			if err := action(); err != nil {
				t.Errorf("%s, time %d: %s", name, i, err)
			}
		}
	}
	if n := count(t, `SELECT COUNT(*) FROM bookmarks WHERE "from" = 14 AND hpid = 6`); n != 0 {
		t.Errorf("the bookmark should be gone, got %d", n)
	}
}

func TestUnfollowLeavesTheProject(t *testing.T) {
	const member = 14
	execute(t, `INSERT INTO groups_members("from", "to") VALUES ($1, 1) ON CONFLICT DO NOTHING`, member)
	project, err := nerdz.NewProject(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := newTestUser(t, member).Unfollow(project); err != nil {
		t.Fatal(err)
	}
	if n := count(t, `SELECT COUNT(*) FROM groups_members WHERE "from" = $1 AND "to" = 1`, member); n != 0 {
		t.Fatal("who unfollows a project should leave it")
	}
}

// The posts of the users and the ones of the projects have separate ids: the page after a post
// must not skip the post of the other kind with the same id.
func TestPagesWithTheSameIDs(t *testing.T) {
	noFloodControl(t)
	const author, hpid = 13, 900000
	execute(t, `INSERT INTO posts(hpid, "from", "to", pid, message, lang, "time")
		VALUES ($1, $2, $2, 0, 'the same id #samehpid', 'en', '2016-01-01 10:00')`, hpid, author)
	defer execute(t, `DELETE FROM posts WHERE hpid = $1`, hpid)
	execute(t, `INSERT INTO groups_posts(hpid, "from", "to", pid, message, lang, "time")
		VALUES ($1, 1, 1, 0, 'the same id #samehpid', 'en', '2016-01-01 09:00')`, hpid)
	defer execute(t, `DELETE FROM groups_posts WHERE hpid = $1`, hpid)

	options := nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 1}}
	first := me.SearchPosts("#samehpid", options)
	if len(first) != 1 || first[0].Type != nerdz.UserPostID {
		t.Fatalf("the first page should have the newest post, of the user, got %+v", first)
	}
	options.Older, options.OlderModel = hpid, nerdz.UserPost{}
	second := me.SearchPosts("#samehpid", options)
	if len(second) != 1 || second[0].Type != nerdz.ProjectPostID || second[0].Hpid != hpid {
		t.Fatalf("the second page should have the post of the project with the same id, got %+v", second)
	}
	options.OlderModel = nerdz.ProjectPost{}
	if third := me.SearchPosts("#samehpid", options); len(third) != 0 {
		t.Fatalf("there is no third page, got %+v", third)
	}
}
