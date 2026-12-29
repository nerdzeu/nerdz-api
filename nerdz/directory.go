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
	"time"

	"github.com/labstack/gommon/log"
)

// TrendTO is a hashtag of the trends: People is how many people talked about it in the last year
// and Score how much it is a trend now (trending), Posts is how many posts have it (popular), Time
// when it was used last (newest)
//
// swagger:model
type TrendTO struct {
	Tag       string     `json:"tag"`
	People    uint64     `json:"people,omitempty"`
	Score     float64    `json:"score,omitempty"`
	Posts     uint64     `json:"posts,omitempty"`
	Time      *time.Time `json:"time,omitempty"`
	Timestamp int64      `json:"timestamp,omitempty"`
}

// TrendsTO are the trends of the website: the hashtags people talk about now (the best first, it
// can be empty), the most used ones ever and the last used ones
//
// swagger:model
type TrendsTO struct {
	Trending []*TrendTO `json:"trending"`
	Popular  []*TrendTO `json:"popular"`
	Newest   []*TrendTO `json:"newest"`
}

const maxTrends = 10

// Trends returns the trends. The website shows the trending and the newest (class/Trend.class.php):
// the function trends of the database (028_trends.sql) has the formula, for both.
func Trends() (*TrendsTO, error) {
	trending, err := trends(`SELECT tag, people, score, 0, NULL FROM trends($1)`, maxTrends)
	if err != nil {
		return nil, err
	}
	popular, err := trends(`SELECT lower(tag), 0, 0, COUNT(*) AS posts, NULL FROM posts_classification
		GROUP BY lower(tag) ORDER BY posts DESC, lower(tag) LIMIT $1`, maxTrends)
	if err != nil {
		return nil, err
	}
	newest, err := trends(`SELECT tag, 0, 0, 0, "time" FROM (
			SELECT DISTINCT ON (lower(tag)) tag, "time" FROM posts_classification ORDER BY lower(tag), "time" DESC
		) AS t ORDER BY "time" DESC LIMIT $1`, maxTrends)
	if err != nil {
		return nil, err
	}
	return &TrendsTO{Trending: trending, Popular: popular, Newest: newest}, nil
}

// Hashtags returns the n hashtags the user used in the most posts, with the number of posts and the
// last time. The ones of the hidden projects are not there.
func (user *User) Hashtags(n int) ([]*TrendTO, error) {
	return trends(`SELECT tag, 0, 0, posts, last FROM user_hashtags($1, false, $2)`, user.ID(), n)
}

// trends runs query, that selects the tag, the people, the score, the number of posts and the time (or NULL)
func trends(query string, args ...any) ([]*TrendTO, error) {
	rows, err := Db().DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ret := []*TrendTO{}
	for rows.Next() {
		var t TrendTO
		var at sql.NullTime
		if err = rows.Scan(&t.Tag, &t.People, &t.Score, &t.Posts, &at); err != nil {
			return nil, err
		}
		if at.Valid {
			t.Time, t.Timestamp = &at.Time, at.Time.Unix()
		}
		ret = append(ret, &t)
	}
	return ret, rows.Err()
}

// DirectoryOptions select a page of the list of the users or of the projects
type DirectoryOptions struct {
	// Order is "name" (the username, or the name of the project), "newest" (registration or
	// creation time, the last first) or, for users only, "last" (the last seen first)
	Order  string
	N      int
	Offset int
}

func (o *DirectoryOptions) normalize() {
	if o.N <= 0 || o.N > 50 {
		o.N = 20
	}
	if o.Offset < 0 {
		o.Offset = 0
	}
}

// UsersDirectory returns a page of the users the user can see (the ones that didn't
// blacklist the user)
func (user *User) UsersDirectory(o DirectoryOptions) []*User {
	o.normalize()
	order := `lower(username), counter`
	switch o.Order {
	case "newest":
		order = `registration_time DESC, counter DESC`
	case "last":
		order = `CASE WHEN viewonline THEN last ELSE NULL END DESC NULLS LAST, counter DESC`
	}
	return Users(directoryIDs(`SELECT counter FROM users
		WHERE counter NOT IN (SELECT "from" FROM blacklist WHERE "to" = $1)
		ORDER BY `+order+` LIMIT $2 OFFSET $3`, user.ID(), o.N, o.Offset))
}

// ProjectsDirectory returns a page of the projects the user can see: the visible ones and the
// ones of which the user is the owner or a member
func (user *User) ProjectsDirectory(o DirectoryOptions) []*Project {
	o.normalize()
	order := `lower(name), counter`
	if o.Order == "newest" {
		order = `creation_time DESC, counter DESC`
	}
	return Projects(directoryIDs(`SELECT counter FROM groups g
		WHERE visible OR EXISTS (SELECT 1 FROM groups_owners WHERE "to" = g.counter AND "from" = $1)
			OR EXISTS (SELECT 1 FROM groups_members WHERE "to" = g.counter AND "from" = $1)
		ORDER BY `+order+` LIMIT $2 OFFSET $3`, user.ID(), o.N, o.Offset))
}

// directoryIDs returns the ids that the query selects
func directoryIDs(query string, args ...interface{}) []uint64 {
	ids := []uint64{}
	rows, err := Db().DB().Query(query, args...)
	if err != nil {
		log.Errorf("directoryIDs: %s", err)
		return ids
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id uint64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		log.Errorf("directoryIDs: %s", err)
	}
	return ids
}
