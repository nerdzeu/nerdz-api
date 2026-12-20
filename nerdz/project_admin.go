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

package nerdz

import (
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nerdzeu/nerdz-api/utils"
)

// ProjectFields are the fields of a project that its owner chooses, in plain text (not
// escaped for HTML). Name is set only when the project is created.
type ProjectFields struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Goal        string `json:"goal"`
	Website     string `json:"website"`
	Photo       string `json:"photo"`
	// Private: only the users that are logged in see the project, as a private profile
	Private bool `json:"private"`
	// Open: everybody can write in the project, not only the owner and the members
	Open bool `json:"open"`
	// Visible: the project is listed and visible to everybody, not only to the owner and the members
	Visible bool `json:"visible"`
}

// ProjectUpdate is a change of a project: the fields that are null don't change
type ProjectUpdate struct {
	Description *string `json:"description"`
	Goal        *string `json:"goal"`
	Website     *string `json:"website"`
	Photo       *string `json:"photo"`
	Private     *bool   `json:"private"`
	Open        *bool   `json:"open"`
	Visible     *bool   `json:"visible"`
}

// ErrInvalidProject wraps the errors of the values a project can't have
var ErrInvalidProject = errors.New("invalid project")

// ErrProjectLimit is the error of a user that created too many projects in a short time
var ErrProjectLimit = errors.New("too many new projects: try again later")

const (
	// the limits of the website (MIN_LENGTH_USER) and of the column groups.name
	minProjectName = 2
	maxProjectName = 30
	// maxNewProjects is how many projects a user can create in newProjectsWindow: the website
	// asks a captcha
	maxNewProjects    = 3
	newProjectsWindow = 24 * time.Hour
)

func invalidProject(format string, a ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrInvalidProject, fmt.Sprintf(format, a...))
}

// validateProjectName checks a new name as pages/common/validateproject.php
func validateProjectName(name string) error {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < minProjectName {
		return invalidProject("name: at least %d characters", minProjectName)
	}
	if utf8.RuneCountInString(name) >= maxProjectName || len(html.EscapeString(name)) > maxProjectName {
		return invalidProject("name: too long")
	}
	if _, err := strconv.ParseFloat(name, 64); err == nil {
		return invalidProject("name: it can't be a number")
	}
	if strings.HasPrefix(name, "~") {
		return invalidProject("name: it can't start with ~")
	}
	if strings.ContainsAny(name, "#+&%[]") {
		return invalidProject("name: the characters # + & %% [ ] are not allowed")
	}
	return nil
}

// projectText validates the description, the goal, the website and the photo, and returns
// them as the database stores them: the description and the goal (Markdown) as written, the
// links escaped for HTML
func projectText(description, goal, website, photo string) ([]string, error) {
	description, goal = strings.TrimSpace(description), strings.TrimSpace(goal)
	website, photo = strings.TrimSpace(website), strings.TrimSpace(photo)
	if description == "" {
		return nil, invalidProject("description: required")
	}
	if !utf8.ValidString(description) || !utf8.ValidString(goal) {
		return nil, invalidProject("invalid text")
	}
	for _, link := range []struct{ name, value string }{{"website", website}, {"photo", photo}} {
		if link.value != "" && !IsValidURL(link.value) {
			return nil, invalidProject("%s: not a valid URL", link.name)
		}
		if len(html.EscapeString(link.value)) > maxLinkBytes {
			return nil, invalidProject("%s: too long", link.name)
		}
	}
	return []string{description, goal, html.EscapeString(website), html.EscapeString(photo)}, nil
}

