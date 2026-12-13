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
	"strings"
	"time"

	"github.com/labstack/gommon/log"
)

// likePattern escapes the LIKE wildcards in s
func likePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// SearchUsers returns at most n users whose username starts with q, or whose
// name and surname contain q. Exact matches come first.
func (user *User) SearchUsers(q string, n int) []*User {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	p := likePattern(q)
	rows, err := Db().DB().Query(`SELECT counter FROM users
        WHERE username ILIKE $1 || '%' OR (name || ' ' || surname) ILIKE '%' || $1 || '%'
        ORDER BY lower(username) = lower($2) DESC, username ILIKE $1 || '%' DESC, last DESC
        LIMIT $3`, p, q, n)
	if err != nil {
		log.Errorf("SearchUsers: %s", err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var ret []*User
	for rows.Next() {
		var id uint64
		if rows.Scan(&id) != nil {
			continue
		}
		if other, err := NewUser(id); err == nil && user.CanSee(other) {
			ret = append(ret, other)
		}
	}
	return ret
}

// SearchProjects returns at most n projects whose name contains q (prefix matches first)
func (user *User) SearchProjects(q string, n int) []*Project {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	p := likePattern(q)
	rows, err := Db().DB().Query(`SELECT counter FROM groups
        WHERE name ILIKE '%' || $1 || '%' OR description ILIKE '%' || $1 || '%'
        ORDER BY lower(name) = lower($2) DESC, name ILIKE $1 || '%' DESC, name ILIKE '%' || $1 || '%' DESC, name
        LIMIT $3`, p, q, n)
	if err != nil {
		log.Errorf("SearchProjects: %s", err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var ret []*Project
	for rows.Next() {
		var id uint64
		if rows.Scan(&id) != nil {
			continue
		}
		if project, err := NewProject(id); err == nil && user.CanSee(project) {
			ret = append(ret, project)
		}
	}
	return ret
}

// SearchPosts returns the posts the user can see that contain q.
// When q starts with # (or hashtag is true) the posts tagged with q are returned.
// Pagination works like Home (options.Older, options.OlderModel).
func (user *User) SearchPosts(q string, hashtag bool, options PostlistOptions) *[]Message {
	q = strings.TrimSpace(q)
	var posts []Message
	if q == "" {
		return &posts
	}
	query := user.homeQuery()
	if hashtag || strings.HasPrefix(q, "#") {
		tag := "#" + strings.TrimLeft(q, "#")
		query = query.Where(`CASE type
            WHEN 1 THEN hpid IN (SELECT u_hpid FROM posts_classification WHERE u_hpid IS NOT NULL AND lower(tag) = lower(?))
            ELSE hpid IN (SELECT g_hpid FROM posts_classification WHERE g_hpid IS NOT NULL AND lower(tag) = lower(?))
            END`, tag, tag)
	} else {
		query = query.Where(`message ILIKE '%' || ? || '%'`, likePattern(q))
	}
	options.Model = Message{}
	query = postlistQueryBuilder(query, options, user)
	if err := query.Scan(&posts); err != nil {
		log.Errorf("(SearchPosts) Error in query.Scan: %s", err)
	}
	return &posts
}

// Bookmarks returns at most n posts bookmarked by the user, bookmarked before the
// specified time (if not nil), the last bookmarked first.
func (user *User) Bookmarks(n int, before *time.Time) ([]ExistingPost, []time.Time, error) {
	if n <= 0 || n > int(MaxPosts) {
		n = int(MaxPosts)
	}
	var beforeArg interface{}
	if before != nil {
		beforeArg = *before
	}
	rows, err := Db().DB().Query(`SELECT hpid, "time", 1 AS type FROM bookmarks WHERE "from" = $1 AND ($2::timestamp IS NULL OR "time" < $2)
        UNION ALL
        SELECT hpid, "time", 0 AS type FROM groups_bookmarks WHERE "from" = $1 AND ($2::timestamp IS NULL OR "time" < $2)
        ORDER BY "time" DESC LIMIT $3`, user.ID(), beforeArg, n)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	var posts []ExistingPost
	var times []time.Time
	for rows.Next() {
		var hpid uint64
		var when time.Time
		var t uint8
		if err = rows.Scan(&hpid, &when, &t); err != nil {
			return nil, nil, err
		}
		var post ExistingPost
		if t == UserPostID {
			post, err = NewUserPost(hpid)
		} else {
			post, err = NewProjectPost(hpid)
		}
		if err != nil {
			continue
		}
		posts = append(posts, post)
		times = append(times, when)
	}
	return posts, times, rows.Err()
}
