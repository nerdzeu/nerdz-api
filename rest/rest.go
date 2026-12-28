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
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/utils"
)

// sf is the recursive function used to build the structure neeeded by SelectFields
func sf(in interface{}, c echo.Context) (interface{}, error) {

	in = reflect.Indirect(reflect.ValueOf(in)).Interface()
	Type := reflect.TypeOf(in)

	switch Type.Kind() {
	case reflect.Struct:
		ret := make(map[string]interface{})
		value := reflect.ValueOf(in)
		if fieldString := c.QueryParam("fields"); fieldString != "" {
			fields := strings.Split(fieldString, ",")
			for _, field := range fields {
				fieldName := utils.UpperFirst(field)
				if structField, ok := Type.FieldByName(fieldName); ok {
					jsonTag := structField.Tag.Get("json")
					if jsonTag != "-" && jsonTag != "" {
						ret[strings.Split(jsonTag, ",")[0]] = value.FieldByName(fieldName).Interface()
					}
				} else {
					// Else check if json field name is different from struct field name (with first letter in uppercase)
					// this is the user expected behaviour, but we prefer the above approach to speed up the process
					var found bool
					for i := 0; i < Type.NumField(); i++ {
						jsonTag := Type.Field(i).Tag.Get("json")
						if jsonTag != "" && strings.Split(jsonTag, ",")[0] == field {
							ret[field] = value.Field(i).Interface()
							found = true
							break
						}
					}
					if !found {
						return nil, fmt.Errorf("field %s does not exist", field)
					}
				}
			}
		} else {
			for i := 0; i < Type.NumField(); i++ {
				jsonTag := Type.Field(i).Tag.Get("json")
				if jsonTag != "-" && jsonTag != "" {
					ret[strings.Split(jsonTag, ",")[0]] = value.Field(i).Interface()
				}
			}
		}
		return &ret, nil

	case reflect.Slice:
		value := reflect.ValueOf(in)
		ret := make([]interface{}, value.Len())
		for i := 0; i < value.Len(); i++ {
			if m, e := sf(value.Index(i).Elem().Interface(), c); e == nil {
				ret[i] = m
			} else {
				return nil, fmt.Errorf("field number %d: %w", i, e)
			}
		}
		return &ret, nil
	}

	return nil, errors.New("input parameter is not a struct or a slice of struct")
}

// SelectFields changes the json part of struct tags of in interface{} (that must by a struct or a slice of structs with the right json tags)
// Selecting only specified fields (in the query string "fields" value). If "fields" is not present the input parameter is unchanged
// returns error when there's a problem with some required field.
// otherwise returns nil and ends the request, printing the c.JSON of the input value, with its field selected
func SelectFields(in interface{}, c echo.Context) error {
	var ret interface{}
	var e error

	if ret, e = sf(in, c); e != nil {
		return c.JSON(http.StatusBadRequest, &Response{
			HumanMessage: e.Error(),
			Message:      e.Error(),
			Status:       http.StatusBadRequest,
			Success:      false,
		})
	}
	message := "success"
	return c.JSON(http.StatusOK, &Response{
		Data:         ret,
		HumanMessage: message,
		Message:      message,
		Status:       http.StatusOK,
		Success:      true,
	})
}

// IsGranted returns true if the c.Get("scopes") slice contains the scope or
// there's a compatible scope into the slice
func IsGranted(scope string, c echo.Context) bool {
	return nerdz.Grants(c.Get("scopes").([]string), scope)
}

// InvalidScopeResponse prints a JSON response and returns a error
// asserting that the required scope is missing from the accepted scopes
func InvalidScopeResponse(requiredScope string, c echo.Context) error {
	message := "Required scope (" + requiredScope + ") is missing"
	if err := c.JSON(http.StatusForbidden, &Response{
		HumanMessage: message,
		Message:      message,
		Status:       http.StatusForbidden,
		Success:      false,
	}); err != nil {
		log.Errorf("Error while writing response: %s", err.Error())
	}
	return errors.New(message)
}

// maxPage is the most elements of a page (Page)
const maxPage = 100

// Page returns the page of the list that the request asks for: at most n (100) elements after the
// first offset. Without n in the request it is the whole list.
func Page[T any](c echo.Context, list []T) []T {
	n, err := strconv.Atoi(c.QueryParam("n"))
	if err != nil || n <= 0 {
		return list
	}
	offset, _ := strconv.Atoi(c.QueryParam("offset"))
	offset = min(max(offset, 0), len(list))
	return list[offset:min(offset+min(n, maxPage), len(list))]
}

