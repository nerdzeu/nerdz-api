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

// Package search contains the routes of /search
package search

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
)

func limit(c echo.Context) int {
	n, _ := strconv.Atoi(c.QueryParam("n"))
	if n <= 0 || n > 50 {
		n = 20
	}
	return n
}

func badRequest(c echo.Context, message string) error {
	return c.JSON(http.StatusBadRequest, &rest.Response{
		HumanMessage: message,
		Message:      message,
		Status:       http.StatusBadRequest,
		Success:      false,
	})
}

// Users handles the request and returns the users matching q
func Users() echo.HandlerFunc {

	// swagger:route GET /search/users search user GetSearchUsers
	//
	// Returns the users whose username starts with q, or whose name contains q.
	// Query parameters: q (required), n (max 50, default 20)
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
		q := c.QueryParam("q")
		if q == "" {
			return badRequest(c, "q is required")
		}
		me := c.Get("me").(*nerdz.User)
		users := rest.GetUsersInfo(me.SearchUsers(q, limit(c)))
		if users == nil {
			users = []*rest.UserInfo{}
		}
		return rest.SelectFields(users, c)
	}
}

// Projects handles the request and returns the projects matching q
func Projects() echo.HandlerFunc {

	// swagger:route GET /search/projects search project GetSearchProjects
	//
	// Returns the projects whose name or description contains q.
	// Query parameters: q (required), n (max 50, default 20)
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: projects:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("projects:read", c) {
			return rest.InvalidScopeResponse("projects:read", c)
		}
		q := c.QueryParam("q")
		if q == "" {
			return badRequest(c, "q is required")
		}
		me := c.Get("me").(*nerdz.User)
		projects := rest.GetProjectsInfo(me.SearchProjects(q, limit(c)))
		if projects == nil {
			projects = []*rest.ProjectInfo{}
		}
		return rest.SelectFields(projects, c)
	}
}

// Posts handles the request and returns the posts matching q
func Posts() echo.HandlerFunc {

	// swagger:route GET /search/posts search post GetSearchPosts
	//
	// Returns the posts (from profiles and projects) that contain q, newest first.
	// When q starts with # or the parameter hashtag is set, returns the posts tagged with q.
	// Pagination works like /me/home: older and olderType.
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: messages:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("messages:read", c) {
			return rest.InvalidScopeResponse("messages:read", c)
		}
		q := c.QueryParam("q")
		if q == "" {
			return badRequest(c, "q is required")
		}
		me := c.Get("me").(*nerdz.User)
		options := c.Get("postlistOptions").(*nerdz.PostlistOptions)
		posts := me.SearchPosts(q, c.QueryParam("hashtag") != "", *options)
		postsTO := []*nerdz.PostTO{}
		for _, p := range *posts {
			postsTO = append(postsTO, p.GetTO(me))
		}
		return rest.SelectFields(postsTO, c)
	}
}
