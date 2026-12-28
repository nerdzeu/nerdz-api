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

package project

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
)

// adminError writes the response of an error of the project administration
func adminError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, nerdz.ErrNotAllowed):
		return rest.Fail(c, http.StatusForbidden, "only the owner of the project can do this")
	case errors.Is(err, nerdz.ErrInvalidProject):
		return rest.Fail(c, http.StatusBadRequest, err.Error())
	case errors.Is(err, nerdz.ErrProjectLimit):
		return rest.Fail(c, http.StatusTooManyRequests, err.Error())
	}
	log.Errorf("project: %s", err)
	// the errors of the database triggers (the blacklist, for instance) are meaningful
	return rest.Fail(c, http.StatusBadRequest, err.Error())
}

func projectInfo(c echo.Context, project *nerdz.Project) error {
	info := rest.GetProjectInfo(project)
	info.Details = rest.GetProjectDetails(c.Get("me").(*nerdz.User), project)
	return rest.Ok(c, info)
}

// Create handles the request and creates a project owned by the current user
func Create() echo.HandlerFunc {

	// swagger:route POST /projects project create NewProject
	//
	// Creates a project owned by the current user: {"name", "description" (required), "goal",
	// "website", "photo", "private", "open", "visible"}. Visible defaults to true, private and open
	// to false. Returns the project, as GET /projects/{id}.
	//
	//	Consumes:
	//	- application/json
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: projects:write
	//
	//	Responses:
	//		default: ProjectsId
	return func(c echo.Context) error {
		if !rest.IsGranted("projects:write", c) {
			return rest.InvalidScopeResponse("projects:write", c)
		}
		// the defaults of the database, as on the website: listed, closed and public
		fields := nerdz.ProjectFields{Visible: true}
		if err := c.Bind(&fields); err != nil {
			return rest.Fail(c, http.StatusBadRequest, "invalid project")
		}
		project, err := c.Get("me").(*nerdz.User).CreateProject(&fields)
		if err != nil {
			return adminError(c, err)
		}
		return projectInfo(c, project)
	}
}

// Update handles the request and changes the project
func Update() echo.HandlerFunc {

	// swagger:route PUT /projects/{id} project update EditProject
	//
	// Changes the project: only the fields present in the body, with the names of POST /projects
	// (the name can't change). Only the owner can. Returns the project.
	//
	//	Consumes:
	//	- application/json
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: projects:write
	//
	//	Responses:
	//		default: ProjectsId
	return func(c echo.Context) error {
		if !rest.IsGranted("projects:write", c) {
			return rest.InvalidScopeResponse("projects:write", c)
		}
		var update nerdz.ProjectUpdate
		if err := c.Bind(&update); err != nil {
			return rest.Fail(c, http.StatusBadRequest, "invalid project")
		}
		project := c.Get("project").(*nerdz.Project)
		if err := c.Get("me").(*nerdz.User).UpdateProject(project, &update); err != nil {
			return adminError(c, err)
		}
		return projectInfo(c, project)
	}
}

// Delete handles the request and deletes the project
func Delete() echo.HandlerFunc {

	// swagger:route DELETE /projects/{id} project delete DeleteProject
	//
	// Deletes the project with its posts. Only the owner can.
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: projects:write
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("projects:write", c) {
			return rest.InvalidScopeResponse("projects:write", c)
		}
		if err := c.Get("me").(*nerdz.User).DeleteProject(c.Get("project").(*nerdz.Project)); err != nil {
			return adminError(c, err)
		}
		return rest.Ok(c, nil)
	}
}

// NewMember handles the request and adds a member to the project
func NewMember() echo.HandlerFunc {

	// swagger:route POST /projects/{id}/members/{target} project members NewProjectMember
	//
	// Makes the target user a member of the project. Only the owner can. Returns the members.
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: projects:write
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("projects:write", c) {
			return rest.InvalidScopeResponse("projects:write", c)
		}
		target, err := rest.User("target", c)
		if err != nil {
			return err
		}
		project := c.Get("project").(*nerdz.Project)
		if err = c.Get("me").(*nerdz.User).AddMember(project, target); err != nil {
			return adminError(c, err)
		}
		return rest.Ok(c, members(project))
	}
}

// DeleteMember handles the request and removes a member from the project
func DeleteMember() echo.HandlerFunc {

	// swagger:route DELETE /projects/{id}/members/{target} project members DeleteProjectMember
	//
	// Removes the target user from the members of the project. The owner can, or the member
	// itself, that leaves the project. Returns the members.
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: projects:write
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("projects:write", c) {
			return rest.InvalidScopeResponse("projects:write", c)
		}
		target, err := rest.AnyUser("target", c)
		if err != nil {
			return err
		}
		project := c.Get("project").(*nerdz.Project)
		if err = c.Get("me").(*nerdz.User).RemoveMember(project, target); err != nil {
			return adminError(c, err)
		}
		return rest.Ok(c, members(project))
	}
}

// members returns the members of the project, an empty list when there are none
func members(project *nerdz.Project) []*rest.UserInfo {
	if m := rest.GetUsersInfo(project.Members()); m != nil {
		return m
	}
	return []*rest.UserInfo{}
}
