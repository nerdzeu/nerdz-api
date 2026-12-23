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
	"fmt"
	"strings"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// insertID runs an INSERT … RETURNING and returns the id
func insertID(t *testing.T, query string, args ...any) (id uint64) {
	t.Helper()
	if err := nerdz.Db().DB().QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return id
}

// deleteAtEnd deletes the rows of table whose column key is id when the test ends: the flood
// limits of the next tests count them
func deleteAtEnd(t *testing.T, table, key string, id uint64) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := nerdz.Db().DB().Exec(`DELETE FROM `+table+` WHERE `+key+` = $1`, id); err != nil {
			t.Error(err)
		}
	})
}

// noFloodLimits lifts the flood limits of the database (not under test here) until the test ends
func noFloodLimits(t *testing.T) {
	t.Helper()
	db := nerdz.Db().DB()
	if _, err := db.Exec(`CREATE TABLE flood_limits_saved AS SELECT * FROM flood_limits; UPDATE flood_limits SET time = '0'`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(`UPDATE flood_limits f SET time = s.time FROM flood_limits_saved s WHERE s.table_name = f.table_name;
			DROP TABLE flood_limits_saved`); err != nil {
			t.Error(err)
		}
	})
}

// The tags [quote=<hcid>|u] and [quote=<hcid>|p] become the comment on save, as on the website.
func TestQuotes(t *testing.T) {
	noFloodLimits(t)
	post := (*me.Postlist(nerdz.PostlistOptions{N: 1}))[0].(*nerdz.UserPost)
	hcid := insertID(t, `INSERT INTO comments("from", "to", hpid, message) VALUES ($1, $2, $3, E'to **quote**\n\ntwice') RETURNING hcid`,
		other.ID(), post.To, post.Hpid)
	deleteAtEnd(t, "comments", "hcid", hcid)
	board, err := nerdz.NewUser(post.To)
	if err != nil {
		t.Fatal(err)
	}
	quote := fmt.Sprintf("[commentquote=[user]%s[/user] <small>[→ c%d](/%s.%d#c%d)</small>]\nto **quote**\n\ntwice\n[/commentquote]",
		other.Username, hcid, board.Username, post.Pid, hcid)

	// a comment, then its edit; the tag of a comment that does not exist disappears
	comment := nerdz.UserPostComment{Hpid: post.Hpid, Message: fmt.Sprintf("[quote=%d|u]\nmy reply", hcid)}
	if err := me.Add(&comment); err != nil {
		t.Fatalf("Add: %v", err)
	}
	deleteAtEnd(t, "comments", "hcid", comment.Hcid)
	if want := quote + "\n\nmy reply"; comment.Message != want {
		t.Fatalf("comment:\n%q\nwant:\n%q", comment.Message, want)
	}
	saved, err := nerdz.NewUserPostComment(comment.Hcid)
	if err != nil || saved.Message != comment.Message {
		t.Fatalf("saved comment: %v, %v", saved, err)
	}

	// more than ten: the others are dropped
	newPost := nerdz.UserPost{Post: nerdz.Post{To: me.ID(), Message: strings.Repeat(fmt.Sprintf("[quote=%d|U]", hcid), 12) + "end [quote=999999999|u][quote=99999999999999999999|u]"}}
	if err := me.Add(&newPost); err != nil {
		t.Fatalf("Add: %v", err)
	}
	deleteAtEnd(t, "posts", "hpid", newPost.Hpid)
	if n := strings.Count(newPost.Message, quote); n != 10 || !strings.HasSuffix(newPost.Message, "[/commentquote]\nend") {
		t.Fatalf("%d quotes in %q", n, newPost.Message)
	}

	// a message without tags is stored as written
	newPost.Message = "a\n\n\n\nb [quote]x[/quote]"
	if err := me.Edit(&newPost); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if newPost.Message != "a\n\n\n\nb [quote]x[/quote]" {
		t.Fatalf("edited without quotes: %q", newPost.Message)
	}
	newPost.Message = fmt.Sprintf("see [quote=%d|u]", hcid)
	if err := me.Edit(&newPost); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if want := "see \n" + quote; newPost.Message != want {
		t.Fatalf("edited:\n%q\nwant:\n%q", newPost.Message, want)
	}
}

// The comments of a project that is not visible are quoted only by its members and owners.
func TestQuotesOfProjects(t *testing.T) {
	noFloodLimits(t)
	var project, owner uint64
	if err := nerdz.Db().DB().QueryRow(`SELECT g.counter, o."from" FROM groups g JOIN groups_owners o ON o."to" = g.counter
		WHERE EXISTS (SELECT 1 FROM groups_posts p WHERE p."to" = g.counter) ORDER BY g.counter LIMIT 1`).Scan(&project, &owner); err != nil {
		t.Fatal(err)
	}
	var hpid, outsider uint64
	if err := nerdz.Db().DB().QueryRow(`SELECT hpid FROM groups_posts WHERE "to" = $1 ORDER BY hpid LIMIT 1`, project).Scan(&hpid); err != nil {
		t.Fatal(err)
	}
	if err := nerdz.Db().DB().QueryRow(`SELECT counter FROM users u WHERE counter <> $2
		AND NOT EXISTS (SELECT 1 FROM groups_members m WHERE m."from" = u.counter AND m."to" = $1)
		AND NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."to" = u.counter OR b."from" = u.counter)
		ORDER BY counter LIMIT 1`, project, owner).Scan(&outsider); err != nil {
		t.Fatal(err)
	}
	hcid := insertID(t, `INSERT INTO groups_comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'project secret') RETURNING hcid`,
		owner, project, hpid)
	deleteAtEnd(t, "groups_comments", "hcid", hcid)

	quoted := func(id uint64) string {
		t.Helper()
		user, err := nerdz.NewUser(id)
		if err != nil {
			t.Fatal(err)
		}
		post := nerdz.UserPost{Post: nerdz.Post{To: id, Message: fmt.Sprintf("look [quote=%d|p]", hcid)}}
		if err := user.Add(&post); err != nil {
			t.Fatalf("Add: %v", err)
		}
		deleteAtEnd(t, "posts", "hpid", post.Hpid)
		return post.Message
	}
	setVisible := func(visible bool) {
		t.Helper()
		if _, err := nerdz.Db().DB().Exec(`UPDATE groups SET visible = $2 WHERE counter = $1`, project, visible); err != nil {
			t.Fatal(err)
		}
	}

	setVisible(false)
	if got := quoted(outsider); got != "look" {
		t.Fatalf("an outsider quotes a hidden project: %q", got)
	}
	if got := quoted(owner); !strings.Contains(got, "\nproject secret\n[/commentquote]") {
		t.Fatalf("the owner can't quote the project: %q", got)
	}
}
