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

// FeedMessage is a post, or a comment, as much as it takes to know who can see it: it may be
// already deleted
type FeedMessage struct {
	Kind  string // UserKind or ProjectKind
	Board uint64 // the user or the project
	From  uint64 // the author
}

// visibleProject: the user u.id can see the project $3
const visibleProject = `(EXISTS (SELECT 1 FROM groups g WHERE g.counter = $3 AND g.visible)
            OR EXISTS (SELECT 1 FROM groups_members gm WHERE gm."to" = $3 AND gm."from" = u.id)
            OR EXISTS (SELECT 1 FROM groups_owners go WHERE go."to" = $3 AND go."from" = u.id))`

// notBlacklisted: the author $2 is not in the blacklist of the user u.id
const notBlacklisted = `NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = u.id AND b."to" = $2)`

// PostReaders returns the ones of users that see the post in their home: the conditions are the
// ones of homeConditions, for many users at once.
func PostReaders(post FeedMessage, users []uint64) []uint64 {
	if post.Kind == ProjectKind {
		return feedReaders(post, users, visibleProject)
	}
	return feedReaders(post, users, `NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = u.id AND b."to" = $3)`)
}

// CommentReaders returns the ones of users that see the comment: they can see its board
// (User.CanSee), and its author is not in their blacklist.
func CommentReaders(comment FeedMessage, users []uint64) []uint64 {
	if comment.Kind == ProjectKind {
		return feedReaders(comment, users, visibleProject)
	}
	return feedReaders(comment, users, `NOT EXISTS (SELECT 1 FROM blacklist b WHERE b."from" = $3 AND b."to" = u.id)`)
}

// feedReaders returns the ones of users that don't have the author in their blacklist, and for
// which the condition on the board ($3) is true
func feedReaders(m FeedMessage, users []uint64, board string) []uint64 {
	if len(users) == 0 {
		return nil
	}
	return directoryIDs(`SELECT u.id FROM unnest($1::bigint[]) AS u(id) WHERE `+notBlacklisted+` AND `+board,
		pq.Array(signed(users)), m.From, m.Board)
}

// signed converts ids to what pq.Array takes
func signed(ids []uint64) []int64 {
	ret := make([]int64, len(ids))
	for i, id := range ids {
		ret[i] = int64(id) //nolint:gosec // a bigint of the database
	}
	return ret
}
