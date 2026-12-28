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

package nerdz

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/nerdzeu/nerdz-api/utils"
)

// Notification types, the same names used by the real time notifications
const (
	NotificationUserComment    = "user_comment"
	NotificationProjectComment = "project_comment"
	NotificationUserPost       = "user_post"
	NotificationProjectPost    = "project_post"
	NotificationFollower       = "follower"
	NotificationProjectFollow  = "project_follower"
	NotificationProjectMember  = "project_member"
	NotificationProjectOwner   = "project_owner"
	NotificationUserMention    = "user_mention"
	NotificationProjectMention = "project_mention"
	// A user reacted to a post or a comment (Hcid) of the user on a profile or in a project, or
	// to a private message (014_reaction_notifications.sql)
	NotificationUserReaction    = "user_reaction"
	NotificationProjectReaction = "project_reaction"
	NotificationPmReaction      = "pm_reaction"
	// The votes of a post or a comment (Hcid) of the user became Votes, a multiple of 5
	NotificationUserVotes    = "user_votes"
	NotificationProjectVotes = "project_votes"
)

// NotificationUserTO is the user that generated a notification
//
// swagger:model
type NotificationUserTO struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
}

// NotificationBoardTO is the board (profile or project) a notification refers to
//
// swagger:model
type NotificationBoardTO struct {
	// user or project
	Type string `json:"type"`
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// NotificationTO is a notification of the current user.
// Comments on the same post are grouped: From is the last user that commented,
// Count the number of comments and Others the other users that commented.
//
// swagger:model
type NotificationTO struct {
	Type  string               `json:"type"`
	From  *NotificationUserTO  `json:"from"`
	Board *NotificationBoardTO `json:"board"`
	Pid   uint64               `json:"pid,omitempty"`
	Hpid  uint64               `json:"hpid,omitempty"`
	// Hcid is the comment, of the post Hpid, that got the reaction or the votes: without it, the
	// post did. Pmid is the private message that got the reaction.
	Hcid uint64 `json:"hcid,omitempty"`
	Pmid uint64 `json:"pmid,omitempty"`
	// Votes is how many votes the message had, up and down together: From is null
	Votes     int       `json:"votes,omitempty"`
	Time      time.Time `json:"time"`
	Timestamp int64     `json:"timestamp"`
	Read      bool      `json:"read"`
	Count     int       `json:"count"`
	Others    []string  `json:"others"`
	// Preview is the text the notification is about, as plain text: the post, the newest
	// comment by someone else (PreviewFrom names its author), the message with the mention, or
	// the user's message that got the reaction or the votes.
	// Empty for the notifications that are not about a post.
	Preview     string `json:"preview"`
	PreviewFrom string `json:"previewFrom,omitempty"`
}

// NotificationCountTO is the number of unread notifications and conversations
//
// swagger:model
type NotificationCountTO struct {
	Notifications int64 `json:"notifications"`
	Pms           int64 `json:"pms"`
}

// notificationsQuery selects the notifications of $1, newest first: the unread ones from the
// notification tables, the read ones from notification_history.
// Columns: type, from id, from username, board type, board id, board name, pid, hpid, hcid, pmid,
// votes, time, unread
const notificationsQuery = `
WITH old AS (
    SELECT 'user_comment' AS type, n."from" AS from_id, p."to" AS board_id, p.pid, n.hpid, n."time", n.to_notify
    FROM comments_notify n JOIN posts p ON p.hpid = n.hpid WHERE n."to" = $1 AND n.to_notify
    UNION ALL
    SELECT 'project_comment', n."from", p."to", p.pid, n.hpid, n."time", n.to_notify
    FROM groups_comments_notify n JOIN groups_posts p ON p.hpid = n.hpid WHERE n."to" = $1 AND n.to_notify
    UNION ALL
    SELECT 'user_post', n."from", p."to", p.pid, n.hpid, n."time", n.to_notify
    FROM posts_notify n JOIN posts p ON p.hpid = n.hpid WHERE n."to" = $1 AND n.to_notify
    UNION ALL
    SELECT 'project_post', p."from", n."from", p.pid, n.hpid, n."time", n.to_notify
    FROM groups_notify n JOIN groups_posts p ON p.hpid = n.hpid WHERE n."to" = $1 AND n.to_notify
    UNION ALL
    SELECT 'follower', f."from", f."to", NULL, NULL, f."time", f.to_notify
    FROM followers f WHERE f."to" = $1 AND f.to_notify
    UNION ALL
    SELECT 'project_follower', f."from", f."to", NULL, NULL, f."time", f.to_notify
    FROM groups_followers f WHERE f."to" IN (SELECT "to" FROM groups_owners WHERE "from" = $1) AND f.to_notify
    UNION ALL
    SELECT 'project_member', (SELECT o."from" FROM groups_owners o WHERE o."to" = m."to" LIMIT 1), m."to", NULL, NULL, m."time", m.to_notify
    FROM groups_members m WHERE m."from" = $1 AND m.to_notify
    UNION ALL
    SELECT 'project_owner', o."from", o."to", NULL, NULL, o."time", o.to_notify
    FROM groups_owners o WHERE o."from" = $1 AND o.to_notify
    UNION ALL
    SELECT 'user_mention', m."from", p."to", p.pid, m.u_hpid, m."time", m.to_notify
    FROM mentions m JOIN posts p ON p.hpid = m.u_hpid WHERE m."to" = $1 AND m.to_notify
    UNION ALL
    SELECT 'project_mention', m."from", p."to", p.pid, m.g_hpid, m."time", m.to_notify
    FROM mentions m JOIN groups_posts p ON p.hpid = m.g_hpid WHERE m."to" = $1 AND m.to_notify
), n AS (
    SELECT type, from_id, board_id, pid, hpid, NULL::bigint AS hcid, NULL::bigint AS pmid, NULL::integer AS votes, "time", to_notify
    FROM old
    UNION ALL
    SELECT v.type, v."from", v.board, v.pid, v.hpid, v.hcid, v.pmid, v.votes, v."time", v.to_notify
    FROM message_notifications v WHERE v."to" = $1 AND v.to_notify
    UNION ALL
    SELECT h.type, h."from", h.board, COALESCE(p.pid, gp.pid), h.hpid, h.hcid, h.pmid, h.votes, h."time", FALSE
    FROM notification_history h
    LEFT JOIN posts p ON h.type LIKE 'user\_%' AND p.hpid = h.hpid
    LEFT JOIN groups_posts gp ON h.type LIKE 'project\_%' AND gp.hpid = h.hpid
    -- the post, the comment or the private message may have been deleted
    WHERE h."to" = $1 AND $4 = FALSE AND (h.hpid IS NULL OR COALESCE(p.pid, gp.pid) IS NOT NULL)
        AND (h.hcid IS NULL OR CASE WHEN h.type LIKE 'project\_%'
            THEN EXISTS (SELECT 1 FROM groups_comments WHERE hcid = h.hcid)
            ELSE EXISTS (SELECT 1 FROM comments WHERE hcid = h.hcid) END)
        AND (h.pmid IS NULL OR EXISTS (SELECT 1 FROM pms WHERE pmid = h.pmid))
)
SELECT n.type, COALESCE(n.from_id, 0), COALESCE(u.username, ''),
    CASE WHEN n.type LIKE 'project%' THEN 'project' ELSE 'user' END,
    n.board_id,
    COALESCE(CASE WHEN n.type LIKE 'project%' THEN g.name ELSE bu.username END, ''),
    COALESCE(n.pid, 0), COALESCE(n.hpid, 0), COALESCE(n.hcid, 0), COALESCE(n.pmid, 0), COALESCE(n.votes, 0),
    n."time", n.to_notify
FROM n
LEFT JOIN users u ON u.counter = n.from_id
LEFT JOIN groups g ON n.type LIKE 'project%' AND g.counter = n.board_id
LEFT JOIN users bu ON n.type NOT LIKE 'project%' AND bu.counter = n.board_id
WHERE ($2::timestamp IS NULL OR n."time" < $2 AND NOT (n.type IN ('user_comment', 'project_comment')
    -- the comments of a post are one notification: it was in the page of the newest
    AND EXISTS (SELECT 1 FROM n AS newer WHERE newer.type = n.type AND newer.hpid = n.hpid AND newer."time" >= $2)))
ORDER BY n."time" DESC
LIMIT $3`

// Notifications returns at most n notifications of the user, older than before (if not nil),
// newest first. When unreadOnly is true only the unread ones are returned.
func (user *User) Notifications(n int, before *time.Time, unreadOnly bool) ([]*NotificationTO, error) {
	if n <= 0 || n > 100 {
		n = 30
	}
	var beforeArg interface{}
	if before != nil {
		beforeArg = *before
	}
	// comments are grouped by post: fetch more rows than needed
	rows, err := Db().DB().Query(notificationsQuery, user.ID(), beforeArg, n*10, unreadOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	ret := []*NotificationTO{}
	grouped := make(map[string]*NotificationTO)
	for rows.Next() {
		var t, fromName, boardType, boardName string
		var fromID, boardID, pid, hpid, hcid, pmid uint64
		var votes int
		var when time.Time
		var unread bool
		if err = rows.Scan(&t, &fromID, &fromName, &boardType, &boardID, &boardName, &pid, &hpid, &hcid, &pmid, &votes, &when, &unread); err != nil {
			return nil, err
		}
		if unreadOnly && !unread {
			continue
		}
		if t == NotificationUserComment || t == NotificationProjectComment {
			key := t + ":" + strconv.FormatUint(hpid, 10)
			if g, ok := grouped[key]; ok {
				g.Count++
				g.Read = g.Read && !unread
				if fromName != g.From.Username && !contains(g.Others, fromName) {
					g.Others = append(g.Others, fromName)
				}
				continue
			}
			if len(ret) >= n {
				continue
			}
			notification := newNotification(t, fromID, fromName, boardType, boardID, boardName, pid, hpid, when, unread)
			grouped[key] = notification
			ret = append(ret, notification)
			continue
		}
		if len(ret) >= n {
			continue
		}
		notification := newNotification(t, fromID, fromName, boardType, boardID, boardName, pid, hpid, when, unread)
		notification.Hcid, notification.Pmid, notification.Votes = hcid, pmid, votes
		ret = append(ret, notification)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, notification := range ret {
		if err = user.setPreview(notification); err != nil {
			return nil, err
		}
	}
	return ret, nil
}

// setPreview sets the preview of a notification about a post, like the website does
func (user *User) setPreview(n *NotificationTO) error {
	if n.Hpid == 0 && n.Pmid == 0 {
		return nil
	}
	posts, comments := "posts", "comments"
	if n.Board != nil && n.Board.Type == "project" {
		posts, comments = "groups_posts", "groups_comments"
	}
	var message, author string
	var err error
	switch n.Type {
	case NotificationUserComment, NotificationProjectComment:
		// the newest comment that is not the user's, nor of who is in their blacklist
		err = Db().DB().QueryRow(`SELECT c.message, u.username FROM `+comments+` c JOIN users u ON u.counter = c."from"
            WHERE c.hpid = $1 AND c."from" <> $2
            AND c."from" NOT IN (SELECT "to" FROM blacklist WHERE "from" = $2) ORDER BY c.hcid DESC LIMIT 1`, n.Hpid, user.ID()).Scan(&message, &author)
	case NotificationUserPost, NotificationProjectPost:
		err = Db().DB().QueryRow(`SELECT message FROM `+posts+` WHERE hpid = $1`, n.Hpid).Scan(&message)
	case NotificationUserMention, NotificationProjectMention:
		if n.From == nil {
			return nil
		}
		// the newest comment of the author of the mention that names the user, or the post
		err = Db().DB().QueryRow(`SELECT message FROM `+comments+`
            WHERE hpid = $1 AND "from" = $2 AND POSITION(LOWER($3) IN LOWER(message)) > 0
            ORDER BY hcid DESC LIMIT 1`, n.Hpid, n.From.ID, "[user]"+user.Username+"[/user]").Scan(&message)
		if err == sql.ErrNoRows {
			err = Db().DB().QueryRow(`SELECT message FROM `+posts+` WHERE hpid = $1 AND "from" = $2`, n.Hpid, n.From.ID).Scan(&message)
		}
	case NotificationUserReaction, NotificationProjectReaction, NotificationPmReaction, NotificationUserVotes, NotificationProjectVotes:
		// the message of the user
		switch {
		case n.Pmid != 0:
			err = Db().DB().QueryRow(`SELECT message FROM pms WHERE pmid = $1`, n.Pmid).Scan(&message)
		case n.Hcid != 0:
			err = Db().DB().QueryRow(`SELECT message FROM `+comments+` WHERE hcid = $1`, n.Hcid).Scan(&message)
		default:
			err = Db().DB().QueryRow(`SELECT message FROM `+posts+` WHERE hpid = $1`, n.Hpid).Scan(&message)
		}
	default:
		return nil
	}
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	n.Preview = utils.Preview(message)
	if n.Preview != "" {
		n.PreviewFrom = author
	}
	return nil
}

func newNotification(t string, fromID uint64, fromName, boardType string, boardID uint64, boardName string, pid, hpid uint64, when time.Time, unread bool) *NotificationTO {
	var from *NotificationUserTO
	if fromID != 0 {
		from = &NotificationUserTO{ID: fromID, Username: fromName}
	}
	return &NotificationTO{
		Type:      t,
		From:      from,
		Board:     &NotificationBoardTO{Type: boardType, ID: boardID, Name: boardName},
		Pid:       pid,
		Hpid:      hpid,
		Time:      when,
		Timestamp: when.Unix(),
		Read:      !unread,
		Count:     1,
		Others:    []string{},
	}
}

// NotificationCount returns the number of unread notifications (comments grouped by post,
// like the website does) and of conversations with unread messages
func (user *User) NotificationCount() (*NotificationCountTO, error) {
	var ret NotificationCountTO
	err := Db().DB().QueryRow(`SELECT
        (SELECT COUNT(DISTINCT hpid) FROM comments_notify WHERE "to" = $1 AND to_notify) +
        (SELECT COUNT(DISTINCT hpid) FROM groups_comments_notify WHERE "to" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM posts_notify WHERE "to" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM groups_notify WHERE "to" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM followers WHERE "to" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM groups_followers WHERE to_notify AND "to" IN (SELECT "to" FROM groups_owners WHERE "from" = $1)) +
        (SELECT COUNT(*) FROM groups_members WHERE "from" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM groups_owners WHERE "from" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM mentions WHERE "to" = $1 AND to_notify) +
        (SELECT COUNT(*) FROM message_notify WHERE "to" = $1 AND to_notify),
        (SELECT COUNT(DISTINCT "from") FROM pms WHERE "to" = $1 AND to_read)`, user.ID()).Scan(&ret.Notifications, &ret.Pms)
	return &ret, err
}

// The notifications are marked read by the functions of db/migrations/003_notification_history.sql,
// which the website calls too: they copy what is read into notification_history, the history
// both show, and then clear it. Comment notifications are deleted, not flagged: the comment
// triggers do not notify a user that still has a row for the post.

// MarkNotificationsRead marks every notification as read
func (user *User) MarkNotificationsRead() error {
	_, err := Db().DB().Exec(`SELECT notifications_read_all($1)`, user.ID())
	return err
}

// MarkPostNotificationsRead marks as read the notifications about a post: comments, new post on
// the board, mentions, reactions to the user's messages there and their votes
func (user *User) MarkPostNotificationsRead(hpid uint64, project bool) error {
	_, err := Db().DB().Exec(`SELECT notifications_read_post($1, $2, $3)`, user.ID(), hpid, project)
	return err
}

// MarkNotificationRead marks as read one notification that is not about a post, as the website
// does: a follower (from), a follower of a project the user owns (from, to), the membership
// or the ownership of a project (to), the reactions to private messages (from). It returns false for an unknown type.
func (user *User) MarkNotificationRead(t string, from, to uint64) (bool, error) {
	var known bool
	err := Db().DB().QueryRow(`SELECT notifications_read_one($1, $2, $3, $4)`, user.ID(), t, from, to).Scan(&known)
	return known, err
}

// MarkConversationRead marks as read the private messages other sent to the user
func (user *User) MarkConversationRead(other uint64) error {
	_, err := Db().DB().Exec(`UPDATE pms SET to_read = FALSE WHERE "to" = $1 AND "from" = $2 AND to_read`, user.ID(), other)
	return err
}

// PushDevice is a device that receives push notifications
//
// swagger:model
type PushDevice struct {
	// Token is the FCM token (android, ios) or the endpoint of the distributor (unifiedpush)
	Token    string `json:"token"`
	Platform string `json:"platform"`
	// P256dh and Auth are the keys that encrypt the messages for the app (unifiedpush only):
	// its public key, an uncompressed P-256 point, and the authentication secret, base64url
	P256dh string `json:"p256dh,omitempty"`
	Auth   string `json:"auth,omitempty"`
}

// Platforms of the push devices
const (
	PushAndroid     = "android"
	PushIOS         = "ios"
	PushUnifiedPush = "unifiedpush"
	// PushWeb is a browser (the website's service worker): a Web Push subscription, like
	// UnifiedPush, kept apart to tell the browsers from the apps
	PushWeb = "web"
)

// IsWebPush tells whether the devices of platform are reached with Web Push (RFC 8030)
func IsWebPush(platform string) bool {
	return platform == PushUnifiedPush || platform == PushWeb
}

// maxPushDevices is the number of devices of a user: registering one more forgets the one
// that has not registered for the longest time
const maxPushDevices = 20

// RegisterPushDevice associates the push device to the user (moving it from another user,
// if the device changed account)
func (user *User) RegisterPushDevice(clientID uint64, d PushDevice) error {
	var client sql.NullInt64
	if clientID != 0 {
		client.Int64, client.Valid = int64(clientID), true
	}
	tx, err := Db().DB().Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.Exec(`INSERT INTO push_devices(user_id, client_id, token, platform, p256dh, auth) VALUES ($1, $2, $3, $4, $5, $6)
        ON CONFLICT (token) DO UPDATE SET user_id = EXCLUDED.user_id, client_id = EXCLUDED.client_id,
        platform = EXCLUDED.platform, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth,
        last_seen = timezone('utc'::text, now())`, user.ID(), client, d.Token, d.Platform, d.P256dh, d.Auth); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM push_devices WHERE id IN (
        SELECT id FROM push_devices WHERE user_id = $1 ORDER BY last_seen DESC, id DESC OFFSET $2)`,
		user.ID(), maxPushDevices); err != nil {
		return err
	}
	return tx.Commit()
}

// UnregisterPushDevice removes the push token of the user
func (user *User) UnregisterPushDevice(token string) error {
	_, err := Db().DB().Exec(`DELETE FROM push_devices WHERE user_id = $1 AND token = $2`, user.ID(), token)
	return err
}

// PushDevices returns the push devices of the user with id userID
func PushDevices(userID uint64) ([]PushDevice, error) {
	rows, err := Db().DB().Query(`SELECT token, platform, p256dh, auth FROM push_devices WHERE user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ret []PushDevice
	for rows.Next() {
		var d PushDevice
		if err = rows.Scan(&d.Token, &d.Platform, &d.P256dh, &d.Auth); err != nil {
			return nil, err
		}
		ret = append(ret, d)
	}
	return ret, rows.Err()
}

// DeletePushDevice removes a token that the push service reported as no longer valid
func DeletePushDevice(token string) error {
	_, err := Db().DB().Exec(`DELETE FROM push_devices WHERE token = $1`, token)
	return err
}

func contains(s []string, v string) bool {
	for _, e := range s {
		if e == v {
			return true
		}
	}
	return false
}
