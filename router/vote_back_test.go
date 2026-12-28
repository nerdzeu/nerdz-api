package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// Taking a vote back answers the vote of that message, not an empty one
func TestVoteBackResponse(t *testing.T) {
	a, b := newUser(t, "ar_vba"), newUser(t, "ar_vbb")
	token := tokenFor(t, a)
	project := newProject(t, "ar vote", a, true)
	pmid := sqlID(t, `INSERT INTO pms ("from", "to", message) VALUES ($1, $2, 'one') RETURNING pmid`, a, b)
	paths := []string{fmt.Sprintf("/v1/me/pms/%d/%d/votes", b, pmid)}
	for _, board := range []string{"/v1/me/posts", fmt.Sprintf("/v1/projects/%d/posts", project)} {
		var post postData
		check(t, POSTRequest(board, token, `{"message": "x"}`), http.StatusOK, &post)
		var comment struct{ Hcid uint64 }
		check(t, POSTRequest(fmt.Sprintf("%s/%d/comments", board, post.Pid), token, `{"message": "c"}`), http.StatusOK, &comment)
		paths = append(paths, fmt.Sprintf("%s/%d/votes", board, post.Pid), fmt.Sprintf("%s/%d/comments/%d/votes", board, post.Pid, comment.Hcid))
	}
	for _, path := range paths {
		var vote struct {
			Hpid, Hcid, Pmid uint64
		}
		check(t, POSTRequest(path, token, `{"vote": 1}`), http.StatusOK, nil)
		for i := range 2 { // the second time there is no vote to take back
			res := POSTRequest(path, token, `{"vote": 0}`)
			check(t, res, http.StatusOK, &vote)
			if vote.Hpid+vote.Hcid+vote.Pmid == 0 {
				t.Errorf("%s, %d: %s", path, i, res.Body)
			}
		}
	}
}
