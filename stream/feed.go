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
	"sync"

	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

// FeedProtocol, offered by a client among the subprotocols, asks for the feed events. There is a
// new post in the home of the user ("post"), or one was edited ("post_edit") or deleted
// ("post_delete"); on a post the client watches there is a new comment, or a comment changed (the
// next comment of its author is appended to it) ("comment"), or was deleted ("comment_delete"):
//
//	{"data": {"type": "feed", "what": "comment", "kind": "user" | "project", "hpid": 1, "hcid": 2, "board": 3}}
//
// board is the user, or the project, that has the post on its board. They don't carry the message:
// the client asks for it as usual, with its own scopes, and ignores what it does not know. The client
// says which posts it watches, the ones whose comments are on screen, with a message that
// replaces the ones before: {"watch": [{"kind": "user" | "project", "hpid": 1}, ...]}. The server never
// answers with it.
const FeedProtocol = "nerdz.feed"

const (
	// maxWatched is how many posts a client can watch: the first ones it says
	maxWatched = 50
	// maxClientMessage is the longest message, in bytes, a client can send
	maxClientMessage = 8 << 10
)

// postReaders and commentReaders are the database of the feed
var (
	postReaders    = nerdz.PostReaders
	commentReaders = nerdz.CommentReaders
)

// follower is a connection that wants the feed events
type follower struct {
	user    uint64
	out     chan string
	watched map[nerdz.PostRef]struct{} // guarded by feed.mu
}

// feed tells the connections about the new messages their users can see
type feed struct {
	mu        sync.Mutex
	followers map[*follower]struct{}
	queue     chan hub.FeedEvent
}

func newFeed() *feed {
	return &feed{followers: make(map[*follower]struct{}), queue: make(chan hub.FeedEvent, 256)}
}

var defaultFeed = newFeed()

// Init connects the feed to the events of h
func Init(h *hub.Hub) {
	h.OnFeed(defaultFeed.push)
	go defaultFeed.run()
}

// push queues ev without waiting: when too many are waiting it is lost, and the clients, that
// look for new messages now and then, find it later
func (f *feed) push(ev hub.FeedEvent) {
	select {
	case f.queue <- ev:
	default:
	}
}

func (f *feed) run() {
	for ev := range f.queue {
		f.deliver(ev)
	}
}

// follow adds a connection of user. The function to call when done is returned too.
func (f *feed) follow(user uint64) (*follower, func()) {
	c := &follower{user: user, out: make(chan string, 16)}
	f.mu.Lock()
	f.followers[c] = struct{}{}
	f.mu.Unlock()
	return c, func() {
		f.mu.Lock()
		delete(f.followers, c)
		f.mu.Unlock()
	}
}

// receive handles a message of the client: the posts it watches. Any other is ignored.
func (f *feed) receive(c *follower, message string) {
	var m struct {
		Watch *[]nerdz.PostRef `json:"watch"`
	}
	if json.Unmarshal([]byte(message), &m) != nil || m.Watch == nil {
		return
	}
	watched := make(map[nerdz.PostRef]struct{})
	for _, post := range *m.Watch {
		if len(watched) == maxWatched {
			break
		}
		watched[post] = struct{}{}
	}
	f.mu.Lock()
	c.watched = watched
	f.mu.Unlock()
}

// interested returns the connections that want ev, by user
func (f *feed) interested(ev hub.FeedEvent) map[uint64][]*follower {
	ret := make(map[uint64][]*follower)
	post := nerdz.PostRef{Kind: ev.Kind, Hpid: ev.Hpid}
	f.mu.Lock()
	defer f.mu.Unlock()
	for c := range f.followers {
		if isComment(ev) {
			if _, ok := c.watched[post]; !ok {
				continue
			}
		}
		ret[c.user] = append(ret[c.user], c)
	}
	return ret
}

// deliver sends ev to the connections that want it and whose user can see the message: one query,
// however many they are. A slow one loses events instead of blocking the others.
func (f *feed) deliver(ev hub.FeedEvent) {
	interested := f.interested(ev)
	if len(interested) == 0 {
		return
	}
	users := make([]uint64, 0, len(interested))
	for user := range interested {
		users = append(users, user)
	}
	m := nerdz.FeedMessage{Kind: ev.Kind, Board: ev.Board, From: ev.From}
	var readers []uint64
	if isComment(ev) {
		readers = commentReaders(m, users)
	} else {
		readers = postReaders(m, users)
	}
	message := feedMessage(ev)
	for _, user := range readers {
		for _, c := range interested[user] {
			select {
			case c.out <- message:
			default:
			}
		}
	}
}

// isComment tells whether ev is about a comment: only who watches its post is told
func isComment(ev hub.FeedEvent) bool {
	return ev.What == hub.FeedComment || ev.What == hub.FeedCommentDelete
}

// feedMessage is what the clients get of ev: not the author, that is not for them to know when
// the message is gone
func feedMessage(ev hub.FeedEvent) string {
	ev.From = 0
	message, _ := json.Marshal(map[string]any{"data": struct {
		Type string `json:"type"`
		hub.FeedEvent
	}{"feed", ev}})
	return string(message)
}
