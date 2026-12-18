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
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
	"github.com/openshift/osin"
	"golang.org/x/net/websocket"
)

// Protocol is the websocket subprotocol of the stream. A browser, that can't set the
// Authorization header of a websocket, offers it together with its access token:
// new WebSocket(url, ["nerdz", "access_token." + token]). The server answers with Protocol only:
// a browser refuses the connection when the server picks none of the offered subprotocols.
const Protocol = "nerdz"

// OnlineProtocol, offered by a client among the subprotocols, asks the stream to keep its user
// online (users.last) while it is connected: the website does, in place of polling. The server
// never answers with it. The other clients (the app) are not marked online by the stream.
const OnlineProtocol = "nerdz.online"

// ReadProtocol, offered by a client among the subprotocols, asks for the read events too
// ({"data": {"type": "read", "what": "notification" | "pm"}}, migration 006): the counters of
// the client follow what is read elsewhere. The clients that don't ask don't get them: the app
// versions that don't know them would show them as notifications. The server never answers with it.
const ReadProtocol = "nerdz.read"

// isRead tells whether ev is a read event
func isRead(ev *hub.Event) bool {
	var data struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(ev.Data, &data) == nil && data.Type == "read"
}

// Intervals of the stream: a ping keeps the connection alive through the proxies; a check
// closes it when its token is no longer valid (expired, or revoked at logout) and keeps the
// user online. The website shows a user online for 5 minutes after users.last.
var (
	pingEvery  = 30 * time.Second
	checkEvery = time.Minute
)

// tokenValid tells whether the access token still authorizes the stream
var tokenValid = func(token string) bool {
	_, err := (&nerdz.OAuth2Storage{}).LoadAccess(token)
	return err == nil
}

// markOnline sets the user online, like the online ping of the website
var markOnline = func(user uint64) error {
	_, err := nerdz.Db().DB().Exec(`UPDATE users SET "last" = NOW() WHERE counter = $1`, user)
	return err
}

// offers tells whether the client offered the subprotocol name
func offers(r *http.Request, name string) bool {
	for _, header := range r.Header.Values("Sec-WebSocket-Protocol") {
		for p := range strings.SplitSeq(header, ",") {
			if strings.TrimSpace(p) == name {
				return true
			}
		}
	}
	return false
}

// session is a connection of the stream
type session struct {
	user   uint64
	token  string
	online bool
	read   bool // the client wants the read events
	send   func(string) error
}

// run forwards the events until the client goes away (closed), a message can't be sent or
// the token is no longer valid.
func (s *session) run(events <-chan *hub.Event, closed <-chan struct{}, ping, check <-chan time.Time) {
	if s.online {
		s.markOnline()
	}
	for {
		select {
		case ev := <-events:
			if !s.read && isRead(ev) {
				continue
			}
			if s.send(ev.Payload()) != nil {
				return
			}
		case <-ping:
			if s.send(`{"data": {"type": "ping"}}`) != nil {
				return
			}
		case <-check:
			// the client reconnects, and gets a new token
			if !tokenValid(s.token) {
				return
			}
			if s.online {
				s.markOnline()
			}
		case <-closed:
			return
		}
	}
}

func (s *session) markOnline() {
	if err := markOnline(s.user); err != nil {
		log.Errorf("stream: online %d: %s", s.user, err)
	}
}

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
// The server sends a {"data": {"type": "ping"}} message every 30 seconds, and closes the
// connection when its access token expires or is revoked: the client reconnects with a new one.
// The access token goes in the Authorization header, in the access_token parameter or, from a
// browser, as the subprotocol "access_token.<token>" offered together with "nerdz" (Protocol).
// A client that offers "nerdz.online" (OnlineProtocol) too keeps its user online while connected;
// one that offers "nerdz.read" (ReadProtocol) gets the read events too.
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
		s := &session{
			user:   accessData.UserData.(uint64),
			token:  accessData.AccessToken,
			online: offers(c.Request(), OnlineProtocol),
			read:   offers(c.Request(), ReadProtocol),
		}

		websocket.Server{Handshake: chooseProtocol, Handler: websocket.Handler(func(ws *websocket.Conn) {
			events, unsubscribe := hub.Default().Subscribe(s.user)
			defer unsubscribe()

			// the client is not expected to send anything: a read error means it went away
			closed := make(chan struct{})
			go func() {
				var m string
				for websocket.Message.Receive(ws, &m) == nil {
				}
				close(closed)
			}()

			ping, check := time.NewTicker(pingEvery), time.NewTicker(checkEvery)
			defer ping.Stop()
			defer check.Stop()
			s.send = func(m string) error { return websocket.Message.Send(ws, m) }
			s.run(events, closed, ping.C, check.C)
		})}.ServeHTTP(c.Response(), c.Request())
		return nil
	}
}
