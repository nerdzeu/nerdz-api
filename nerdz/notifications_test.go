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
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// find returns the notification of type t about the post hpid
func find(list []*nerdz.NotificationTO, t string, hpid uint64) *nerdz.NotificationTO {
	for _, n := range list {
		if n.Type == t && n.Hpid == hpid {
			return n
		}
	}
	return nil
}

// A notification read through the API stays in the list, as read: it goes to the history
// that the website shows too.
func TestNotificationHistory(t *testing.T) {
	if err := me.MarkNotificationsRead(); err != nil {
		t.Fatalf("MarkNotificationsRead: %v", err)
	}

	var hpid uint64
	if err := nerdz.Db().DB().QueryRow(`SELECT hpid FROM posts WHERE "from" = $1 AND "to" = $1 ORDER BY hpid DESC LIMIT 1`, me.ID()).Scan(&hpid); err != nil {
		t.Fatalf("a post of %d on its profile: %v", me.ID(), err)
	}
	// the comment trigger notifies the author of the post
	if _, err := nerdz.Db().DB().Exec(`INSERT INTO comments("from", "to", hpid, message) VALUES ($1, $2, $3, 'history test')`, other.ID(), me.ID(), hpid); err != nil {
		t.Fatalf("comment: %v", err)
	}

	unread, err := me.Notifications(30, nil, true)
	if err != nil {
		t.Fatalf("Notifications: %v", err)
	}
	if n := find(unread, nerdz.NotificationUserComment, hpid); n == nil || n.Read {
		t.Fatalf("the comment should be an unread notification, got %+v", n)
	}

	if err = me.MarkPostNotificationsRead(hpid, false); err != nil {
		t.Fatalf("MarkPostNotificationsRead: %v", err)
	}

	if unread, err = me.Notifications(30, nil, true); err != nil {
		t.Fatalf("Notifications: %v", err)
	}
	if n := find(unread, nerdz.NotificationUserComment, hpid); n != nil {
		t.Fatalf("the comment should not be unread any more, got %+v", n)
	}

	all, err := me.Notifications(30, nil, false)
	if err != nil {
		t.Fatalf("Notifications: %v", err)
	}
	n := find(all, nerdz.NotificationUserComment, hpid)
	if n == nil {
		t.Fatalf("the comment read should stay in the list, from the history")
	}
	if !n.Read || n.From == nil || n.From.ID != other.ID() || n.Pid == 0 {
		t.Fatalf("the comment should be read, from %d, with its pid: got %+v", other.ID(), n)
	}

	var inHistory int
	if err = nerdz.Db().DB().QueryRow(`SELECT COUNT(*) FROM notification_history WHERE "to" = $1 AND type = 'user_comment' AND hpid = $2`, me.ID(), hpid).Scan(&inHistory); err != nil || inHistory == 0 {
		t.Fatalf("notification_history should have the comment: %d, %v", inHistory, err)
	}

	count, err := me.NotificationCount()
	if err != nil {
		t.Fatalf("NotificationCount: %v", err)
	}
	if count.Notifications != 0 {
		t.Fatalf("no notification should be unread, got %d", count.Notifications)
	}

	if known, err := me.MarkNotificationRead(nerdz.NotificationFollower, other.ID(), 0); err != nil || !known {
		t.Fatalf("MarkNotificationRead(follower) = %v, %v", known, err)
	}
	if known, err := me.MarkNotificationRead("nope", 0, 0); err != nil || known {
		t.Fatalf("MarkNotificationRead of an unknown type = %v, %v: want false, nil", known, err)
	}
}

