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

// Hashtags handles the request and returns the hashtags the user uses the most
func Hashtags() echo.HandlerFunc {

	// swagger:route GET /users/{id}/hashtags users hashtags GetUserHashtags
	//
	// The hashtags the user used in the most posts, in the posts and in the comments they wrote:
	// each with the number of posts and the last time. The ones of the hidden projects are not
	// there. The same as in the profile on the website. Query parameters: n (max 50, default 10).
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
			n = 10
		}
		hashtags, err := c.Get("other").(*nerdz.User).Hashtags(n)
		if err != nil {
			return rest.Fail(c, http.StatusInternalServerError, "unable to read the hashtags")
		}
		return rest.Ok(c, hashtags)
	}
}
