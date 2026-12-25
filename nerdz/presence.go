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

package nerdz

import "github.com/labstack/gommon/log"

// Device is a kind of device a user is online with
type Device string

// The devices, as they are in users.last_<device> and in the JSON of the API
const (
	// Mobile is a phone or a tablet
	Mobile Device = "mobile"
	// Desktop is a computer
	Desktop Device = "desktop"
	// UnknownDevice is the one of a client that didn't say what it is: its user is online, on no device
	UnknownDevice Device = ""
)

// onlineFor is how long a user is online after the last time they were seen. The clients say they
// are there every minute: one of them can be late. The website has the same (User::ONLINE_SECONDS).
const onlineFor = `INTERVAL '2 minutes'`

// MarkOnline sets the user online now, on device
func MarkOnline(user uint64, device Device) error {
	set := `"last" = NOW()`
	switch device {
	case Mobile:
		set += `, last_mobile = NOW()`
	case Desktop:
		set += `, last_desktop = NOW()`
	}
	_, err := Db().DB().Exec(`UPDATE users SET `+set+` WHERE counter = $1`, user)
	return err
}

// OnlineUsers returns the users online now, each with its devices. The ones that chose to appear
// offline are not there.
func OnlineUsers() (map[uint64][]Device, error) {
	return onlineUsers(``)
}

// online tells whether the user is online, and on which devices
func (user *User) online() (bool, []Device) {
	users, err := onlineUsers(` AND counter = $1`, user.ID())
	if err != nil {
		log.Errorf("online %d: %s", user.ID(), err)
	}
	devices, ok := users[user.ID()]
	if !ok {
		devices = []Device{}
	}
	return ok, devices
}

func onlineUsers(where string, args ...any) (map[uint64][]Device, error) {
	rows, err := Db().DB().Query(`SELECT counter,
			last_mobile > NOW() - `+onlineFor+`, last_desktop > NOW() - `+onlineFor+`
		FROM users WHERE viewonline AND "last" > NOW() - `+onlineFor+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	users := make(map[uint64][]Device)
	for rows.Next() {
		var id uint64
		var mobile, desktop bool
		if err := rows.Scan(&id, &mobile, &desktop); err != nil {
			return nil, err
		}
		devices := []Device{}
		if mobile {
			devices = append(devices, Mobile)
		}
		if desktop {
			devices = append(devices, Desktop)
		}
		users[id] = devices
	}
	return users, rows.Err()
}
