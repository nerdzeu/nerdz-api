package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// A follower of a project that became hidden is not told what is written there
func TestHiddenProjectNotifiesFollowers(t *testing.T) {
	noFloodControl(t)
	project := newTestProject(t, 12, "hidden followers", true)
	follower, owner := newTestUser(t, 11), newTestUser(t, 12)
	if err := follower.Follow(project); err != nil {
		t.Fatal(err)
	}
	hidden := false
	if err := owner.UpdateProject(project, &nerdz.ProjectUpdate{Visible: &hidden}); err != nil {
		t.Fatal(err)
	}
	if follower.CanSee(project) {
		t.Fatal("the follower should not see the project")
	}
	post := nerdz.ProjectPost{}
	post.To, post.Message = project.ID(), "members only secret"
	if err := owner.Add(&post); err != nil {
		t.Fatal(err)
	}
	list, err := follower.Notifications(30, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if n := find(list, nerdz.NotificationProjectPost, post.Hpid); n != nil {
		t.Fatalf("who can't see the project gets a notification with the post: %q", n.Preview)
	}
}

// The same, for who commented and can no longer see the project
func TestHiddenProjectNotifiesCommenters(t *testing.T) {
	noFloodControl(t)
	project := newTestProject(t, 12, "hidden commenters", true)
	guest, owner := newTestUser(t, 11), newTestUser(t, 12)
	post := nerdz.ProjectPost{}
	post.To, post.Message = project.ID(), "public"
	if err := owner.Add(&post); err != nil {
		t.Fatal(err)
	}
	if err := guest.Add(&nerdz.ProjectPostComment{Hpid: post.Hpid, Message: "hi"}); err != nil {
		t.Fatal(err)
	}
	execute(t, `UPDATE groups SET visible = false WHERE counter = $1`, project.ID())
	if err := owner.Add(&nerdz.ProjectPostComment{Hpid: post.Hpid, Message: "members only comment"}); err != nil {
		t.Fatal(err)
	}
	list, err := guest.Notifications(30, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if n := find(list, nerdz.NotificationProjectComment, post.Hpid); n != nil {
		t.Fatalf("who can't see the project gets a notification with the comment: %q", n.Preview)
	}
}
