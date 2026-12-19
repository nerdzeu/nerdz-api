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

package rest

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// Fail writes an unsuccessful response with status and message
func Fail(c echo.Context, status int, message string) error {
	return c.JSON(status, &Response{
		HumanMessage: message,
		Message:      message,
		Status:       uint(status),
		Success:      false,
	})
}

// Ok writes a successful response with data
func Ok(c echo.Context, data interface{}) error {
	return c.JSON(http.StatusOK, &Response{
		Data:         data,
		HumanMessage: "success",
		Message:      "success",
		Status:       http.StatusOK,
		Success:      true,
	})
}

// a post of a user or of a project, as the SetPost middlewares put it in the context
type contextPost interface {
	nerdz.ExistingPost
	GetTO(...*nerdz.User) *nerdz.PostTO
}

// PostRevisions returns the handler of GET .../posts/:pid/revisions: the earlier versions of
// the post, the oldest first. scope is the read scope of the board's messages.
func PostRevisions(scope string) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		revisions, err := nerdz.PostRevisions(c.Get("post").(nerdz.ExistingPost))
		if err != nil {
			log.Errorf("post revisions: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to fetch the revisions")
		}
		return Ok(c, revisions)
	}
}

// CommentRevisions returns the handler of GET .../comments/:cid/revisions: the earlier
// versions of the comment, the oldest first. scope is the read scope of the board's comments.
func CommentRevisions(scope string) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		revisions, err := nerdz.CommentRevisions(c.Get("comment").(nerdz.ExistingComment))
		if err != nil {
			log.Errorf("comment revisions: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to fetch the revisions")
		}
		return Ok(c, revisions)
	}
}

// SetPostClosed returns the handler of POST (closed = true) and DELETE (closed = false)
// .../posts/:pid/close: a closed post can't be commented. Who can delete the post can close
// it. Returns the post. scope is the write scope of the board's messages.
func SetPostClosed(scope string, closed bool) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		me := c.Get("me").(*nerdz.User)
		post := c.Get("post").(contextPost)
		if err := me.SetClosed(post, closed); err != nil {
			if errors.Is(err, nerdz.ErrNotAllowed) {
				return Fail(c, http.StatusForbidden, "only who can delete the post can close it")
			}
			log.Errorf("close post: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to update the post")
		}
		return SelectFields(post.GetTO(me), c)
	}
}

// MutedUsers returns the handler of GET .../posts/:pid/mutes: the users whose comments on
// the post don't notify the current user (POST .../locks/:target). scope is the read scope of
// the board's messages.
func MutedUsers(scope string) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		me := c.Get("me").(*nerdz.User)
		infos := []*nerdz.InfoTO{}
		for _, u := range me.MutedUsers(c.Get("post").(nerdz.ExistingPost)) {
			if u != nil {
				infos = append(infos, u.Info().GetTO())
			}
		}
		return Ok(c, infos)
	}
}