func nullable(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

// CreateProject creates a project owned by the user
func (user *User) CreateProject(fields *ProjectFields) (*Project, error) {
	name := strings.TrimSpace(fields.Name)
	if err := validateProjectName(name); err != nil {
		return nil, err
	}
	text, err := projectText(fields.Description, fields.Goal, fields.Website, fields.Photo)
	if err != nil {
		return nil, err
	}
	escaped := html.EscapeString(name)

	tx, err := Db().DB().Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// one creation at a time: the names are unique without an index
	if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('nerdz-api: new project'))`); err != nil {
		return nil, err
	}
	var count int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM groups_owners WHERE "from" = $1 AND "time" > $2`,
		user.ID(), time.Now().UTC().Add(-newProjectsWindow)).Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxNewProjects {
		return nil, ErrProjectLimit
	}
	var exists bool
	if err = tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM groups WHERE lower(name) = lower($1))`, escaped).Scan(&exists); err != nil {
		return nil, err
	}
	if exists {
		return nil, invalidProject("name: a project with this name exists")
	}
	var id uint64
	if err = tx.QueryRow(`INSERT INTO groups (name, description, goal, website, photo, private, open, visible)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING counter`,
		escaped, text[0], text[1], nullable(text[2]), nullable(text[3]),
		fields.Private, fields.Open, fields.Visible).Scan(&id); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`INSERT INTO groups_owners ("from", "to") VALUES ($1, $2)`, user.ID(), id); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return NewProject(id)
}

func (user *User) isOwner(project *Project) error {
	if project.NumericOwner() != user.ID() {
		return ErrNotAllowed
	}
	return nil
}

// UpdateProject changes the fields of the update that are not null. Only the owner can.
func (user *User) UpdateProject(project *Project, u *ProjectUpdate) error {
	if err := user.isOwner(project); err != nil {
		return err
	}
	// the description and the goal are Markdown, stored as written; the links are stored escaped
	value := func(v *string, current string, escaped bool) string {
		if v != nil {
			return *v
		}
		if escaped {
			return html.UnescapeString(current)
		}
		return current
	}
	text, err := projectText(value(u.Description, project.Description, false), value(u.Goal, project.Goal, false),
		value(u.Website, project.Website.String, true), value(u.Photo, project.Photo.String, true))
	if err != nil {
		return err
	}
	flag := func(v *bool, current bool) bool {
		if v == nil {
			return current
		}
		return *v
	}
	private, open, visible := flag(u.Private, project.Private), flag(u.Open, project.Open), flag(u.Visible, project.Visible)
	if _, err = Db().DB().Exec(`UPDATE groups SET description = $1, goal = $2, website = $3, photo = $4,
		private = $5, open = $6, visible = $7 WHERE counter = $8`,
		text[0], text[1], nullable(text[2]), nullable(text[3]), private, open, visible, project.ID()); err != nil {
		return err
	}
	if p, e := NewProject(project.ID()); e == nil {
		*project = *p
	}
	return nil
}

// AddMember makes other a member of the project. Only the owner can.
func (user *User) AddMember(project *Project, other *User) error {
	if err := user.isOwner(project); err != nil {
		return err
	}
	if other.ID() == user.ID() {
		return invalidProject("the owner is not a member")
	}
	if utils.InSlice(other.ID(), project.NumericMembers()) {
		return nil
	}
	// the database refuses a user blacklisted by the owner, or that blacklisted the owner
	_, err := Db().DB().Exec(`INSERT INTO groups_members ("from", "to") VALUES ($1, $2)`, other.ID(), project.ID())
	return err
}

// RemoveMember removes other from the members of the project. Only the owner can, or the
// member itself, that leaves the project.
func (user *User) RemoveMember(project *Project, other *User) error {
	if user.ID() != other.ID() {
		if err := user.isOwner(project); err != nil {
			return err
		}
	}
	_, err := Db().DB().Exec(`DELETE FROM groups_members WHERE "from" = $1 AND "to" = $2`, other.ID(), project.ID())
	return err
}

// DeleteProject deletes the project, with its posts. Only the owner can.
func (user *User) DeleteProject(project *Project) error {
	if err := user.isOwner(project); err != nil {
		return err
	}
	_, err := Db().DB().Exec(`DELETE FROM groups WHERE counter = $1`, project.ID())
	return err
}
