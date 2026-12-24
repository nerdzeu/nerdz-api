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

package rest

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// ReactionImages returns the handler of GET /reactions: the reactions everyone can use, the basic
// set and then the custom ones. Any token that reads messages can list them.
func ReactionImages() echo.HandlerFunc {

	// swagger:route GET /reactions reactions GetReactions
	//
	// The reactions everyone can use on posts, comments and private messages: the basic set, then the custom ones
	// uploaded by the users (PUT /v1/media/reactions/{name}, on the media host).
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: profile_messages:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !IsGranted("profile_messages:read", c) && !IsGranted("project_messages:read", c) && !IsGranted("pms:read", c) {
			return InvalidScopeResponse("profile_messages:read", c)
		}
		images, err := nerdz.ReactionImages()
		if err != nil {
			log.Errorf("reaction images: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to fetch the reactions")
		}
		return Ok(c, images)
	}
}

// Reactions returns the handler of GET .../posts/:pid/reactions and of
// GET .../comments/:cid/reactions, and of GET /me/pms/:other/:pmid/reactions: who reacted, and
// with what. what is the message in the context, post, comment or pm; scope is the scope that
// reads it.
func Reactions(scope, what string) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		reactions, err := nerdz.Reactions(c.Get(what))
		if err != nil {
			log.Errorf("reactions: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to fetch the reactions")
		}
		return SelectFields(reactions, c)
	}
}

// NewReactionTo returns the handler of POST .../reactions: adds a reaction (NewReaction) of the
// current user to the message, and returns it. scope is the write scope of the board's messages.
func NewReactionTo(scope, what string) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		body := NewReaction{}
		if err := c.Bind(&body); err != nil {
			return Fail(c, http.StatusBadRequest, err.Error())
		}
		reaction, err := c.Get("me").(*nerdz.User).React(c.Get(what), body.Reaction)
		if errors.Is(err, nerdz.ErrReactionNotFound) || errors.Is(err, nerdz.ErrReactionRefused) {
			return Fail(c, http.StatusBadRequest, err.Error())
		}
		if err != nil {
			log.Errorf("new reaction: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to react")
		}
		return SelectFields(reaction, c)
	}
}

// DeleteReaction returns the handler of DELETE .../reactions/:reaction: removes the reaction of
// the current user with that name from the message.
func DeleteReaction(scope, what string) echo.HandlerFunc {
	return func(c echo.Context) error {
		if !IsGranted(scope, c) {
			return InvalidScopeResponse(scope, c)
		}
		if err := c.Get("me").(*nerdz.User).Unreact(c.Get(what), c.Param("reaction")); err != nil {
			log.Errorf("delete reaction: %s", err)
			return Fail(c, http.StatusInternalServerError, "unable to remove the reaction")
		}
		return Ok(c, nil)
	}
}
