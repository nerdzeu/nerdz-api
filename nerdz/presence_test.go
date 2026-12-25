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

package nerdz_test

import (
	"slices"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func TestOnline(t *testing.T) {
	exec := func(query string) {
		t.Helper()
		if _, err := nerdz.Db().DB().Exec(query, me.ID()); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, online bool, devices ...nerdz.Device) {
		t.Helper()
		info := me.PersonalInfo()
		if info.IsOnline != online || info.Devices == nil || !slices.Equal(info.Devices, devices) {
			t.Errorf("%s: online %t on %v, want %t on %v", when, info.IsOnline, info.Devices, online, devices)
		}
		users, err := nerdz.OnlineUsers()
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := users[me.ID()]; ok != online || !slices.Equal(got, devices) {
			t.Errorf("%s: OnlineUsers has the user %t on %v", when, ok, got)
		}
	}
	mark := func(device nerdz.Device) {
		t.Helper()
		if err := nerdz.MarkOnline(me.ID(), device); err != nil {
			t.Fatal(err)
		}
	}

	exec(`UPDATE users SET viewonline = TRUE, "last" = NOW() - INTERVAL '121 seconds' WHERE counter = $1`)
	check("2 minutes later", false)
	mark(nerdz.UnknownDevice)
	check("on an unknown device", true)
	mark(nerdz.Mobile)
	check("on the phone", true, nerdz.Mobile)
	mark(nerdz.Desktop)
	check("on both", true, nerdz.Mobile, nerdz.Desktop)
	exec(`UPDATE users SET last_mobile = NOW() - INTERVAL '121 seconds' WHERE counter = $1`)
	check("the phone left", true, nerdz.Desktop)
	exec(`UPDATE users SET viewonline = FALSE WHERE counter = $1`)
	check("appearing offline", false)
	exec(`UPDATE users SET viewonline = TRUE WHERE counter = $1`)
}
