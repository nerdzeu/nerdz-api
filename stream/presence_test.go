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
	"errors"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func TestDeviceOf(t *testing.T) {
	for _, c := range []struct {
		protocols, origin string
		want              nerdz.Device
	}{
		{"nerdz, nerdz.online, nerdz.mobile", "https://mobile.nerdz.eu", nerdz.Mobile},
		{"nerdz, nerdz.online, nerdz.desktop", "https://www.nerdz.eu", nerdz.Desktop},
		{"nerdz, nerdz.online, nerdz.desktop", "", nerdz.Desktop},
		// a page opened before the website said the device, and an old version of the app
		{"nerdz, nerdz.online", "https://www.nerdz.eu", nerdz.UnknownDevice},
		{"nerdz, nerdz.online", "", nerdz.Mobile},
	} {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Sec-WebSocket-Protocol", c.protocols)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if got := deviceOf(r); got != c.want {
			t.Errorf("%q from %q is %q, want %q", c.protocols, c.origin, got, c.want)
		}
	}
}

// fakeUsers replaces the database of the presence
type fakeUsers struct {
	mu        sync.Mutex
	online    online
	following []uint64
	err       error
	reads     int
}

func (f *fakeUsers) set(change func()) { f.mu.Lock(); defer f.mu.Unlock(); change() }

func (f *fakeUsers) install(t *testing.T) {
	oldUsers, oldFollowed := onlineUsers, followedBy
	onlineUsers = func() (online, error) { f.mu.Lock(); defer f.mu.Unlock(); f.reads++; return f.online, f.err }
	followedBy = func(uint64) []uint64 { f.mu.Lock(); defer f.mu.Unlock(); return f.following }
	t.Cleanup(func() { onlineUsers, followedBy = oldUsers, oldFollowed })
}

func TestPresence(t *testing.T) {
	(&fakes{valid: true}).install(t)
	users := &fakeUsers{online: online{5: {nerdz.Mobile}, 9: {nerdz.Desktop}}, following: []uint64{7, 5}}
	users.install(t)

	synctest.Test(t, func(t *testing.T) {
		sent := make(chan string, 10)
		s := &session{user: 1, token: "t", presence: true, send: func(m string) error { sent <- m; return nil }}
		closed, check, done := make(chan struct{}), make(chan time.Time), make(chan struct{})
		go func() { s.run(nil, closed, nil, check); close(done) }()

		expect := func(when, want string) {
			t.Helper()
			synctest.Wait()
			select {
			case got := <-sent:
				if got != want {
					t.Errorf("%s: got %s, want %s", when, got, want)
				}
			default:
				if want != "" {
					t.Errorf("%s: nothing sent, want %s", when, want)
				}
			}
		}
		later := func() { time.Sleep(presenceEvery + time.Millisecond) }
		message := func(users string) string { return `{"data":{"online":[` + users + `],"type":"presence"}}` }

		expect("at the start", message(`{"id":5,"devices":["mobile"]}`))
		later()
		expect("nothing changed", "")
		users.set(func() { users.online = online{5: {nerdz.Mobile}} })
		later()
		expect("a user not followed changed", "")
		users.set(func() { users.online = online{5: {nerdz.Mobile, nerdz.Desktop}, 7: {}} })
		later()
		expect("a device, and a user on no known device", message(`{"id":5,"devices":["mobile","desktop"]},{"id":7,"devices":[]}`))
		users.set(func() { users.err = errors.New("down"); users.online = nil })
		later()
		expect("the database is down", "")
		users.set(func() { users.err = nil; users.online = online{} })
		later()
		expect("all offline", message(""))
		users.set(func() { users.online = online{9: {nerdz.Desktop}} })
		later()
		expect("not followed yet", "")
		users.set(func() { users.following = []uint64{9} })
		check <- time.Now()
		expect("followed", message(`{"id":9,"devices":["desktop"]}`))

		// nobody is connected: the database is not read any more
		close(closed)
		<-done
		synctest.Wait()
		reads := users.reads
		later()
		synctest.Wait()
		if users.reads != reads {
			t.Error("the users online are read with no session")
		}
	})
}
