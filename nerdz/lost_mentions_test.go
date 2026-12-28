package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// A mention in a comment notifies who already read the notification of the post
func TestMentionAfterReadProjectPost(t *testing.T) {
	noFloodControl(t)
	project := newTestProject(t, 12, "read mention", true)
	follower, owner, third := newTestUser(t, 11), newTestUser(t, 12), newTestUser(t, 13)
	if err := follower.Follow(project); err != nil {
		t.Fatal(err)
	}
	post := nerdz.ProjectPost{}
	post.To, post.Message = project.ID(), "news"
	if err := owner.Add(&post); err != nil {
		t.Fatal(err)
	}
	if err := follower.MarkNotificationsRead(); err != nil {
		t.Fatal(err)
	}
	if err := third.Add(&nerdz.ProjectPostComment{Hpid: post.Hpid, Message: "look [user]" + follower.Username + "[/user]"}); err != nil {
		t.Fatal(err)
	}
	list, _ := follower.Notifications(30, nil, true)
	if len(list) == 0 || find(list, nerdz.NotificationProjectMention, post.Hpid) == nil {
		t.Fatalf("no notification of the mention: %d unread", len(list))
	}
}

// In a hidden project a mention of an outsider doesn't drop the ones after it
func TestMentionsAfterAnOutsider(t *testing.T) {
	noFloodControl(t)
	project := newTestProject(t, 12, "outsider mention", false)
	owner, outsider, member := newTestUser(t, 12), newTestUser(t, 13), newTestUser(t, 11)
	post := nerdz.ProjectPost{}
	post.To, post.Message = project.ID(), "x"
	if err := owner.Add(&post); err != nil {
		t.Fatal(err)
	}
	// a new member: it was not notified of the post
	if err := owner.AddMember(project, member); err != nil {
		t.Fatal(err)
	}
	if err := owner.Add(&nerdz.ProjectPostComment{Hpid: post.Hpid,
		Message: "[user]" + outsider.Username + "[/user] and [user]" + member.Username + "[/user]"}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, `SELECT count(*) FROM mentions WHERE g_hpid = $1 AND "to" = $2`, post.Hpid, member.ID()); n != 1 {
		t.Fatalf("the member mentioned after an outsider has %d mentions, want 1", n)
	}
}
