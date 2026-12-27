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

package nerdz_test

import (
	"bytes"
	"testing"

	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// An empty list is not an error, and a query that fails is
func TestEmptyListsAreNotLogged(t *testing.T) {
	const author = 12
	var out bytes.Buffer
	old := log.Output()
	log.SetOutput(&out)
	defer log.SetOutput(old)

	noFloodControl(t)
	hpid := insert(t, `INSERT INTO posts("from", "to", pid, message, lang) VALUES ($1, $1, 0, 'no comments', 'en') RETURNING hpid`, author)
	defer execute(t, `DELETE FROM posts WHERE hpid = $1`, hpid)
	post, err := nerdz.NewUserPost(hpid)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(*post.Comments(nerdz.CommentlistOptions{N: 10})); n != 0 {
		t.Fatalf("%d comments", n)
	}
	if out.Len() != 0 {
		t.Errorf("logged: %s", out.String())
	}

	execute(t, `ALTER TABLE comments RENAME TO comments_away`)
	post.Comments(nerdz.CommentlistOptions{N: 10})
	execute(t, `ALTER TABLE comments_away RENAME TO comments`)
	if out.Len() == 0 {
		t.Error("the error of a query is not logged")
	}
}
