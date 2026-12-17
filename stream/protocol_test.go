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
	"reflect"
	"testing"

	"golang.org/x/net/websocket"
)

func TestChooseProtocol(t *testing.T) {
	for _, tc := range []struct {
		offered, want []string
	}{
		{nil, nil},
		{[]string{"nerdz", "access_token.abc"}, []string{"nerdz"}},
		{[]string{"access_token.abc", "nerdz"}, []string{"nerdz"}},
		// never the token, never two subprotocols (the handshake would fail)
		{[]string{"access_token.abc"}, nil},
		{[]string{"chat", "superchat"}, nil},
	} {
		config := &websocket.Config{Protocol: tc.offered}
		if err := chooseProtocol(config, nil); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(config.Protocol, tc.want) {
			t.Errorf("chooseProtocol(%v) = %v, want %v", tc.offered, config.Protocol, tc.want)
		}
	}
}
