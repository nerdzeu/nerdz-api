package nerdz_test

import (
	"fmt"
	"testing"
)

// The pages of the notifications don't repeat the comments of a post already returned
func TestNotificationPages(t *testing.T) {
	noFloodControl(t)
	const reader = 11
	user := newTestUser(t, reader)
	posts := []uint64{}
	for i := range 2 {
		hpid := insert(t, `INSERT INTO posts("from", "to", pid, message, lang, "time") VALUES (12, 12, 0, $1, 'en', now()) RETURNING hpid`, fmt.Sprint("pages ", i))
		defer execute(t, `DELETE FROM posts WHERE hpid = $1`, hpid)
		posts = append(posts, hpid)
	}
	execute(t, `DELETE FROM notification_history WHERE "to" = $1`, reader)
	_ = user.MarkNotificationsRead()
	execute(t, `DELETE FROM notification_history WHERE "to" = $1`, reader)
	// read comments on the first post, one an hour, and one on the second, older
	for i := range 40 {
		execute(t, `INSERT INTO notification_history("to", type, "from", board, hpid, "time")
			VALUES ($1, 'user_comment', 12, 12, $2, timezone('utc', now()) - $3 * interval '1 hour')`, reader, posts[0], i+1)
	}
	execute(t, `INSERT INTO notification_history("to", type, "from", board, hpid, "time")
			VALUES ($1, 'user_comment', 12, 12, $2, timezone('utc', now()) - interval '100 hour')`, reader, posts[1])

	page, err := user.Notifications(1, nil, false)
	if err != nil || len(page) != 1 || page[0].Hpid != posts[0] {
		t.Fatalf("first page: %v %+v", err, page)
	}
	next, _ := user.Notifications(1, &page[0].Time, false)
	if len(next) != 1 || next[0].Hpid != posts[1] {
		t.Errorf("the second page repeats the post %d of the first (count %d, then %d)", posts[0], page[0].Count, next[0].Count)
	}
}
