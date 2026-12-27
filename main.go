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

package main

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/push"
	"github.com/nerdzeu/nerdz-api/router"
	"github.com/nerdzeu/nerdz-api/stream"
	"github.com/rs/cors"
)

func main() {
	// Real time notifications: websockets and push notifications
	connectionString, err := nerdz.Configuration.ConnectionString()
	if err != nil {
		log.Fatal(err)
	}
	if err = hub.Default().Start(connectionString); err != nil {
		log.Fatal(err)
	}
	push.Init(hub.Default())
	stream.Init(hub.Default())

	// Initialize routes
	r := router.Init(nerdz.Configuration.EnableLog)
	// Enable CORS globally
	r.Use(echo.WrapMiddleware(cors.New(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{http.MethodHead, http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
	}).Handler))
	// Recover from panics
	r.Use(middleware.Recover())
	// who opens connections and sends nothing does not keep them. No write timeout: the streams last
	r.Server.ReadHeaderTimeout = 10 * time.Second
	r.Server.IdleTimeout = 2 * time.Minute
	// Start the router
	if err := r.Start(":" + strconv.Itoa(int(nerdz.Configuration.Port))); err != nil {
		log.Fatal(err)
	}
}
