package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// Removing a vote used to change the shared Db(): the other queries ran on the wrong table.
func TestDeleteDuringQueries(t *testing.T) {
	var hpid uint64
	if err := nerdz.Db().DB().QueryRow(`SELECT min(hpid) FROM posts`).Scan(&hpid); err != nil {
		t.Fatal(err)
	}
	post, err := nerdz.NewUserPost(hpid)
	if err != nil {
		t.Fatal(err)
	}
	voter, err := nerdz.NewUser(1)
	if err != nil {
		t.Fatal(err)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = voter.Vote(post, 0)
			}
		}
	}()
	for range 300 {
		if user, err := nerdz.NewUser(3); err != nil || user.ID() != 3 {
			t.Errorf("NewUser(3): %d, %v", user.ID(), err)
			break
		}
	}
	close(stop)
	<-done
}

// The id 0 is of no row: it used to select any.
func TestZeroID(t *testing.T) {
	if user, err := nerdz.NewUser(0); err == nil {
		t.Errorf("NewUser(0) is the user %d", user.ID())
	}
	if post, err := nerdz.NewUserPost(0); err == nil {
		t.Errorf("NewUserPost(0) is the post %d", post.ID())
	}
	if project, err := nerdz.NewProject(0); err == nil {
		t.Errorf("NewProject(0) is the project %d", project.ID())
	}
}
