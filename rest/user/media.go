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

package user

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
)

// Media handles the request and returns the images and videos of the user that the reader sees
func Media() echo.HandlerFunc {

	// swagger:route GET /users/{id}/media users media GetUserMedia
	//
	// The user's files of the media host (nerdzeu/nerdz-media) that appear in the posts and
	// comments they wrote that the reader can read, each with the post it was last used in:
	// what was only sent in a private message, or never used, is not there (the user's own
	// files are listed by the media host, GET /v1/media). The same as the website's
	// /user.media. Newest first. Query parameters: n (max 50, default 24), older (the id of
	// the last file of the previous page).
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
		if !rest.IsGranted("profile_messages:read", c) {
			return rest.InvalidScopeResponse("profile_messages:read", c)
		}
		n, _ := strconv.Atoi(c.QueryParam("n"))
		if n <= 0 || n > 50 {
			n = 24
		}
		me := c.Get("me").(*nerdz.User)
		media, err := me.PublicMedia(c.Get("other").(*nerdz.User), c.QueryParam("older"), n)
		if err != nil {
			c.Logger().Errorf("PublicMedia: %s", err.Error())
			return c.JSON(http.StatusInternalServerError, &rest.Response{
				HumanMessage: "Unable to fetch the media of the user",
				Message:      "PublicMedia error",
				Status:       http.StatusInternalServerError,
				Success:      false,
			})
		}
		return rest.SelectFields(media, c)
	}
}
