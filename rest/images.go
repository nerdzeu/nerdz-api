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
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// ProxiedImage is where to load an image from
//
// swagger:model
type ProxiedImage struct {
	URL string `json:"url"`
}

// ImageProxy returns the handler of GET /images/proxy: the address to load an image of a message, or
// the photo of a project, from. Any token that reads messages can ask for it.
func ImageProxy() echo.HandlerFunc {

	// swagger:route GET /images/proxy images GetImageProxy
	//
	// Where to load the image at the address in the parameter url from: always over https, and through
	// the image proxy of NERDZ, unless its host is trusted, so that the host does not see who looks at
	// it. The answer for an address does not change: a client can keep it.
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
		address, err := nerdz.Configuration.ImageURL(c.QueryParam("url"))
		switch {
		case errors.Is(err, nerdz.ErrNoImageProxy):
			return Fail(c, http.StatusServiceUnavailable, err.Error())
		case err != nil:
			return Fail(c, http.StatusBadRequest, err.Error())
		}
		return Ok(c, ProxiedImage{URL: address})
	}
}
