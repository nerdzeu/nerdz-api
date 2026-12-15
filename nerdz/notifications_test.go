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
