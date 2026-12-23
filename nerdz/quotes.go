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
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/labstack/gommon/log"
)

// maxQuotes is how many comments of each kind a message can quote: the other tags are dropped
const maxQuotes = 10

var (
	quoteTag   = regexp.MustCompile(`(?i)\[quote=([0-9]+)\|([up])\]`)
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// expandQuotes replaces the tags that quote a comment, [quote=<hcid>|u] of a post on a user's
// board and [quote=<hcid>|p] of a project's post, with the comment, as the website does when it
// saves a message (nerdz.eu Comments::parseQuote):
//
//	[commentquote=[user]bob[/user] <small>[→ c34](/bob.12#c34)</small>]
//	the comment
//	[/commentquote]
//
// Everyone who reads the message reads the quoted comment: only the ones user can read are
// quoted, the tag of any other is removed.
func (user *User) expandQuotes(message string) string {
	if !quoteTag.MatchString(message) {
		return message
	}
	quoted := map[bool]int{}
	message = quoteTag.ReplaceAllStringFunc(message, func(tag string) string {
		m := quoteTag.FindStringSubmatch(tag)
		project := strings.EqualFold(m[2], "p")
		hcid, err := strconv.ParseInt(m[1], 10, 64)
		if quoted[project]++; err != nil || quoted[project] > maxQuotes {
			return ""
		}
		return user.quoteComment(hcid, project)
	})
	return strings.TrimSpace(blankLines.ReplaceAllString(message, "\n\n"))
}

// quoteComment returns the quote of the comment hcid, "" if it does not exist or user can't read it.
func (user *User) quoteComment(hcid int64, project bool) string {
	// a post on a user's board is readable by every logged user; one of a project if the
	// project is visible, or user is among its members or owners
	query := `SELECT a.username, c.message, b.username, p.pid
		FROM comments c JOIN posts p ON p.hpid = c.hpid
		JOIN users a ON a.counter = c."from" JOIN users b ON b.counter = p."to"
		WHERE c.hcid = $1`
	args := []any{hcid}
	separator := "."
	if project {
		query = `SELECT a.username, c.message, b.name, p.pid
			FROM groups_comments c JOIN groups_posts p ON p.hpid = c.hpid
			JOIN users a ON a.counter = c."from" JOIN groups b ON b.counter = p."to"
			WHERE c.hcid = $1 AND (b.visible IS TRUE OR b.counter IN (
				SELECT "to" FROM groups_members WHERE "from" = $2 UNION ALL
				SELECT "to" FROM groups_owners WHERE "from" = $2))`
		args = append(args, user.ID())
		separator = ":"
	}

	var author, message, board string
	var pid uint64
	if err := Db().DB().QueryRow(query, args...).Scan(&author, &message, &board, &pid); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Errorf("quote of the comment %d: %s", hcid, err)
		}
		return ""
	}

	// the names are stored escaped for HTML. The tags are on lines of their own: the comment is
	// a block of the message
	id := strconv.FormatInt(hcid, 10)
	link := "/" + url.QueryEscape(html.UnescapeString(board)) + separator + strconv.FormatUint(pid, 10) + "#c" + id
	return "\n[commentquote=[user]" + html.UnescapeString(author) + "[/user] <small>[→ c" + id + "](" + link + ")</small>]\n" +
		strings.TrimSpace(message) + "\n[/commentquote]\n"
}
