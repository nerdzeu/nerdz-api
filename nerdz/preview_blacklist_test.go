package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// The preview of a notification doesn't show the comments of who the user blacklisted
func TestNotificationPreviewOfBlacklisted(t *testing.T) {
	noFloodControl(t)
	reader, author, troll := newTestUser(t, 11), newTestUser(t, 12), newTestUser(t, 13)
	post := nerdz.UserPost{}
	post.To, post.Message = author.ID(), "preview"
	if err := author.Add(&post); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = author.Delete(&post) }()
	blacklists(t, reader.ID(), troll.ID())
	for _, c := range []struct {
		by   *nerdz.User
		text string
	}{{reader, "hi"}, {author, "hello"}, {troll, "insult"}} {
		if err := c.by.Add(&nerdz.UserPostComment{Hpid: post.Hpid, Message: c.text}); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := reader.Notifications(30, nil, true)
	n := find(list, nerdz.NotificationUserComment, post.Hpid)
	if n == nil {
		t.Fatal("no notification")
	}
	if n.Preview != "hello" || n.PreviewFrom != author.Username {
		t.Fatalf("from %s, preview %q of %s, who is blacklisted", n.From.Username, n.Preview, n.PreviewFrom)
	}
}
