package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// What does not exist is 404, so that a client can forget it; an identifier that is not valid is 400
func TestMissingIsNotFound(t *testing.T) {
	a := newUser(t, "ar_missing")
	token := tokenFor(t, a)
	project := newProject(t, "ar missing", a, true)
	boards := []string{fmt.Sprintf("/v1/users/%d", a), fmt.Sprintf("/v1/projects/%d", project), "/v1/me"}
	for _, board := range boards {
		var post postData
		check(t, POSTRequest(board+"/posts", token, `{"message": "x"}`), http.StatusOK, &post)
		posts := fmt.Sprintf("%s/posts/%d", board, post.Pid)
		for path, status := range map[string]int{
			posts:                            http.StatusOK,
			posts + "/comments?n=20":         http.StatusOK,
			board + "/posts/999999":          http.StatusNotFound,
			board + "/posts/999999/comments": http.StatusNotFound,
			board + "/posts/0":               http.StatusBadRequest,
			board + "/posts/last":            http.StatusBadRequest,
			posts + "/comments/999999":       http.StatusNotFound,
			posts + "/comments/x":            http.StatusBadRequest,
		} {
			wantStatus(t, path, GETRequest(path, token), status)
		}
		// deleted: it no longer exists
		wantStatus(t, "delete "+posts, DELETERequest(posts, token), http.StatusOK)
		wantStatus(t, "deleted "+posts, GETRequest(posts+"/comments?n=20", token), http.StatusNotFound)
	}
	for path, status := range map[string]int{
		"/v1/users/999999":             http.StatusNotFound,
		"/v1/users/no_such_user":       http.StatusNotFound,
		"/v1/users/0":                  http.StatusBadRequest,
		"/v1/projects/999999":          http.StatusNotFound,
		"/v1/projects/no%20such%20one": http.StatusNotFound,
		"/v1/projects/0":               http.StatusBadRequest,
		fmt.Sprintf("/v1/me/pms/%d/999999", newUser(t, "ar_missing2")): http.StatusNotFound,
	} {
		wantStatus(t, path, GETRequest(path, token), status)
	}
}
