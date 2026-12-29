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

// directory reads the options of the lists of users and projects: order, n, offset
func directory(c echo.Context) nerdz.DirectoryOptions {
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	return nerdz.DirectoryOptions{Order: c.QueryParam("order"), N: limit(c), Offset: offset}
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
	// Query parameters: q, n (max 50, default 20).
	// Without q, returns the list of all the users: order is name (default), newest
	// (registration time) or last (the last seen first); offset skips the first users.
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
		me := c.Get("me").(*nerdz.User)
		var found []*nerdz.User
		if q == "" {
			found = me.UsersDirectory(directory(c))
		} else {
			found = me.SearchUsers(q, limit(c))
		}
		users := rest.GetUsersInfo(found)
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
	// Query parameters: q, n (max 50, default 20).
	// Without q, returns the list of all the projects: order is name (default) or newest
	// (creation time); offset skips the first projects.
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
		me := c.Get("me").(*nerdz.User)
		var found []*nerdz.Project
		if q == "" {
			found = me.ProjectsDirectory(directory(c))
		} else {
			found = me.SearchProjects(q, limit(c))
		}
		projects := rest.GetProjectsInfo(found)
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
	// Returns the posts (from profiles and projects) that match q, or whose comments match q:
	// their words match the words of q, in any language (full text search: "a phrase",
	// -excluded, or), or they contain q as written, case ignored. Each post has in
	// matchedComments its comments that matched (at most 5, oldest first; empty when only the
	// post matched). The comments of the users in the blacklist are not read.
	// When q starts with # or the parameter hashtag is set, returns the posts tagged with q
	// (a hashtag in a comment tags the post), matchedComments the comments with the hashtag.
	// order: newest (default), the newest first, pagination like /me/home (older and
	// olderType); or relevance, the best matches first, pagination with offset (n per page).
	// Hashtags are in the newest order only.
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
		order := c.QueryParam("order")
		if order != "" && order != "newest" && order != "relevance" {
			return badRequest(c, `order is "newest" or "relevance"`)
		}
		offset, _ := strconv.Atoi(c.QueryParam("offset"))
		me := c.Get("me").(*nerdz.User)
		options := nerdz.SearchOptions{
			PostlistOptions: *c.Get("postlistOptions").(*nerdz.PostlistOptions),
			Hashtag:         c.QueryParam("hashtag") != "",
			Relevance:       order == "relevance",
			Offset:          offset,
		}
		postsTO := []*nerdz.PostTO{}
		for _, result := range me.SearchPosts(q, options) {
			post := result.GetTO(me)
			post.MatchedComments = []interface{}{}
			for _, comment := range result.Comments {
				switch comment := comment.(type) {
				case *nerdz.UserPostComment:
					post.MatchedComments = append(post.MatchedComments, comment.GetTO(me))
				case *nerdz.ProjectPostComment:
					post.MatchedComments = append(post.MatchedComments, comment.GetTO(me))
				}
			}
			postsTO = append(postsTO, post)
		}
		return rest.SelectFields(postsTO, c)
	}
}

// Trends handles the request and returns the trends: the hashtags people talk about now, the most used and the last used
func Trends() echo.HandlerFunc {

	// swagger:route GET /search/trends search trends GetSearchTrends
	//
	// Returns the trends of the website: {"trending": up to 10 hashtags people talk about now, the
	// best first, with the people and the score, "popular": the 10 most used hashtags ever, with the
	// number of posts, "newest": the 10 last used hashtags, with the time}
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
		trends, err := nerdz.Trends()
		if err != nil {
			return rest.Fail(c, http.StatusInternalServerError, "unable to read the trends")
		}
		return rest.Ok(c, trends)
	}
}
