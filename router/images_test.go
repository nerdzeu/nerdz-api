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

package router_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func TestImageProxy(t *testing.T) {
	admin := setUP().AccessToken
	defer cleanUP()

	saved := *nerdz.Configuration
	t.Cleanup(func() { *nerdz.Configuration = saved })
	nerdz.Configuration.MediaURL = "https://i.nerdz.test"
	nerdz.Configuration.CamoURL = "https://media.nerdz.test/camo/"
	nerdz.Configuration.CamoKey = "k"

	const camo = "https://media.nerdz.test/camo/"
	ask := func(image string) string { return "/v1/images/proxy?url=" + url.QueryEscape(image) }
	for image, want := range map[string]string{
		// hash_hmac('sha1', $url, 'k').'/'.bin2hex($url), as Camo::url of the website
		"http://example.com/a.png?x=1&y=2": camo + "b909d2f91d5fe1d83a7d3134b5fb77256e3542cd/687474703a2f2f6578616d706c652e636f6d2f612e706e673f783d3126793d32",
		"https://città.it/a.png":           camo + "78d9e6eceae2780fa6c44b29bd2dca8d2b78db6e/68747470733a2f2f786e2d2d636974742d336e612e69742f612e706e67",
		// a host that only looks like a trusted one, or that hides behind one
		"https://i.imgur.com.evil.test/a.png":  camo + "c54f84f086655169bef2f13a9997f2e41bf526bb/68747470733a2f2f692e696d6775722e636f6d2e6576696c2e746573742f612e706e67",
		"https://i.imgur.com@evil.test/a.png":  camo + "b1a232d9a963b38d696abfc6ecb4cfc710e8cb86/68747470733a2f2f692e696d6775722e636f6d406576696c2e746573742f612e706e67",
		"http://i.imgur.com/a.png":             "https://i.imgur.com/a.png",
		"//i.imgur.com/a.png":                  "https://i.imgur.com/a.png",
		"https://pbs.twimg.com/media/a?b=c":    "https://pbs.twimg.com/media/a?b=c",
		"http://i.nerdz.test/aB3xK9q.webp":     "https://i.nerdz.test/aB3xK9q.webp",
		"http://www.nerdz.eu/static/image.png": "https://www.nerdz.eu/static/image.png",
	} {
		var got struct {
			URL string `json:"url"`
		}
		check(t, GETRequest(ask(image), admin), http.StatusOK, &got)
		if got.URL != want {
			t.Errorf("%s: got %s, want %s", image, got.URL, want)
		}
	}

	for _, image := range []string{"", "image.png", "ftp://example.com/a.png", "javascript:alert(1)", "http://"} {
		check(t, GETRequest(ask(image), admin), http.StatusBadRequest, nil)
	}
	if res := GETRequest(ask("http://example.com/a.png"), "nobody"); res.Code != http.StatusUnauthorized {
		t.Errorf("without a token: %d", res.Code)
	}

	// without the proxy only what needs none has an address
	nerdz.Configuration.CamoKey = ""
	check(t, GETRequest(ask("http://example.com/a.png"), admin), http.StatusServiceUnavailable, nil)
	check(t, GETRequest(ask("https://i.imgur.com/a.png"), admin), http.StatusOK, nil)
}
