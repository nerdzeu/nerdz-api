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

import "github.com/lib/pq"

// The kinds of the posts in the feed events
const (
	// UserKind is a post on the board of a user
	UserKind = "user"
	// ProjectKind is a post on the board of a project
	ProjectKind = "project"
)

// PostRef identifies a post: a post of a user and one of a project can have the same id
type PostRef struct {
	Kind string `json:"kind"` // UserKind or ProjectKind
	Hpid uint64 `json:"hpid"`
}

// PostReaders returns the ones of users that see the post in their home: the conditions are the
// ones of homeConditions, for many users at once.
func PostReaders(post PostRef, users []uint64) []uint64 {
	if len(users) == 0 {
		return nil
	}
	kind := 1 // messages.type
	if post.Kind == ProjectKind {
		kind = 0
	}
	return directoryIDs(`SELECT u.id FROM unnest($1::bigint[]) AS u(id)
        JOIN messages m ON m.type = $2 AND m.hpid = $3
        WHERE NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = u.id
            AND (b."to" = m."from" OR (m.type = 1 AND b."to" = m."to")))
        AND (m.type = 1 OR EXISTS (SELECT 1 FROM groups g WHERE g.counter = m."to" AND g.visible)
            OR EXISTS (SELECT 1 FROM groups_members gm WHERE gm."to" = m."to" AND gm."from" = u.id)
            OR EXISTS (SELECT 1 FROM groups_owners go WHERE go."to" = m."to" AND go."from" = u.id))`,
		pq.Array(signed(users)), kind, post.Hpid)
}

// CommentReaders returns the ones of users that see the comment hcid of the post: they can see its
// board (User.CanSee), and the author of the comment is not in their blacklist.
func CommentReaders(post PostRef, hcid uint64, users []uint64) []uint64 {
	if len(users) == 0 {
		return nil
	}
	query := `SELECT u.id FROM unnest($1::bigint[]) AS u(id)
        JOIN comments c ON c.hpid = $2 AND c.hcid = $3
        WHERE NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = u.id AND b."to" = c."from")
        AND NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = c."to" AND b."to" = u.id)`
	if post.Kind == ProjectKind {
		query = `SELECT u.id FROM unnest($1::bigint[]) AS u(id)
        JOIN groups_comments c ON c.hpid = $2 AND c.hcid = $3
        WHERE NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = u.id AND b."to" = c."from")
        AND (EXISTS (SELECT 1 FROM groups g WHERE g.counter = c."to" AND g.visible)
            OR EXISTS (SELECT 1 FROM groups_members gm WHERE gm."to" = c."to" AND gm."from" = u.id)
            OR EXISTS (SELECT 1 FROM groups_owners go WHERE go."to" = c."to" AND go."from" = u.id))`
	}
	return directoryIDs(query, pq.Array(signed(users)), post.Hpid, hcid)
}

// signed converts ids to what pq.Array takes
func signed(ids []uint64) []int64 {
	ret := make([]int64, len(ids))
	for i, id := range ids {
		ret[i] = int64(id) //nolint:gosec // a bigint of the database
	}
	return ret
}
