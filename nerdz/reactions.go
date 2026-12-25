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

package nerdz

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/labstack/gommon/log"
	"github.com/lib/pq"
)

// ReactionImageTO is a reaction everyone can use: one of the basic set (From is null) or a custom
// one, uploaded by From on the media host (PUT /v1/media/reactions/{name} of nerdzeu/nerdz-media).
//
// swagger:model
type ReactionImageTO struct {
	Name string `json:"name"`
	// URL is the animation, a WebP; Still its first frame
	URL    string `json:"url"`
	Still  string `json:"still"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// From is who uploaded it, null for the basic set
	From *NotificationUserTO `json:"from"`
}

// ReactionCountTO is a reaction to a message, with how many users reacted with it
//
// swagger:model
type ReactionCountTO struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Still  string `json:"still"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Count  int    `json:"count"`
	// Reacted is true when the current user is among them
	Reacted bool `json:"reacted"`
}

// ReactionTO is the reaction of a user (From) to a message of another (To): to a post (Hpid), a
// comment (Hcid) or a private message (Pmid)
//
// swagger:model
type ReactionTO struct {
	Hpid      uint64    `json:"hpid,omitempty"`
	Hcid      uint64    `json:"hcid,omitempty"`
	Pmid      uint64    `json:"pmid,omitempty"`
	FromInfo  *InfoTO   `json:"from"`
	ToInfo    *InfoTO   `json:"to"`
	Reaction  string    `json:"reaction"`
	Time      time.Time `json:"time"`
	Timestamp int64     `json:"timestamp"`
}

var (
	// ErrReactionNotFound is the error of a reaction that doesn't exist
	ErrReactionNotFound = errors.New("no such reaction")
	// ErrReactionRefused is the error of a reaction the database refuses: a blacklist, too many
	ErrReactionRefused = errors.New("you can't react")
)

// reactionFiles returns the addresses of the files of a reaction: reaction_images.media
func reactionFiles(media string) (url, still string) {
	base := strings.TrimRight(Configuration.MediaURL, "/") + "/" + media
	return base + ".webp", base + ".thumb.webp"
}