// A reaction notifies the author of the message, once for each user, until it is taken back;
// the votes notify when they become a multiple of 5
func TestReactionAndVoteNotifications(t *testing.T) {
	db := nerdz.Db().DB()
	exec := func(query string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	unread := func() []*nerdz.NotificationTO {
		t.Helper()
		list, err := me.Notifications(100, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		count, err := me.NotificationCount()
		if err != nil || count.Notifications != int64(len(list)) {
			t.Fatalf("%d unread notifications, the count is %+v, %v", len(list), count, err)
		}
		return list
	}
	if err := me.MarkNotificationsRead(); err != nil {
		t.Fatal(err)
	}

	var hpid, hcid, groupPost, pmid, voter uint64
	if err := db.QueryRow(`INSERT INTO posts("from", "to", message) VALUES ($1, $1, 'my :party_cat: post') RETURNING hpid`, me.ID()).Scan(&hpid); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO comments("from", "to", hpid, message) VALUES ($1, $1, $2, 'my comment') RETURNING hcid`, me.ID(), hpid).Scan(&hcid); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT hpid FROM groups_posts WHERE "from" = $1 LIMIT 1`, me.ID()).Scan(&groupPost); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO pms("from", "to", message) VALUES ($1, $2, 'my pm') RETURNING pmid`, me.ID(), other.ID()).Scan(&pmid); err != nil {
		t.Fatal(err)
	}
	// the other tests count the messages of the conversation
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM pms WHERE pmid = $1`, pmid)
		_, _ = db.Exec(`DELETE FROM posts WHERE hpid = $1`, hpid)
	})
	react := func(table, key string, id, from uint64, name string) {
		t.Helper()
		exec(`INSERT INTO `+table+`(`+key+`, "from", reaction) SELECT $1, $2, id FROM reaction_images WHERE name = $3`, id, from, name)
	}

	// one's own reactions are not news
	react("reactions", "hpid", hpid, me.ID(), "heart")
	if list := unread(); len(list) != 0 {
		t.Fatalf("my reaction to my post: %+v", list[0])
	}

	// two reactions, one notification
	react("reactions", "hpid", hpid, other.ID(), "heart")
	react("reactions", "hpid", hpid, other.ID(), "fire")
	list := unread()
	if len(list) != 1 || list[0].Type != nerdz.NotificationUserReaction || list[0].Hpid != hpid || list[0].Hcid != 0 ||
		list[0].Pid == 0 || list[0].From == nil || list[0].From.ID != other.ID() || list[0].Preview != "my :party_cat: post" {
		t.Fatalf("two reactions to the post: %d, %+v", len(list), list[0])
	}

	// taken back: it goes with the last one
	exec(`DELETE FROM reactions WHERE "from" = $1 AND reaction = (SELECT id FROM reaction_images WHERE name = 'heart')`, other.ID())
	if list = unread(); len(list) != 1 {
		t.Fatalf("one reaction left: %d", len(list))
	}
	exec(`DELETE FROM reactions WHERE "from" = $1`, other.ID())
	if list = unread(); len(list) != 0 {
		t.Fatalf("no reaction left: %d", len(list))
	}

	react("reactions", "hpid", hpid, other.ID(), "heart")
	react("comment_reactions", "hcid", hcid, other.ID(), "heart")
	react("groups_reactions", "hpid", groupPost, other.ID(), "heart")
	react("pm_reactions", "pmid", pmid, other.ID(), "heart")
	if list = unread(); len(list) != 4 {
		t.Fatalf("a post, a comment, a project's post, a private message: %d", len(list))
	}
	comment := false
	for _, n := range list {
		comment = comment || n.Hcid == hcid && n.Hpid == hpid && n.Preview == "my comment"
	}
	if !comment {
		t.Fatal("the reaction to the comment has its hcid and its post")
	}

	// the post is read with its comments, the rest is not
	if err := me.MarkPostNotificationsRead(hpid, false); err != nil {
		t.Fatal(err)
	}
	if list = unread(); len(list) != 2 {
		t.Fatalf("the project's post and the private message: %d", len(list))
	}
	if known, err := me.MarkNotificationRead(nerdz.NotificationPmReaction, other.ID(), 0); err != nil || !known {
		t.Fatalf("MarkNotificationRead(pm_reaction) = %v, %v", known, err)
	}
	if err := me.MarkNotificationsRead(); err != nil {
		t.Fatal(err)
	}
	if list = unread(); len(list) != 0 {
		t.Fatalf("all read: %d", len(list))
	}

	// they stay in the history, with what they are about
	all, err := me.Notifications(100, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, n := range all {
		seen[n.Type]++
		if n.Type == nerdz.NotificationPmReaction && (n.Pmid != pmid || n.Preview != "my pm") {
			t.Fatalf("the private message: %+v", n)
		}
	}
	if seen[nerdz.NotificationUserReaction] != 2 || seen[nerdz.NotificationProjectReaction] != 1 || seen[nerdz.NotificationPmReaction] != 1 {
		t.Fatalf("the history: %v", seen)
	}

	// read, then taken back and added again: not news
	exec(`DELETE FROM reactions WHERE "from" = $1`, other.ID())
	react("reactions", "hpid", hpid, other.ID(), "fire")
	if list = unread(); len(list) != 0 {
		t.Fatalf("the same user again: %d", len(list))
	}

	// the votes: nothing up to 4, the 5th, not again when a vote is taken back and given again
	var voters []uint64
	rows, err := db.Query(`SELECT u.counter FROM users u WHERE u.counter <> $1
		AND NOT EXISTS (SELECT 1 FROM blacklist b WHERE u.counter IN (b."from", b."to")) ORDER BY u.counter LIMIT 10`, me.ID())
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		if err = rows.Scan(&voter); err != nil {
			t.Fatal(err)
		}
		voters = append(voters, voter)
	}
	_ = rows.Close()
	if len(voters) != 10 {
		t.Fatalf("%d voters", len(voters))
	}
	vote := func(i int, v int) {
		t.Helper()
		exec(`INSERT INTO comment_thumbs(hcid, "from", vote) VALUES ($1, $2, $3)`, hcid, voters[i], v)
		// the flood control
		exec(`UPDATE comment_thumbs SET "time" = "time" - INTERVAL '1 hour'`)
	}
	for i := 0; i < 4; i++ {
		vote(i, 1-2*(i%2))
	}
	vote(0, -1) // changed: still 4
	if list = unread(); len(list) != 0 {
		t.Fatalf("4 votes: %+v", list[0])
	}
	vote(4, 1)
	list = unread()
	if len(list) != 1 || list[0].Type != nerdz.NotificationUserVotes || list[0].Votes != 5 || list[0].Hcid != hcid ||
		list[0].Hpid != hpid || list[0].From != nil || list[0].Preview != "my comment" {
		t.Fatalf("5 votes: %d, %+v", len(list), list)
	}
	if err = me.MarkPostNotificationsRead(hpid, false); err != nil {
		t.Fatal(err)
	}
	vote(4, 0)
	vote(4, 1)
	if list = unread(); len(list) != 0 {
		t.Fatalf("5 votes again: %d", len(list))
	}
	for i := 5; i < 10; i++ {
		vote(i, 1)
	}
	if list = unread(); len(list) != 1 || list[0].Votes != 10 {
		t.Fatalf("10 votes: %d", len(list))
	}

	// the post's notifications are off
	exec(`INSERT INTO posts_no_notify("user", hpid) VALUES ($1, $2)`, me.ID(), hpid)
	react("reactions", "hpid", hpid, voters[3], "fire")
	if list = unread(); len(list) != 1 {
		t.Fatalf("a reaction to a silenced post: %d", len(list))
	}

	// the comment goes, and its notifications, read or not
	exec(`DELETE FROM comments WHERE hcid = $1`, hcid)
	if all, err = me.Notifications(100, nil, false); err != nil {
		t.Fatal(err)
	}
	for _, n := range all {
		if n.Hcid == hcid {
			t.Fatalf("a deleted comment: %+v", n)
		}
	}
}