// UsersPage returns the infos of the users of the Page of ids. Asked in pages, they are in the
// order of their ids, that doesn't change from a page to the next.
func UsersPage(c echo.Context, ids []uint64) []*UserInfo {
	if c.QueryParam("n") != "" {
		slices.Sort(ids)
	}
	return GetUsersInfo(nerdz.Users(Page(c, ids)))
}

// ErrZeroID is the error of the id 0: no row has it, and igor ignores the empty fields of a
// condition, so it would select any row.
var ErrZeroID = errors.New("0 is not a valid identifier")

// ErrNotFound is the error of a name that no user, or project, has
var ErrNotFound = errors.New("not found")

// LookupStatus returns the status of the answer to a lookup that failed with err: 404 when what the
// request asks for does not exist (a client can forget it), 400 for anything else, as an identifier
// that is not valid.
func LookupStatus(err error) int {
	if errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

// ParseID parses the numeric id param
func ParseID(param string) (uint64, error) {
	id, err := strconv.ParseUint(param, 10, 64)
	if err == nil && id == 0 {
		err = ErrZeroID
	}
	return id, err
}

// pathParam returns the parameter name of the path, decoded: echo takes it from the encoded path when
// there is one, that is when a name has characters like ";" or "#"
func pathParam(c echo.Context, name string) string {
	param := c.Param(name)
	if c.Request().URL.RawPath == "" {
		return param
	}
	if decoded, err := url.PathUnescape(param); err == nil {
		return decoded
	}
	return param
}

// resolveID parses param as a numeric id. If param is not a number it is a name (username
// or project name, case insensitive) and query, that has a single parameter, returns its id.
func resolveID(param, query string) (uint64, error) {
	if id, err := strconv.ParseUint(param, 10, 64); err == nil {
		if id == 0 {
			return 0, ErrZeroID
		}
		return id, nil
	}
	var id uint64
	// the names are stored, and answered, escaped: a client sends them as they are read, or as
	// they were answered
	for _, name := range []string{utils.EscapeHTML(param), param} {
		err := nerdz.Db().DB().QueryRow(query, name).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	return 0, fmt.Errorf("%s %w", param, ErrNotFound)
}

// User extract "id" (a numeric id or a username) from the url parameter, parse it and returns
// the User if the "me" (in the context) user is allowed to see it.
// Otherwise returns an error
func User(userID string, c echo.Context) (*nerdz.User, error) {
	return findUser(userID, c, true)
}

// AnyUser is User without the check that "me" can see the profile: to take out of one's lists a
// user who blacklisted "me"
func AnyUser(userID string, c echo.Context) (*nerdz.User, error) {
	return findUser(userID, c, false)
}

func findUser(userID string, c echo.Context, mustSee bool) (*nerdz.User, error) {
	var id uint64
	var err error
	if id, err = resolveID(pathParam(c, userID), `SELECT counter FROM users WHERE lower(username) = lower($1)`); err != nil {
		status := LookupStatus(err)
		if e := c.JSON(status, &Response{
			HumanMessage: "Invalid user identifier specified",
			Message:      err.Error(),
			Status:       uint(status),
			Success:      false,
		}); e != nil {
			log.Errorf("Error while writing response: %s", e.Error())
		}
		return nil, err
	}

	var user *nerdz.User
	if user, err = nerdz.NewUser(id); err != nil {
		status := LookupStatus(err)
		if e := c.JSON(status, &Response{
			HumanMessage: "User does not exists",
			Message:      err.Error(),
			Status:       uint(status),
			Success:      false,
		}); e != nil {
			log.Errorf("Error while writing response: %s", e.Error())
		}

		return nil, err
	}

	me := c.Get("me").(*nerdz.User)
	if mustSee && !me.CanSee(user) {
		message := "You can't see the required profile"
		if err = c.JSON(http.StatusForbidden, &Response{
			HumanMessage: message,
			Message:      message,
			Status:       http.StatusForbidden,
			Success:      false,
		}); err != nil {
			log.Errorf("Error while writing response: %s", err.Error())
		}
		return nil, errors.New(strings.ToLower(message))
	}
	return user, nil
}

// Project extract "id" from the url parameter, parse it and returns
// the Project if the "me" (in the context) user is allowed to see it.
// Otherwise returns an error
func Project(projectID string, c echo.Context) (*nerdz.Project, error) {
	return findProject(projectID, c, true)
}

// AnyProject is Project without the check that "me" can see it: to stop following a project
// that has been hidden
func AnyProject(projectID string, c echo.Context) (*nerdz.Project, error) {
	return findProject(projectID, c, false)
}

func findProject(projectID string, c echo.Context, mustSee bool) (*nerdz.Project, error) {
	var id uint64
	var e error
	if id, e = resolveID(pathParam(c, projectID), `SELECT counter FROM groups WHERE lower(name) = lower($1)`); e != nil {
		status := LookupStatus(e)
		if err := c.JSON(status, &Response{
			HumanMessage: "Invalid project identifier specified",
			Message:      e.Error(),
			Status:       uint(status),
			Success:      false,
		}); err != nil {
			log.Errorf("Error while writing response: %s", err.Error())
		}
		return nil, e
	}

	var project *nerdz.Project
	if project, e = nerdz.NewProject(id); e != nil {
		status := LookupStatus(e)
		if err := c.JSON(status, &Response{
			HumanMessage: "Project does not exists",
			Message:      e.Error(),
			Status:       uint(status),
			Success:      false,
		}); err != nil {
			log.Errorf("Error while writing response: %s", err.Error())
		}
		return nil, e
	}

	me := c.Get("me").(*nerdz.User)
	if mustSee && !me.CanSee(project) {
		message := "You can't see the required project"
		if err := c.JSON(http.StatusForbidden, &Response{
			HumanMessage: message,
			Message:      message,
			Status:       http.StatusForbidden,
			Success:      false,
		}); err != nil {
			log.Errorf("Error while writing response: %s", err.Error())
		}
		return nil, errors.New("you can't see the required project")
	}
	return project, nil
}

// GetUserInfo returns the *UserInfo of the user
func GetUserInfo(user *nerdz.User) *UserInfo {
	var info UserInfo
	info.Info = user.Info().GetTO()
	info.Contacts = user.ContactInfo().GetTO()
	info.Personal = user.PersonalInfo().GetTO()
	return &info
}

// GetUsersInfo returns a slice of *Interfations
func GetUsersInfo(users []*nerdz.User) (usersInfo []*UserInfo) {
	for _, u := range users {
		usersInfo = append(usersInfo, GetUserInfo(u))
	}
	return
}

// GetProjectInfo returns the *ProjectInfo of the project
func GetProjectInfo(project *nerdz.Project) *ProjectInfo {
	var info ProjectInfo
	info.Info = project.Info().GetTO()
	return &info
}

// GetProjectsInfo returns a slice of *Interfations
func GetProjectsInfo(projects []*nerdz.Project) (projectsInfo []*ProjectInfo) {
	for _, u := range projects {
		projectsInfo = append(projectsInfo, GetProjectInfo(u))
	}
	return
}

// GetUserRelation returns the relation between me and other
func GetUserRelation(me, other *nerdz.User) *UserRelation {
	followers := other.NumericFollowers()
	return &UserRelation{
		Following:   utils.InSlice(me.ID(), followers),
		Follower:    utils.InSlice(other.ID(), me.NumericFollowers()),
		Blacklisted: utils.InSlice(other.ID(), me.NumericBlacklist()),
		Whitelisted: utils.InSlice(other.ID(), me.NumericWhitelist()),
		Followers:   len(followers),
		Followings:  len(other.NumericUserFollowing()),
	}
}

// GetProjectDetails returns the details of project as seen by me
func GetProjectDetails(me *nerdz.User, project *nerdz.Project) *ProjectDetails {
	followers := project.NumericFollowers()
	members := project.NumericMembers()
	return &ProjectDetails{
		Description:  project.Description,
		Goal:         project.Goal,
		Website:      project.Website.String,
		Photo:        project.Photo.String,
		Private:      project.Private,
		Visible:      project.Visible,
		Open:         project.Open,
		CreationTime: project.CreationTime,
		Members:      len(members),
		Followers:    len(followers),
		Following:    utils.InSlice(me.ID(), followers),
		Member:       utils.InSlice(me.ID(), members),
		Owner:        project.NumericOwner() == me.ID(),
	}
}