// ReactionImages returns the reactions everyone can use: the basic set, in its order, then the
// custom ones by name. Empty without Configuration.MediaURL.
func ReactionImages() ([]*ReactionImageTO, error) {
	ret := []*ReactionImageTO{}
	if Configuration.MediaURL == "" {
		return ret, nil
	}
	rows, err := Db().DB().Query(`SELECT r.name, r.media, r.width, r.height, u.counter, u.username
		FROM reaction_images r LEFT JOIN users u ON u.counter = r."from"
		ORDER BY r."from" IS NOT NULL, CASE WHEN r."from" IS NULL THEN r.id END, r.name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r ReactionImageTO
		var media string
		var from sql.NullInt64
		var username sql.NullString
		if err = rows.Scan(&r.Name, &media, &r.Width, &r.Height, &from, &username); err != nil {
			return nil, err
		}
		r.URL, r.Still = reactionFiles(media)
		if from.Valid {
			r.From = &NotificationUserTO{ID: uint64(from.Int64), Username: username.String}
		}
		ret = append(ret, &r)
	}
	return ret, rows.Err()
}

// reactionTable returns, for a post or a comment (of a user or of a project) or a private message,
// the table of the reactions to it, the column of its id there, and its id
func reactionTable(message interface{}) (table, key string, id uint64, err error) {
	switch message := message.(type) {
	case *UserPost:
		return "reactions", "hpid", message.Hpid, nil
	case *ProjectPost:
		return "groups_reactions", "hpid", message.Hpid, nil
	case *UserPostComment:
		return "comment_reactions", "hcid", message.Hcid, nil
	case *ProjectPostComment:
		return "groups_comment_reactions", "hcid", message.Hcid, nil
	case *Pm:
		return "pm_reactions", "pmid", message.Pmid, nil
	}
	return "", "", 0, fmt.Errorf("invalid parameter type: %s", reflect.TypeOf(message))
}

// reactionCounts returns the reactions to the message id, the ones used first before, as user sees
// them. Empty, never nil, without Configuration.MediaURL.
func reactionCounts(table, key string, id, user uint64) []*ReactionCountTO {
	ret := []*ReactionCountTO{}
	if Configuration.MediaURL == "" {
		return ret
	}
	rows, err := Db().DB().Query(`SELECT i.name, i.media, i.width, i.height, count(*), bool_or(r."from" = $2)
		FROM `+table+` r JOIN reaction_images i ON i.id = r.reaction
		WHERE r.`+key+` = $1 GROUP BY i.id ORDER BY min(r.counter)`, id, user)
	if err != nil {
		log.Errorf("reactionCounts(%s, %d): %s", table, id, err)
		return ret
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r ReactionCountTO
		var media string
		if err = rows.Scan(&r.Name, &media, &r.Width, &r.Height, &r.Count, &r.Reacted); err != nil {
			log.Errorf("reactionCounts(%s, %d): %s", table, id, err)
			return ret
		}
		r.URL, r.Still = reactionFiles(media)
		ret = append(ret, &r)
	}
	if err := rows.Err(); err != nil {
		log.Errorf("reactionCounts(%s, %d): %s", table, id, err)
	}
	return ret
}

const reactionColumns = `r."from", r."to", i.name, r."time"`

// queryReactions returns the reactions to the message whose key column is id, from a query that
// selects reactionColumns
func queryReactions(key string, id uint64, query string, args ...any) ([]*ReactionTO, error) {
	rows, err := Db().DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ret := []*ReactionTO{}
	var ids []uint64 // from and to of each reaction
	for rows.Next() {
		var r ReactionTO
		var from, to uint64
		if err := rows.Scan(&from, &to, &r.Reaction, &r.Time); err != nil {
			return nil, err
		}
		switch key {
		case "hpid":
			r.Hpid = id
		case "hcid":
			r.Hcid = id
		default:
			r.Pmid = id
		}
		r.Timestamp = r.Time.Unix()
		ret = append(ret, &r)
		ids = append(ids, from, to)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// the users after the rows, as in matchedComments
	infos := make(map[uint64]*InfoTO)
	for _, u := range Users(ids) {
		if _, ok := infos[u.ID()]; !ok {
			infos[u.ID()] = u.Info().GetTO()
		}
	}
	for i, r := range ret {
		r.FromInfo, r.ToInfo = infos[ids[2*i]], infos[ids[2*i+1]]
	}
	return ret, nil
}

// Reactions returns who reacted to the message, and with what, the first before
func Reactions(message interface{}) ([]*ReactionTO, error) {
	table, key, id, err := reactionTable(message)
	if err != nil {
		return nil, err
	}
	return queryReactions(key, id, `SELECT `+reactionColumns+` FROM `+table+` r
		JOIN reaction_images i ON i.id = r.reaction WHERE r.`+key+` = $1 ORDER BY r.counter`, id)
}

// React adds the reaction called name of the user to the message: a user can add more than one,
// each once (adding it again changes nothing). The trigger of the tables (013_reactions.sql) sets
// the author of the message and refuses what is not allowed: ErrReactionRefused.
func (user *User) React(message interface{}, name string) (*ReactionTO, error) {
	table, key, id, err := reactionTable(message)
	if err != nil {
		return nil, err
	}
	var image uint64
	err = Db().DB().QueryRow(`SELECT id FROM reaction_images WHERE name = $1`, name).Scan(&image)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrReactionNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err = Db().DB().Exec(`INSERT INTO `+table+` (`+key+`, "from", reaction) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, id, user.ID(), image); err != nil {
		return nil, reactionError(err)
	}
	reactions, err := queryReactions(key, id, `SELECT `+reactionColumns+` FROM `+table+` r
		JOIN reaction_images i ON i.id = r.reaction
		WHERE r.`+key+` = $1 AND r."from" = $2 AND r.reaction = $3`, id, user.ID(), image)
	if err != nil {
		return nil, err
	}
	if len(reactions) == 0 {
		return nil, sql.ErrNoRows // removed meanwhile
	}
	return reactions[0], nil
}

// reactionError turns what the trigger raises into an ErrReactionRefused the user can read
func reactionError(err error) error {
	var e *pq.Error
	if !errors.As(err, &e) || e.Code != "P0001" { // raise_exception
		return err
	}
	why := "try again later"
	switch {
	case strings.HasPrefix(e.Message, "FLOOD"):
		why = "too many reactions in a few seconds, wait a moment"
	case e.Message == "TOO_MANY_REACTIONS":
		why = "there are already 20 different reactions"
	case e.Message == "YOU_BLACKLISTED_THIS_USER":
		why = "you blacklisted this user"
	case e.Message == "YOU_HAVE_BEEN_BLACKLISTED":
		why = "you have been blacklisted"
	}
	return fmt.Errorf("%w: %s", ErrReactionRefused, why)
}

// Unreact removes the reaction called name of the user from the message, if it is there
func (user *User) Unreact(message interface{}, name string) error {
	table, key, id, err := reactionTable(message)
	if err != nil {
		return err
	}
	_, err = Db().DB().Exec(`DELETE FROM `+table+` WHERE `+key+` = $1 AND "from" = $2
		AND reaction = (SELECT id FROM reaction_images WHERE name = $3)`, id, user.ID(), name)
	return err
}
