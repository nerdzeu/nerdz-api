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
	"regexp"
	"strings"
	"time"
)

// MediaPostTO is the post a file of the media host was last used in: of a user's board, or of
// a project (Project), whose name is Board.
type MediaPostTO struct {
	Project bool   `json:"project"`
	BoardID uint64 `json:"board_id"`
	Board   string `json:"board"`
	Pid     uint64 `json:"pid"`
}

// MediaTO is a file of the media host (nerdzeu/nerdz-media), with the post it is in
type MediaTO struct {
	ID        string      `json:"id"`
	Type      string      `json:"type"` // image or video
	URL       string      `json:"url"`
	Thumbnail string      `json:"thumbnail"`
	Poster    string      `json:"poster,omitempty"` // videos
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	Duration  float64     `json:"duration"` // seconds, videos
	CreatedAt time.Time   `json:"created_at"`
	Post      MediaPostTO `json:"post"`
}

var mediaID = regexp.MustCompile(`^[0-9A-Za-z]{7}$`)

// PublicMedia returns the files of the media host of owner that viewer has seen: the ones
// (ready, of owner) that appear in the posts and comments owner wrote, among those viewer can
// read; the rules of the website (nerdz.eu Media::publicList): the boards viewer blacklisted
// are out, a project's posts need the project visible or viewer among its members or owners.
// What was only sent in a private message, or never used, is not there, nor are the profile
// pictures (User.Image) and the custom reactions (ReactionImages). Newest first, n of
// them after the file older (an id, "" for the newest). Empty without Configuration.MediaURL.
func (viewer *User) PublicMedia(owner *User, older string, n int) ([]*MediaTO, error) {
	base := strings.TrimRight(Configuration.MediaURL, "/")
	ret := []*MediaTO{}
	if base == "" || (older != "" && !mediaID.MatchString(older)) {
		return ret, nil
	}
	// the media host creates its table: a database without it has no media
	var ok bool
	if err := Db().DB().QueryRow(`SELECT to_regclass('public.media') IS NOT NULL`).Scan(&ok); err != nil || !ok {
		return ret, err
	}

	// the file's address in a message, as the website and the app write it; the trigram
	// indexes of the messages find it
	used := `LIKE $3 || '/' || m.id || '.%'`
	board := ` AND p."to" NOT IN (SELECT "to" FROM blacklist WHERE "from" = $2)`
	project := ` AND p."to" IN (SELECT g.counter FROM groups g WHERE g.visible IS TRUE OR g.counter IN (
		SELECT "to" FROM groups_members WHERE "from" = $2 UNION ALL SELECT "to" FROM groups_owners WHERE "from" = $2))`
	query := `SELECT m.id, m.kind, m.width, m.height, m.duration, m.created_at, u.pid, u.grp, u."to",
			COALESCE(uu.username, gg.name, '')
		FROM media m
		CROSS JOIN LATERAL (SELECT * FROM (
			SELECT p."time" AS t, p.pid, p."to", false AS grp FROM posts p
				WHERE p."from" = $1 AND p.message ` + used + board + `
			UNION ALL
			SELECT c."time", p.pid, p."to", false FROM comments c JOIN posts p ON p.hpid = c.hpid
				WHERE c."from" = $1 AND c.message ` + used + board + `
			UNION ALL
			SELECT p."time", p.pid, p."to", true FROM groups_posts p
				WHERE p."from" = $1 AND p.message ` + used + project + `
			UNION ALL
			SELECT c."time", p.pid, p."to", true FROM groups_comments c JOIN groups_posts p ON p.hpid = c.hpid
				WHERE c."from" = $1 AND c.message ` + used + project + `
		) x ORDER BY t DESC LIMIT 1) u
		LEFT JOIN users uu ON NOT u.grp AND uu.counter = u."to"
		LEFT JOIN groups gg ON u.grp AND gg.counter = u."to"
		WHERE m.owner = $1 AND m.status = 'ready' AND m.kind NOT IN ('avatar', 'reaction')
			AND ($4 = '' OR (m.created_at, m.id) < (SELECT created_at, id FROM media WHERE id = $4))
		ORDER BY m.created_at DESC, m.id DESC LIMIT $5`

	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(base)
	rows, err := Db().DB().Query(query, owner.ID(), viewer.ID(), pattern, older, n)
	if err != nil {
		return ret, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var m MediaTO
		var created sql.NullTime
		if err = rows.Scan(&m.ID, &m.Type, &m.Width, &m.Height, &m.Duration, &created,
			&m.Post.Pid, &m.Post.Project, &m.Post.BoardID, &m.Post.Board); err != nil {
			return ret, err
		}
		m.CreatedAt = created.Time.UTC()
		m.Thumbnail = base + "/" + m.ID + ".thumb.webp"
		if m.Type == "video" {
			m.URL = base + "/" + m.ID + ".webm"
			m.Poster = base + "/" + m.ID + ".poster.webp"
		} else {
			m.URL = base + "/" + m.ID + ".webp"
		}
		ret = append(ret, &m)
	}
	return ret, rows.Err()
}
