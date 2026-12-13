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

// Package hub delivers the real time notifications produced by the database.
//
// The trigger_json_notification() trigger publishes every event on the
// nerdz_notifications channel as {"to": <user id>, "data": {...}}. The hub keeps a single
// LISTEN connection and fans the events out to the subscribers of each user (the websockets
// of /stream/me/notifications) and to the handlers registered with OnEvent (push notifications).
package hub

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/labstack/gommon/log"
	"github.com/lib/pq"
)

// Channel is the PostgreSQL channel the notification trigger publishes on
const Channel = "nerdz_notifications"

// Event is a notification for a user
type Event struct {
	To   uint64          `json:"to"`
	Data json.RawMessage `json:"data"`
}

// Payload returns the message sent to the websocket clients: {"data": {...}}
func (e *Event) Payload() string {
	return `{"data": ` + string(e.Data) + `}`
}

// Hub fans out the events
type Hub struct {
	mu       sync.RWMutex
	subs     map[uint64]map[chan *Event]struct{}
	handlers []func(*Event)
}

var defaultHub = &Hub{subs: make(map[uint64]map[chan *Event]struct{})}

// Default returns the process wide hub
func Default() *Hub {
	return defaultHub
}

// Start listens on the database channel until the process ends, reconnecting when needed.
func (h *Hub) Start(connectionString string) error {
	listener := pq.NewListener(connectionString, time.Second, time.Minute, func(ev pq.ListenerEventType, err error) {
		if err != nil {
			log.Errorf("hub listener: %s", err)
		}
	})
	if err := listener.Listen(Channel); err != nil {
		return err
	}
	go func() {
		for {
			select {
			case n := <-listener.Notify:
				if n == nil { // reconnected: events in between are lost, clients refresh their counters
					continue
				}
				var ev Event
				if err := json.Unmarshal([]byte(n.Extra), &ev); err != nil {
					log.Errorf("hub: invalid payload %q: %s", n.Extra, err)
					continue
				}
				h.Publish(&ev)
			case <-time.After(90 * time.Second):
				go func() {
					if err := listener.Ping(); err != nil {
						log.Errorf("hub: ping: %s", err)
					}
				}()
			}
		}
	}()
	return nil
}

// Publish delivers ev to the subscribers of ev.To and to the event handlers.
// Slow subscribers lose events instead of blocking the others.
func (h *Hub) Publish(ev *Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[ev.To] {
		select {
		case ch <- ev:
		default:
		}
	}
	for _, f := range h.handlers {
		go f(ev)
	}
}

// Subscribe returns a channel with the events of user and the function to call when done
func (h *Hub) Subscribe(user uint64) (<-chan *Event, func()) {
	ch := make(chan *Event, 16)
	h.mu.Lock()
	if h.subs[user] == nil {
		h.subs[user] = make(map[chan *Event]struct{})
	}
	h.subs[user][ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs[user], ch)
			if len(h.subs[user]) == 0 {
				delete(h.subs, user)
			}
			h.mu.Unlock()
		})
	}
}

// OnEvent registers f, called (in its own goroutine) for every event
func (h *Hub) OnEvent(f func(*Event)) {
	h.mu.Lock()
	h.handlers = append(h.handlers, f)
	h.mu.Unlock()
}
