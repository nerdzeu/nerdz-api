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
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/galeone/igor"
)

var db *igor.Database

// This is the first method called. Parse the configuration file, populate the environment values and create the connection to the db
func init() {
	// CONF_FILE first: parsing the command line here, in a package init, would reject the
	// flags of other programs that import the package, like the ones of go test
	file := os.Getenv("CONF_FILE")
	if file == "" {
		flag.Parse()
		if args := flag.Args(); len(args) == 1 {
			file = args[0]
		}
	}
	if file == "" {
		panic(fmt.Sprintln("Configuration file is required.\nUse: CONF_FILE environment variable or cli args"))
	}

	var err error

	if err = initConfiguration(file); err != nil {
		panic(fmt.Sprintf("[!] %v\n", err))
	}

	var connectionString string
	if connectionString, err = Configuration.ConnectionString(); err != nil {
		panic(err.Error())
	}

	if db, err = igor.Connect(connectionString); err != nil {
		panic(fmt.Sprintf("Got error when connect database: '%v'\n", err))
	}
	// A request waits for a connection when they are all in use, so a query must not start while
	// the rows of another one, or a transaction, are open: enough of them at once would wait for
	// each other forever. The tests run with one connection (ci/testdb.sh), where it hangs at once.
	db.DB().SetMaxOpenConns(Configuration.DbMaxConnections)
	db.DB().SetMaxIdleConns(Configuration.DbMaxConnections)
	db.DB().SetConnMaxIdleTime(5 * time.Minute)

	if Configuration.EnableQueryLog {
		Db().Log(log.New(os.Stdout, "query-logger: ", log.LUTC))
	}
}

// Db returns the *igor.Database
func Db() *igor.Database {
	return db
}
