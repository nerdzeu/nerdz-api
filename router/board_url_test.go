package router_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

// The address of the board of a user and of a project can be opened as it is
func TestBoardURL(t *testing.T) {
	a := newUser(t, "ar_board")
	token := tokenFor(t, a)
	project := newProject(t, "ar board", a, true)
	var post struct {
		From struct {
			Board string `json:"board"`
		} `json:"from"`
		To struct {
			Board string `json:"board"`
		} `json:"to"`
	}
	check(t, POSTRequest(fmt.Sprintf("/v1/projects/%d/posts", project), token, `{"message": "x"}`), http.StatusOK, &post)
	for board, path := range map[string]string{post.From.Board: "/ar_board.", post.To.Board: "/ar board:"} {
		u, err := url.Parse(board)
		if err != nil || u.Scheme == "" || u.Host == "" || u.Path != path {
			t.Errorf("board %q is not the absolute address of %s", board, path)
		}
	}
}
