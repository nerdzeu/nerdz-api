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

	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/utils"
)

// Users returns a slice of pointer to User, fetched from its Ids
func Users(ids []uint64) []*User {
	if len(ids) == 0 {
		return nil
	}
	var users []User
	var profiles []Profile
	if err := Db().Model(User{}).Where("counter IN (?)", ids).Scan(&users); err != nil {
		log.Errorf("Users: %s", err)
		return nil
	}
	if err := Db().Model(Profile{}).Where("counter IN (?)", ids).Scan(&profiles); err != nil {
		log.Errorf("Users: profiles: %s", err)
		return nil
	}
	byID := make(map[uint64]*User, len(users))
	for i := range users {
		byID[users[i].Counter] = &users[i]
	}
	for _, profile := range profiles {
		if user, ok := byID[profile.Counter]; ok {
			user.Profile = profile
		}
	}
	return inOrder(ids, byID)
}

// Projects returns a slice of pointer to Project, fetched from its Ids
func Projects(ids []uint64) []*Project {
	if len(ids) == 0 {
		return nil
	}
	var projects []Project
	if err := Db().Model(Project{}).Where("counter IN (?)", ids).Scan(&projects); err != nil {
		log.Errorf("Projects: %s", err)
		return nil
	}
	byID := make(map[uint64]*Project, len(projects))
	for i := range projects {
		byID[projects[i].Counter] = &projects[i]
	}
	return inOrder(ids, byID)
}

// inOrder returns the boards of ids, in their order, without the ones that do not exist
func inOrder[T any](ids []uint64, byID map[uint64]*T) []*T {
	boards := make([]*T, 0, len(ids))
	for _, id := range ids {
		if board, ok := byID[id]; ok {
			boards = append(boards, board)
		}
	}
	return boards
}

// Infos returns a slice of pointer to Info
func Infos(slice interface{}) []*Info {
	var infos []*Info

	switch boards := slice.(type) {
	case []*User:
		for _, elem := range boards {
			infos = append(infos, elem.Info())
		}
	case []*Project:
		for _, elem := range boards {
			infos = append(infos, elem.Info())
		}
	}
	return infos
}

// AtMostPosts returns a uint8 that's the number of posts to be retrieved
func AtMostPosts(n uint64) uint8 {
	return uint8(utils.AtMost(n, MinPosts, MaxPosts))
}

// AtMostComments returns a uint64 that's the number of comments to be retrieved
func AtMostComments(n uint64) uint8 {
	return uint8(utils.AtMost(n, MinComments, MaxComments))
}

// AtMostPms returns a uint64 that's the number of pms to be retrieved
func AtMostPms(n uint64) uint8 {
	return uint8(utils.AtMost(n, MinPms, MaxPms))
}

// logScan logs the error of a query that reads a list, if any: igor returns sql.ErrNoRows when
// there are no rows, and an empty list is not an error
func logScan(what string, err error) {
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Errorf("%s: %s", what, err)
	}
}
