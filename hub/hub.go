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

// FeedChannel is the PostgreSQL channel of the new posts and comments (migrations 019 and 020)
const FeedChannel = "nerdz_feed"

// What a FeedEvent is about
const (
	FeedPost          = "post" // a new one
	FeedPostEdit      = "post_edit"
	FeedPostDelete    = "post_delete"
	FeedComment       = "comment" // a new one, or its text changed
	FeedCommentDelete = "comment_delete"
)

// FeedEvent says that a post or a comment is new, edited or deleted. It is for no user in particular: who
// receives it finds who can see the message.
type FeedEvent struct {
	What  string `json:"what"` // FeedPost, ...
	Kind  string `json:"kind"` // of the post: "user" or "project"
	Hpid  uint64 `json:"hpid"`
	Hcid  uint64 `json:"hcid,omitempty"` // the comment
	Board uint64 `json:"board"`          // the user, or the project, whose board has the post
	From  uint64 `json:"from,omitempty"` // the author of the post, or of the comment
}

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
	feed     []func(FeedEvent)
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
	for _, channel := range []string{Channel, FeedChannel} {
		if err := listener.Listen(channel); err != nil {
			return err
		}
	}
	go func() {
		for {
			select {
			case n := <-listener.Notify:
				if n == nil { // reconnected: events in between are lost, clients refresh their counters
					continue
				}
				h.receive(n)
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

// receive publishes what the database notified
func (h *Hub) receive(n *pq.Notification) {
	var err error
	if n.Channel == FeedChannel {
		var ev FeedEvent
		if err = json.Unmarshal([]byte(n.Extra), &ev); err == nil {
			h.PublishFeed(ev)
		}
	} else {
		var ev Event
		if err = json.Unmarshal([]byte(n.Extra), &ev); err == nil {
			h.Publish(&ev)
		}
	}
	if err != nil {
		log.Errorf("hub: invalid payload %q: %s", n.Extra, err)
	}
}

// PublishFeed delivers ev to the functions registered with OnFeed
func (h *Hub) PublishFeed(ev FeedEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, f := range h.feed {
		f(ev)
	}
}

// OnFeed registers f, called for every feed event, in order: it must not block
func (h *Hub) OnFeed(f func(FeedEvent)) {
	h.mu.Lock()
	h.feed = append(h.feed, f)
	h.mu.Unlock()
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
