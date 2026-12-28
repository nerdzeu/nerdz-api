package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// Undoing twice is not an error
func TestUndoTwice(t *testing.T) {
	a, b := newUser(t, "ar_una"), newUser(t, "ar_unb")
	token := tokenFor(t, a)
	project := newProject(t, "ar undo", a, true)
	for _, board := range []string{"/v1/me/posts", fmt.Sprintf("/v1/projects/%d/posts", project)} {
		var post postData
		check(t, POSTRequest(board, token, `{"message": "x"}`), http.StatusOK, &post)
		path := fmt.Sprintf("%s/%d", board, post.Pid)
		for _, what := range []string{"/lurks", "/bookmarks", "/locks", fmt.Sprintf("/locks/%d", b)} {
			wantStatus(t, "do "+path+what, POSTRequest(path+what, token, ""), http.StatusOK)
			for i := range 2 {
				wantStatus(t, fmt.Sprintf("undo %d %s%s", i, path, what), DELETERequest(path+what, token), http.StatusOK)
			}
		}
	}
	for _, list := range []string{"/v1/me/whitelist/", "/v1/me/blacklist/"} {
		wantStatus(t, "add "+list, POSTRequest(fmt.Sprintf("%s%d", list, b), token, `{"message":"x"}`), http.StatusOK)
		for i := range 2 {
			wantStatus(t, fmt.Sprintf("remove %d %s", i, list), DELETERequest(fmt.Sprintf("%s%d", list, b), token), http.StatusOK)
		}
	}
}
