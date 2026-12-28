package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// Who follows a project that becomes invisible can still unfollow it
func TestUnfollowInvisibleProject(t *testing.T) {
	owner, follower := newUser(t, "ar_powner"), newUser(t, "ar_follower")
	project := newProject(t, "ar hidden", owner, true)
	token, ownerToken := tokenFor(t, follower), tokenFor(t, owner)
	path := fmt.Sprintf("/v1/me/following/projects/%d", project)
	wantStatus(t, "follow", POSTRequest(path, token, ""), http.StatusOK)
	wantStatus(t, "hide", PUTRequest(fmt.Sprintf("/v1/projects/%d", project), ownerToken, `{"visible": false}`), http.StatusOK)
	wantStatus(t, "unfollow", DELETERequest(path, token), http.StatusOK)
	if n := sqlID(t, `SELECT count(*) FROM groups_followers WHERE "from" = $1`, follower); n != 0 {
		t.Error("still a follower")
	}
}
