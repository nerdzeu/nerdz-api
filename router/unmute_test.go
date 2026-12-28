package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// Who is muted in a post can be unmuted also after they blacklist me
func TestUnmuteWhoBlacklistedMe(t *testing.T) {
	me, other := newUser(t, "unmute_me"), newUser(t, "unmute_other")
	token := tokenFor(t, me)
	project := newProject(t, "unmute project", me, true)
	paths := []string{}
	for _, board := range []string{"/v1/me/posts", fmt.Sprintf("/v1/projects/%d/posts", project)} {
		var post postData
		check(t, POSTRequest(board, token, `{"message": "x"}`), http.StatusOK, &post)
		path := fmt.Sprintf("%s/%d/locks/%d", board, post.Pid, other)
		wantStatus(t, "mute "+path, POSTRequest(path, token, ""), http.StatusOK)
		paths = append(paths, path)
	}
	sqlExec(t, `INSERT INTO blacklist ("from", "to", motivation) VALUES ($1, $2, '')`, other, me)
	for _, path := range paths {
		wantStatus(t, "unmute "+path, DELETERequest(path, token), http.StatusOK)
	}
}
