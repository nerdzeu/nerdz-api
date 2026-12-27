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

package nerdz_test

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// The feed events of what is written, and who can see it: for the posts, exactly the users whose
// home shows them.
func TestFeed(t *testing.T) {
	db := nerdz.Db().DB()
	var users []uint64
	rows, err := db.Query(`SELECT counter FROM users WHERE counter NOT IN (SELECT "user" FROM ban) ORDER BY counter`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id uint64
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		users = append(users, id)
	}
	if err = rows.Err(); err != nil || len(users) < 6 {
		t.Fatalf("%d users: %v", len(users), err)
	}
	_ = rows.Close()
	author, board, hater, member := users[0], users[1], users[2], users[3]

	noFloodControl(t)
	execute(t, `CREATE TABLE test_blacklist AS SELECT * FROM blacklist`)
	t.Cleanup(func() {
		execute(t, `DELETE FROM blacklist`)
		execute(t, `INSERT INTO blacklist SELECT * FROM test_blacklist`)
		execute(t, `DROP TABLE test_blacklist`)
	})
	execute(t, `DELETE FROM blacklist`)
	project := insert(t, `INSERT INTO groups(name, description, visible) VALUES ('feed test', 'x', FALSE) RETURNING counter`)
	t.Cleanup(func() {
		execute(t, `DELETE FROM posts WHERE message = 'feed'`)
		execute(t, `DELETE FROM groups_posts WHERE "to" = $1`, project)
		execute(t, `DELETE FROM groups WHERE counter = $1`, project)
	})
	execute(t, `INSERT INTO groups_owners("from", "to") VALUES ($1, $2)`, author, project)
	execute(t, `INSERT INTO groups_members("from", "to") VALUES ($1, $2)`, member, project)

	connection, err := nerdz.Configuration.ConnectionString()
	if err != nil {
		t.Fatal(err)
	}
	listener := pq.NewListener(connection, time.Second, time.Minute, nil)
	defer func() { _ = listener.Close() }()
	if err = listener.Listen(hub.FeedChannel); err != nil {
		t.Fatal(err)
	}
	event := func(want hub.FeedEvent) {
		t.Helper()
		select {
		case n := <-listener.Notify:
			var got hub.FeedEvent
			if err := json.Unmarshal([]byte(n.Extra), &got); err != nil || got != want {
				t.Errorf("event %s (%v), want %+v", n.Extra, err, want)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("no event, want %+v", want)
		}
	}

	const post = `INSERT INTO posts("from", "to", message, lang) VALUES ($1, $2, 'feed', 'en') RETURNING hpid`
	const projectPost = `INSERT INTO groups_posts("from", "to", message, lang) VALUES ($1, $2, 'feed', 'en') RETURNING hpid`
	onBoard := nerdz.PostRef{Kind: nerdz.UserKind, Hpid: insert(t, post, author, board)}
	event(hub.FeedEvent{What: hub.FeedPost, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Board: board, From: author})
	inProject := nerdz.PostRef{Kind: nerdz.ProjectKind, Hpid: insert(t, projectPost, author, project)}
	event(hub.FeedEvent{What: hub.FeedPost, Kind: nerdz.ProjectKind, Hpid: inProject.Hpid, Board: project, From: author})

	message := func(post nerdz.PostRef, from uint64) nerdz.FeedMessage {
		if post.Kind == nerdz.ProjectKind {
			return nerdz.FeedMessage{Kind: post.Kind, Board: project, From: from}
		}
		return nerdz.FeedMessage{Kind: post.Kind, Board: board, From: from}
	}
	inHome := func(post nerdz.PostRef) (ids []uint64) {
		t.Helper()
		kind := uint8(nerdz.UserPostID)
		if post.Kind == nerdz.ProjectKind {
			kind = nerdz.ProjectPostID
		}
		for _, id := range users {
			user, err := nerdz.NewUser(id)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range *user.Home(nerdz.PostlistOptions{N: 20}) {
				if m.Hpid == post.Hpid && m.Type == kind {
					ids = append(ids, id)
				}
			}
		}
		return ids
	}
	check := func(when string, post nerdz.PostRef, want ...uint64) {
		t.Helper()
		got := nerdz.PostReaders(message(post, author), users)
		slices.Sort(got)
		if home := inHome(post); !slices.Equal(got, home) {
			t.Errorf("%s: the feed tells %v, the post is in the home of %v", when, got, home)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the feed tells %v, want %v", when, got, want)
		}
	}
	but := func(excluded ...uint64) []uint64 {
		return slices.DeleteFunc(slices.Clone(users), func(u uint64) bool { return slices.Contains(excluded, u) })
	}
	comments := func(when string, post nerdz.PostRef, want []uint64) {
		t.Helper()
		got := nerdz.CommentReaders(message(post, member), users)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the feed tells %v of the comment, want %v", when, got, want)
		}
	}

	check("no blacklist", onBoard, users...)
	check("hidden project", inProject, author, member)

	comment := insert(t, `INSERT INTO comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'one') RETURNING hcid`, member, board, onBoard.Hpid)
	event(hub.FeedEvent{What: hub.FeedComment, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Hcid: comment, Board: board, From: member})
	projectComment := insert(t, `INSERT INTO groups_comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'one') RETURNING hcid`, member, project, inProject.Hpid)
	event(hub.FeedEvent{What: hub.FeedComment, Kind: nerdz.ProjectKind, Hpid: inProject.Hpid, Hcid: projectComment, Board: project, From: member})
	comments("no blacklist", onBoard, users)
	comments("hidden project", inProject, []uint64{author, member})

	// a longer comment is an event, a comment that stays the same is not
	execute(t, `UPDATE comments SET message = message WHERE hcid = $1`, comment)
	execute(t, `UPDATE comments SET message = 'one, two' WHERE hcid = $1`, comment)
	event(hub.FeedEvent{What: hub.FeedComment, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Hcid: comment, Board: board, From: member})

	execute(t, `INSERT INTO blacklist("from", "to", motivation) VALUES ($1, $2, '')`, hater, author)
	check("the author in the blacklist", onBoard, but(hater)...)
	execute(t, `DELETE FROM blacklist`)
	execute(t, `INSERT INTO blacklist("from", "to", motivation) VALUES ($1, $2, '')`, hater, board)
	check("the board in the blacklist", onBoard, but(hater)...)
	execute(t, `DELETE FROM blacklist`)
	execute(t, `INSERT INTO blacklist("from", "to", motivation) VALUES ($1, $2, '')`, hater, member)
	comments("the author of the comment in the blacklist", onBoard, but(hater))
	execute(t, `DELETE FROM blacklist`)
	execute(t, `INSERT INTO blacklist("from", "to", motivation) VALUES ($1, $2, '')`, board, hater)
	comments("in the blacklist of the board", onBoard, but(hater))
	execute(t, `DELETE FROM blacklist`)

	execute(t, `UPDATE groups SET visible = TRUE WHERE counter = $1`, project)
	check("visible project", inProject, users...)
	comments("visible project", inProject, users)
	if got := nerdz.PostReaders(message(onBoard, author), nil); len(got) != 0 {
		t.Errorf("nobody asked, got %v", got)
	}

	// edited and deleted. What does not change is not an event; the comments deleted with their
	// post are not either: the next event is the one of the project
	execute(t, `UPDATE posts SET message = message WHERE hpid = $1`, onBoard.Hpid)
	execute(t, `UPDATE posts SET message = 'edited' WHERE hpid = $1`, onBoard.Hpid)
	event(hub.FeedEvent{What: hub.FeedPostEdit, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Board: board, From: author})
	execute(t, `DELETE FROM comments WHERE hcid = $1`, comment)
	event(hub.FeedEvent{What: hub.FeedCommentDelete, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Hcid: comment, Board: board, From: member})
	last := insert(t, `INSERT INTO comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'one') RETURNING hcid`, member, board, onBoard.Hpid)
	event(hub.FeedEvent{What: hub.FeedComment, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Hcid: last, Board: board, From: member})
	execute(t, `DELETE FROM posts WHERE hpid = $1`, onBoard.Hpid)
	event(hub.FeedEvent{What: hub.FeedPostDelete, Kind: nerdz.UserKind, Hpid: onBoard.Hpid, Board: board, From: author})
	execute(t, `UPDATE groups_posts SET message = 'edited' WHERE hpid = $1`, inProject.Hpid)
	event(hub.FeedEvent{What: hub.FeedPostEdit, Kind: nerdz.ProjectKind, Hpid: inProject.Hpid, Board: project, From: author})
	execute(t, `DELETE FROM groups_comments WHERE hcid = $1`, projectComment)
	event(hub.FeedEvent{What: hub.FeedCommentDelete, Kind: nerdz.ProjectKind, Hpid: inProject.Hpid, Hcid: projectComment, Board: project, From: member})
	execute(t, `DELETE FROM groups_posts WHERE hpid = $1`, inProject.Hpid)
	event(hub.FeedEvent{What: hub.FeedPostDelete, Kind: nerdz.ProjectKind, Hpid: inProject.Hpid, Board: project, From: author})
}
