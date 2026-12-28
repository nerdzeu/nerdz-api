package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// Who read a mention in a post is told of the next ones, but not of the edits of what mentioned them
func TestMentionsAfterReadMention(t *testing.T) {
	noFloodControl(t)
	author, other, reader := newTestUser(t, 12), newTestUser(t, 13), newTestUser(t, 11)
	name := "[user]" + reader.Username + "[/user]"
	project := newTestProject(t, 12, "mentions after read", true)

	userPost := nerdz.UserPost{}
	userPost.To, userPost.Message = author.ID(), "x"
	projectPost := nerdz.ProjectPost{}
	projectPost.To, projectPost.Message = project.ID(), "x"
	if err := author.Add(&userPost); err != nil {
		t.Fatal(err)
	}
	if err := author.Add(&projectPost); err != nil {
		t.Fatal(err)
	}

	for _, board := range []struct {
		column, comments, posts string
		hpid                    uint64
	}{
		{"u_hpid", "comments", "posts", userPost.Hpid},
		{"g_hpid", "groups_comments", "groups_posts", projectPost.Hpid},
	} {
		comment := func(from *nerdz.User, message string) uint64 {
			return insert(t, `INSERT INTO `+board.comments+`("from", hpid, message) VALUES ($1, $2, $3) RETURNING hcid`, from.ID(), board.hpid, message)
		}
		// want checks how many mentions are unread, then reads them
		want := func(what string, n int) {
			t.Helper()
			if got := count(t, `SELECT count(*) FROM mentions WHERE to_notify AND "to" = $1 AND `+board.column+` = $2`, reader.ID(), board.hpid); got != n {
				t.Errorf("%s, %s: %d unread mentions, want %d", board.comments, what, got, n)
			}
			if err := reader.MarkNotificationsRead(); err != nil {
				t.Fatal(err)
			}
		}
		edit := func(hcid uint64, message string) {
			execute(t, `UPDATE `+board.comments+` SET message = $1 WHERE hcid = $2`, message, hcid)
		}

		first := comment(author, "first "+name)
		want("the first mention", 1)
		second := comment(other, "second "+name+" and "+name)
		want("a mention after reading the first", 1)
		edit(second, "second, edited "+name+" and "+name)
		want("an edit that keeps the mentions", 0)
		edit(second, "second, edited "+name)
		want("an edit that removes one", 0)
		edit(second, "second, edited "+name+"\n\nadded "+name)
		want("an edit that adds one", 1)
		edit(first, "no one")
		want("an edit that removes the mention", 0)
		execute(t, `UPDATE `+board.posts+` SET message = $1 WHERE hpid = $2`, "x "+name, board.hpid)
		want("a mention added to the post", 1)
		execute(t, `UPDATE `+board.posts+` SET message = $1 WHERE hpid = $2`, "y "+name, board.hpid)
		want("an edit of the post that keeps it", 0)
	}
}
