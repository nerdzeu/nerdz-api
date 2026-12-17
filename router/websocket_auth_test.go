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

package router

import (
	"net/http"
	"testing"
)

func TestWebsocketToken(t *testing.T) {
	for header, want := range map[string]string{
		"":                            "",
		"nerdz":                       "",
		"nerdz, access_token.abc123":  "abc123",
		"access_token.abc123,nerdz":   "abc123",
		"  nerdz ,  access_token.x  ": "x",
		"nerdz, access_tokenabc":      "",
		"chat, superchat":             "",
		"access_token.":               "",
	} {
		r, _ := http.NewRequest(http.MethodGet, "/v1/stream/me/notifications", nil)
		if header != "" {
			r.Header.Set("Sec-WebSocket-Protocol", header)
		}
		if got := websocketToken(r); got != want {
			t.Errorf("websocketToken(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestRedactURI(t *testing.T) {
	for uri, want := range map[string]string{
		"/v1/me":                    "/v1/me",
		"/v1/me/posts?n=10&older=5": "/v1/me/posts?n=10&older=5",
		"/v1/stream/me/notifications?access_token=s3cr3t":   "/v1/stream/me/notifications?access_token=REDACTED",
		"/v1/oauth2/authorize?client_id=1&code=abc&state=x": "/v1/oauth2/authorize?client_id=1&code=REDACTED&state=x",
		"/v1/oauth2/token?refresh_token=r&client_secret=s":  "/v1/oauth2/token?client_secret=REDACTED&refresh_token=REDACTED",
		"/v1/x?access_token=%zz":                            "/v1/x?REDACTED",
	} {
		if got := redactURI(uri); got != want {
			t.Errorf("redactURI(%q) = %q, want %q", uri, got, want)
		}
	}
}
