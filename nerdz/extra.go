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

import "github.com/labstack/gommon/log"

// postExtra returns the number of comments of the post (without the ones of the
// users in the blacklist of the user, that are not shown), the vote of the user
// and if the user disabled the notifications for the post (locked it)
func postExtra(hpid uint64, project bool, user uint64) (comments uint64, vote int8, locked bool) {
	q := `SELECT (SELECT COUNT(*) FROM comments WHERE hpid = $1
            AND "from" NOT IN (SELECT "to" FROM blacklist WHERE "from" = $2)
            AND "to" NOT IN (SELECT "to" FROM blacklist WHERE "from" = $2)),
        COALESCE((SELECT vote FROM thumbs WHERE hpid = $1 AND "from" = $2), 0),
        EXISTS(SELECT 1 FROM posts_no_notify WHERE hpid = $1 AND "user" = $2)`
	if project {
		q = `SELECT (SELECT COUNT(*) FROM groups_comments WHERE hpid = $1
            AND "from" NOT IN (SELECT "to" FROM blacklist WHERE "from" = $2)),
        COALESCE((SELECT vote FROM groups_thumbs WHERE hpid = $1 AND "from" = $2), 0),
        EXISTS(SELECT 1 FROM groups_posts_no_notify WHERE hpid = $1 AND "user" = $2)`
	}
	if err := Db().DB().QueryRow(q, hpid, user).Scan(&comments, &vote, &locked); err != nil {
		log.Errorf("postExtra(%d): %s", hpid, err)
	}
	return
}

// commentExtra returns the sum of the votes of the comment and the vote of the user
func commentExtra(hcid uint64, project bool, user uint64) (rate int, vote int8) {
	table := "comment_thumbs"
	if project {
		table = "groups_comment_thumbs"
	}
	q := `SELECT COALESCE((SELECT SUM(vote) FROM ` + table + ` WHERE hcid = $1), 0),
        COALESCE((SELECT vote FROM ` + table + ` WHERE hcid = $1 AND "from" = $2), 0)`
	if err := Db().DB().QueryRow(q, hcid, user).Scan(&rate, &vote); err != nil {
		log.Errorf("commentExtra(%d): %s", hcid, err)
	}
	return
}
