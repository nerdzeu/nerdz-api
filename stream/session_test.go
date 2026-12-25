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
	"sync"
	"testing"
	"time"

	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
)

func TestOffers(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Sec-WebSocket-Protocol", "nerdz, nerdz.online, access_token.abc")
	if !offers(r, OnlineProtocol) || !offers(r, Protocol) || offers(r, "nerdz.offline") {
		t.Error("offers: wrong answer for nerdz, nerdz.online, access_token.abc")
	}
	r.Header.Set("Sec-WebSocket-Protocol", "nerdz, access_token.nerdz.online")
	if offers(r, OnlineProtocol) {
		t.Error("offers: the token is not a subprotocol to look into")
	}
}

// fakes replaces the database of the session: the token is valid while valid is true; the
// users marked online are counted
type fakes struct {
	mu     sync.Mutex
	valid  bool
	online int
}

func (f *fakes) install(t *testing.T) {
	oldValid, oldOnline := tokenValid, markOnline
	tokenValid = func(string) bool { f.mu.Lock(); defer f.mu.Unlock(); return f.valid }
	markOnline = func(uint64, nerdz.Device) error { f.mu.Lock(); defer f.mu.Unlock(); f.online++; return nil }
	t.Cleanup(func() { tokenValid, markOnline = oldValid, oldOnline })
}

func (f *fakes) onlineCount() int { f.mu.Lock(); defer f.mu.Unlock(); return f.online }

// start runs a session on channels driven by the test; done is closed when run returns
func start(online bool) (s *session, sent chan string, events chan *hub.Event, closed chan struct{}, ping, check chan time.Time, done chan struct{}) {
	sent = make(chan string, 10)
	s = &session{user: 1, token: "t", online: online, send: func(m string) error { sent <- m; return nil }}
	events, closed = make(chan *hub.Event), make(chan struct{})
	ping, check = make(chan time.Time), make(chan time.Time)
	done = make(chan struct{})
	go func() { s.run(events, closed, ping, check); close(done) }()
	return
}

func returned(done chan struct{}) bool {
	select {
	case <-done:
		return true
	case <-time.After(time.Second):
		return false
	}
}

func TestSessionForwardsEventsAndPings(t *testing.T) {
	f := &fakes{valid: true}
	f.install(t)
	_, sent, events, closed, ping, check, done := start(false)
	events <- &hub.Event{To: 1, Data: json.RawMessage(`{"type":"pm"}`)}
	if m := <-sent; m != `{"data": {"type":"pm"}}` {
		t.Errorf("event sent as %s", m)
	}
	ping <- time.Now()
	if m := <-sent; m != `{"data": {"type": "ping"}}` {
		t.Errorf("ping sent as %s", m)
	}
	check <- time.Now()
	if f.onlineCount() != 0 {
		t.Error("a client that did not offer nerdz.online was marked online")
	}
	close(closed)
	if !returned(done) {
		t.Fatal("run did not return when the client went away")
	}
}

func TestSessionClosesWhenTheTokenIsNoLongerValid(t *testing.T) {
	f := &fakes{valid: true}
	f.install(t)
	_, _, _, _, _, check, done := start(true)
	check <- time.Now() // still valid: goes on
	f.mu.Lock()
	f.valid = false
	f.mu.Unlock()
	check <- time.Now()
	if !returned(done) {
		t.Fatal("run did not return when the token expired")
	}
	// online at the start and at the first check, not after the token expired
	if n := f.onlineCount(); n != 2 {
		t.Errorf("marked online %d times, want 2", n)
	}
}

func TestSessionReadEventsOnlyWhenAsked(t *testing.T) {
	f := &fakes{valid: true}
	f.install(t)
	read := &hub.Event{To: 1, Data: json.RawMessage(`{"type":"read","what":"pm"}`)}
	comment := &hub.Event{To: 1, Data: json.RawMessage(`{"type":"user_comment"}`)}

	// not asked: the read event is skipped, the next one arrives
	_, sent, events, closed, _, _, done := start(false)
	events <- read
	events <- comment
	if m := <-sent; m != `{"data": {"type":"user_comment"}}` {
		t.Errorf("without nerdz.read got %s first", m)
	}
	close(closed)
	returned(done)

	// asked: it arrives
	s := &session{user: 1, token: "t", read: true, send: func(m string) error { sent <- m; return nil }}
	events, closed, done = make(chan *hub.Event), make(chan struct{}), make(chan struct{})
	go func() { s.run(events, closed, nil, nil); close(done) }()
	events <- read
	if m := <-sent; m != `{"data": {"type":"read","what":"pm"}}` {
		t.Errorf("with nerdz.read got %s", m)
	}
	close(closed)
	if !returned(done) {
		t.Fatal("run did not return")
	}
}
