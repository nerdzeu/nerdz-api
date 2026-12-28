package router_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// The url of a post can be opened as it is
func TestPostURL(t *testing.T) {
	a := newUser(t, "ar_url")
	token := tokenFor(t, a)
	project := newProject(t, "ar url", a, true)
	for _, board := range []string{"/v1/me/posts", fmt.Sprintf("/v1/projects/%d/posts", project)} {
		var post struct {
			URL  string `json:"url"`
			From struct {
				Board string `json:"board"`
			} `json:"from"`
		}
		check(t, POSTRequest(board, token, `{"message": "x"}`), http.StatusOK, &post)
		u, err := url.Parse(post.URL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			t.Errorf("%s: url %q is not absolute; board %q", board, post.URL, post.From.Board)
		}
	}
}
