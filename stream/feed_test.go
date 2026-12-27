/*
Copyright (C) 2016-2026 Paolo Galeone <nessuno@nerdz.eu>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <http://www.gnu.org/licenses/>.
*/

package stream

import (
	"slices"
	"strings"
	"testing"

	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// installReaders replaces the database of the feed: every user but hidden sees everything
func installReaders(t *testing.T, hidden uint64) (queries *int) {
	oldPost, oldComment := postReaders, commentReaders
	t.Cleanup(func() { postReaders, commentReaders = oldPost, oldComment })
	queries = new(int)
	see := func(users []uint64) []uint64 {
		*queries++
		return slices.DeleteFunc(slices.Clone(users), func(u uint64) bool { return u == hidden })
	}
	postReaders = func(_ nerdz.FeedMessage, users []uint64) []uint64 { return see(users) }
	commentReaders = func(_ nerdz.FeedMessage, users []uint64) []uint64 { return see(users) }
	return queries
}

func next(c *follower) string {
	select {
	case m := <-c.out:
		return m
	default:
		return ""
	}
}

func TestFeedPosts(t *testing.T) {
	queries := installReaders(t, 3)
	f := newFeed()
	post := hub.FeedEvent{What: hub.FeedPost, Kind: nerdz.UserKind, Hpid: 7, Board: 5, From: 6}
	f.deliver(post)
	if *queries != 0 {
		t.Error("nobody is connected: the database was asked")
	}
	one, leave := f.follow(1)
	tab, _ := f.follow(1)
	two, _ := f.follow(2)
	three, _ := f.follow(3)
	f.deliver(post)
	want := `{"data":{"type":"feed","what":"post","kind":"user","hpid":7,"board":5}}`
	for _, c := range []*follower{one, tab, two} {
		if m := next(c); m != want {
			t.Errorf("user %d got %q", c.user, m)
		}
	}
	if m := next(three); m != "" {
		t.Errorf("who can't see the post got %q", m)
	}
	if *queries != 1 {
		t.Errorf("%d queries for an event", *queries)
	}
	leave()
	f.deliver(post)
	if next(one) != "" || next(tab) != want {
		t.Error("only the connection that left stops getting the events")
	}
	// a client that does not read blocks nobody
	for range 100 {
		f.deliver(post)
	}
}

func TestFeedCommentsOnlyOfWatchedPosts(t *testing.T) {
	installReaders(t, 3)
	f := newFeed()
	comment := hub.FeedEvent{What: hub.FeedComment, Kind: nerdz.ProjectKind, Hpid: 7, Hcid: 9, Board: 5, From: 6}
	want := `{"data":{"type":"feed","what":"comment","kind":"project","hpid":7,"hcid":9,"board":5}}`
	c, _ := f.follow(1)
	hidden, _ := f.follow(3)
	got := func(message string) string {
		f.receive(c, message)
		f.receive(hidden, message)
		f.deliver(comment)
		if m := next(hidden); m != "" {
			t.Errorf("who can't see the comment got %q", m)
		}
		return next(c)
	}
	f.deliver(comment)
	if m := next(c); m != "" {
		t.Errorf("nothing watched, got %q", m)
	}
	if m := got(`{"watch":[{"kind":"user","hpid":7},{"kind":"project","hpid":8}]}`); m != "" {
		t.Errorf("other posts watched, got %q", m)
	}
	if m := got(`{"watch":[{"kind":"project","hpid":7}]}`); m != want {
		t.Errorf("watched, got %q", m)
	}
	// a deleted one too, for who watches; a deleted post for everyone
	comment.What = hub.FeedCommentDelete
	f.deliver(comment)
	if m := next(c); m != strings.Replace(want, `"comment"`, `"comment_delete"`, 1) {
		t.Errorf("deleted, got %q", m)
	}
	comment.What = hub.FeedComment
	f.deliver(hub.FeedEvent{What: hub.FeedPostDelete, Kind: nerdz.UserKind, Hpid: 100, Board: 5, From: 6})
	if m := next(c); m != `{"data":{"type":"feed","what":"post_delete","kind":"user","hpid":100,"board":5}}` {
		t.Errorf("post deleted, got %q", m)
	}
	// not a list of posts: what was watched stays
	for _, message := range []string{"", "hello", `{}`, `{"watch":3}`, `[]`} {
		if m := got(message); m != want {
			t.Errorf("after %q got %q", message, m)
		}
	}
	if m := got(`{"watch":[]}`); m != "" {
		t.Errorf("no longer watched, got %q", m)
	}
	f.receive(c, `{"watch":[`+strings.TrimSuffix(strings.Repeat(`{"kind":"user","hpid":1},`, 10), ",")+`]}`)
	if len(c.watched) != 1 {
		t.Errorf("%d posts watched, want 1", len(c.watched))
	}
}

func TestSessionSendsTheFeed(t *testing.T) {
	sent, closed, done := make(chan string, 1), make(chan struct{}), make(chan struct{})
	feed := make(chan string, 1)
	s := &session{user: 1, token: "t", feed: feed, send: func(m string) error { sent <- m; return nil }}
	go func() { s.run(nil, closed, nil, nil); close(done) }()
	feed <- "message"
	if m := <-sent; m != "message" {
		t.Errorf("got %q", m)
	}
	close(closed)
	if !returned(done) {
		t.Fatal("run did not return")
	}
}
