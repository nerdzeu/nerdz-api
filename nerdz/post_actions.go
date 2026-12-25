/*
Copyright (C) 2016-2020 Paolo Galeone <nessuno@nerdz.eu>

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
	"errors"
	"reflect"
	"time"

	"github.com/labstack/gommon/log"
)

// RevisionTO is an earlier version of a post or of a comment: the message as it was before
// the edit number RevNo (1 is the original message), and the time it was written.
//
// swagger:model
type RevisionTO struct {
	RevNo     uint16    `json:"revNo"`
	Message   string    `json:"message"`
	Time      time.Time `json:"time"`
	Timestamp int64     `json:"timestamp"`
}

func revisions(query string, id uint64) ([]*RevisionTO, error) {
	rows, err := Db().DB().Query(query, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ret := []*RevisionTO{}
	for rows.Next() {
		var r RevisionTO
		if err := rows.Scan(&r.RevNo, &r.Message, &r.Time); err != nil {
			return nil, err
		}
		r.Timestamp = r.Time.Unix()
		ret = append(ret, &r)
	}
	return ret, rows.Err()
}

// PostRevisions returns the earlier versions of the post, the oldest first
func PostRevisions(post ExistingPost) ([]*RevisionTO, error) {
	table := "posts_revisions"
	if _, ok := post.(*ProjectPost); ok {
		table = "groups_posts_revisions"
	}
	return revisions(`SELECT rev_no, message, "time" FROM `+table+` WHERE hpid = $1 ORDER BY rev_no`, post.ID())
}

// CommentRevisions returns the earlier versions of the comment, the oldest first
func CommentRevisions(comment ExistingComment) ([]*RevisionTO, error) {
	table := "comments_revisions"
	if _, ok := comment.(*ProjectPostComment); ok {
		table = "groups_comments_revisions"
	}
	return revisions(`SELECT rev_no, message, "time" FROM `+table+` WHERE hcid = $1 ORDER BY rev_no`, comment.ID())
}

// ErrNotAllowed is the error of an action the user can't do
var ErrNotAllowed = errors.New("you can't do this")

// SetClosed closes the post (nobody can comment it anymore) or opens it again.
// Who can delete the post can close it, as on the website.
func (user *User) SetClosed(post ExistingPost, closed bool) error {
	if !user.CanDelete(post) {
		return ErrNotAllowed
	}
	switch post := post.(type) {
	case *UserPost:
		post.Closed = closed
		_, err := Db().DB().Exec(`UPDATE posts SET closed = $1 WHERE hpid = $2`, closed, post.Hpid)
		return err
	case *ProjectPost:
		post.Closed = closed
		_, err := Db().DB().Exec(`UPDATE groups_posts SET closed = $1 WHERE hpid = $2`, closed, post.Hpid)
		return err
	}
	return errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// MutedUsers returns the users whose comments on the post don't notify the user (Lock with
// users)
func (user *User) MutedUsers(post ExistingPost) []*User {
	table := "comments_no_notify"
	if _, ok := post.(*ProjectPost); ok {
		table = "groups_comments_no_notify"
	}
	var ids []uint64
	rows, err := Db().DB().Query(`SELECT "from" FROM `+table+` WHERE "to" = $1 AND hpid = $2 ORDER BY "time"`, user.ID(), post.ID())
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id uint64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		log.Errorf("MutedUsers(%d): %s", post.ID(), err)
	}
	return Users(ids)
}
