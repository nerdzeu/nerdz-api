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

package router_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// TestMain turns the flood limits of the database off while the tests of the endpoints run:
// they act as the same user many times a second. The nerdz package tests the limits.
func TestMain(m *testing.M) {
	db := nerdz.Db()
	// a table of the database, not a temporary one: the restore may run on another connection
	if err := db.Exec(`CREATE TABLE IF NOT EXISTS saved_flood_limits AS SELECT * FROM flood_limits`); err != nil {
		panic(err)
	}
	if err := db.Exec(`UPDATE flood_limits SET "time" = '0 seconds'`); err != nil {
		panic(err)
	}
	code := m.Run()
	if err := db.Exec(`UPDATE flood_limits f SET "time" = s."time" FROM saved_flood_limits s WHERE s.table_name = f.table_name`); err != nil {
		fmt.Fprintln(os.Stderr, "unable to restore the flood limits:", err)
		code = 1
	} else if err := db.Exec(`DROP TABLE saved_flood_limits`); err != nil {
		fmt.Fprintln(os.Stderr, "unable to drop saved_flood_limits:", err)
	}
	os.Exit(code)
}
