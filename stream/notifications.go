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

package stream

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/rest"
	"github.com/openshift/osin"
	"golang.org/x/net/websocket"
)

// Protocol is the websocket subprotocol of the stream. A browser, that can't set the
// Authorization header of a websocket, offers it together with its access token:
// new WebSocket(url, ["nerdz", "access_token." + token]). The server answers with Protocol only:
// a browser refuses the connection when the server picks none of the offered subprotocols.
const Protocol = "nerdz"

// chooseProtocol is the websocket handshake: it answers with Protocol when the client offers it,
// with no subprotocol otherwise, and never with the token. It does not check the Origin: the
// client is authenticated by its access token, not by a cookie the browser sends on its own.
func chooseProtocol(config *websocket.Config, _ *http.Request) error {
	offered := config.Protocol
	config.Protocol = nil
	for _, p := range offered {
		if p == Protocol {
			config.Protocol = []string{Protocol}
			break
		}
	}
	return nil
}

// swagger:route GET /stream/me/notifications stream me notifications GetStreamMeNotifications
//
// # Notifications is the route for the stream of notifications for the current user.
// This is a WEBSOCKET endpoint: every message is a JSON object {"data": {"type": ..., ...}}.
// The server sends a {"data": {"type": "ping"}} message every 30 seconds.
// The access token goes in the Authorization header, in the access_token parameter or, from a
// browser, as the subprotocol "access_token.<token>" offered together with "nerdz" (Protocol).
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: notifications:read
func Notifications() echo.HandlerFunc {
	return func(c echo.Context) error {
		accessData, ok := c.Get("accessData").(*osin.AccessData)
		if !ok || accessData == nil {
			return c.String(http.StatusInternalServerError, "Invalid authorization")
		}
		if !rest.IsGranted("notifications:read", c) {
			return rest.InvalidScopeResponse("notifications:read", c)
		}
		userID := accessData.UserData.(uint64)

		websocket.Server{Handshake: chooseProtocol, Handler: websocket.Handler(func(ws *websocket.Conn) {
			events, unsubscribe := hub.Default().Subscribe(userID)
			defer unsubscribe()

			// the client is not expected to send anything: a read error means it went away
			closed := make(chan struct{})
			go func() {
				var m string
				for websocket.Message.Receive(ws, &m) == nil {
				}
				close(closed)
			}()

			ping := time.NewTicker(30 * time.Second)
			defer ping.Stop()
			for {
				select {
				case ev := <-events:
					if websocket.Message.Send(ws, ev.Payload()) != nil {
						return
					}
				case <-ping.C:
					if websocket.Message.Send(ws, `{"data": {"type": "ping"}}`) != nil {
						return
					}
				case <-closed:
					return
				}
			}
		})}.ServeHTTP(c.Response(), c.Request())
		return nil
	}
}
