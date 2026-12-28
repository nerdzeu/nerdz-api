package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// The owner removes a member that blacklisted them
func TestRemoveMemberWhoBlacklistedTheOwner(t *testing.T) {
	owner, member := newUser(t, "ar_mowner"), newUser(t, "ar_member")
	project := newProject(t, "ar members", owner, false)
	token := tokenFor(t, owner)
	path := fmt.Sprintf("/v1/projects/%d/members/%d", project, member)
	wantStatus(t, "add", POSTRequest(path, token, ""), http.StatusOK)
	wantStatus(t, "blacklist", POSTRequest(fmt.Sprintf("/v1/me/blacklist/%d", owner), tokenFor(t, member), `{"message": "x"}`), http.StatusOK)
	if n := sqlID(t, `SELECT count(*) FROM groups_members WHERE "to" = $1`, project); n != 1 {
		t.Fatalf("%d members", n)
	}
	wantStatus(t, "remove", DELETERequest(path, token), http.StatusOK)
	if n := sqlID(t, `SELECT count(*) FROM groups_members WHERE "to" = $1`, project); n != 0 {
		t.Error("still a member")
	}
}
