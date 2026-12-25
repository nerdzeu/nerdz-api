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

package stream

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// PresenceProtocol, offered by a client among the subprotocols, asks for the presence events:
// {"data": {"type": "presence", "online": [{"id": 1, "devices": ["mobile", "desktop"]}, ...]}}
// is the whole list of the users followed by the user that are online now. It is sent at the
// start and whenever it changes. The server never answers with it.
const PresenceProtocol = "nerdz.presence"

// MobileProtocol and DesktopProtocol, offered with OnlineProtocol, are the device the user is
// online with. The server never answers with them.
const (
	MobileProtocol  = "nerdz.mobile"
	DesktopProtocol = "nerdz.desktop"
)

// deviceOf returns the device the client says it is. The versions of the app that don't say it
// count as mobile: they are the clients without an Origin, that every browser sends.
func deviceOf(r *http.Request) nerdz.Device {
	switch {
	case offers(r, MobileProtocol):
		return nerdz.Mobile
	case offers(r, DesktopProtocol):
		return nerdz.Desktop
	case r.Header.Get("Origin") == "":
		return nerdz.Mobile
	}
	return nerdz.UnknownDevice
}

// presenceEvery is how often the users online are read: who comes online with the stream is
// noticed at once, the rest (the website polling, who goes offline or chooses to appear so) by then
var presenceEvery = 10 * time.Second

// onlineUsers and followedBy are the database of the presence
var (
	onlineUsers = nerdz.OnlineUsers
	followedBy  = func(user uint64) []uint64 {
		u := &nerdz.User{Counter: user}
		return u.NumericUserFollowing()
	}
)

type online = map[uint64][]nerdz.Device

// presence reads who is online, once for all the sessions, while there are sessions that want it
type presence struct {
	mu   sync.Mutex
	subs map[chan online]struct{}
	last online
	stop chan struct{}
}

var defaultPresence = &presence{subs: make(map[chan online]struct{})}

// subscribe returns a channel with the users online, now and whenever they change (only the
// last ones, for a slow receiver), and the function to call when done. The maps are shared: they
// must not be changed.
func (p *presence) subscribe() (<-chan online, func()) {
	ch := make(chan online, 1)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.subs) == 0 {
		p.last = nil // old: nobody was reading
		p.stop = make(chan struct{})
		go p.run(p.stop)
	}
	p.refresh()
	if p.last != nil {
		ch <- p.last
	}
	p.subs[ch] = struct{}{}

	return ch, sync.OnceFunc(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.subs, ch)
		if len(p.subs) == 0 {
			close(p.stop)
		}
	})
}

func (p *presence) run(stop <-chan struct{}) {
	tick := time.NewTicker(presenceEvery)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			p.mu.Lock()
			p.refresh()
			p.mu.Unlock()
		case <-stop:
			return
		}
	}
}

// refresh reads the users online and tells the subscribers when they changed. p.mu is held: a
// reading never overwrites a newer one.
func (p *presence) refresh() {
	now, err := onlineUsers()
	if err != nil {
		log.Errorf("stream: presence: %s", err)
		return
	}
	if p.last != nil && equal(p.last, now) {
		return
	}
	p.last = now
	for ch := range p.subs {
		select {
		case <-ch: // not received yet, and old
		default:
		}
		ch <- now
	}
}

func equal(a, b online) bool {
	if len(a) != len(b) {
		return false
	}
	for id, devices := range a {
		other, ok := b[id]
		if !ok || !slices.Equal(devices, other) {
			return false
		}
	}
	return true
}

// onlineUser is a user of a presence event
type onlineUser struct {
	ID      uint64         `json:"id"`
	Devices []nerdz.Device `json:"devices"`
}

// presenceMessage is the presence event with the users of following that are online
func presenceMessage(following []uint64, now online) string {
	users := []onlineUser{}
	for _, id := range slices.Sorted(slices.Values(following)) {
		if devices, ok := now[id]; ok {
			users = append(users, onlineUser{id, devices})
		}
	}
	message, _ := json.Marshal(map[string]any{"data": map[string]any{"type": "presence", "online": users}})
	return string(message)
}
