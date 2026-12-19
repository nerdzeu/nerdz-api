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

package me

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
)

// SettingsResponse are the settings of the user, with the values the user can choose from
//
// swagger:model
type SettingsResponse struct {
	*nerdz.Settings
	// Languages and Timezones are the values lang, boardLang and timezone can have
	Languages []string `json:"languages"`
	Timezones []string `json:"timezones"`
}

func settingsResponse(s *nerdz.Settings) *SettingsResponse {
	return &SettingsResponse{Settings: s, Languages: nerdz.Configuration.Languages, Timezones: nerdz.Timezones()}
}

// Settings handles the request and returns the settings of the current user
func Settings() echo.HandlerFunc {

	// swagger:route GET /me/settings me settings GetMeSettings
	//
	// Returns the preferences of the current user (profile, account, privacy, language): the
	// ones PUT /me/settings changes. The text is plain, not escaped for HTML.
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: profile:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("profile:read", c) {
			return rest.InvalidScopeResponse("profile:read", c)
		}
		s, err := c.Get("me").(*nerdz.User).Settings()
		if err != nil {
			log.Errorf("settings: %s", err)
			return fail(c, http.StatusInternalServerError, "unable to read the settings")
		}
		return ok(c, settingsResponse(s))
	}
}

// UpdateSettings handles the request and changes the settings of the current user
func UpdateSettings() echo.HandlerFunc {

	// swagger:route PUT /me/settings me settings PutMeSettings
	//
	// Changes the preferences of the current user: only the fields present in the body, with
	// the names of GET /me/settings. interests replaces the list. The username, the email and
	// the password change on the website. Returns the settings.
	//
	//	Consumes:
	//	- application/json
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: profile:write
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("profile:write", c) {
			return rest.InvalidScopeResponse("profile:write", c)
		}
		var update nerdz.SettingsUpdate
		if err := c.Bind(&update); err != nil {
			return fail(c, http.StatusBadRequest, "invalid settings")
		}
		s, err := c.Get("me").(*nerdz.User).UpdateSettings(&update)
		switch {
		case errors.Is(err, nerdz.ErrInvalidSettings):
			return fail(c, http.StatusBadRequest, err.Error())
		case err != nil:
			log.Errorf("update settings: %s", err)
			return fail(c, http.StatusInternalServerError, "unable to save the settings")
		}
		return ok(c, settingsResponse(s))
	}
}
