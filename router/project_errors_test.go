package router_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// A refused write answers 400 with the reason, on a project as on a profile
func TestProjectErrorsAsUserErrors(t *testing.T) {
	owner, other := newUser(t, "ar_owner"), newUser(t, "ar_other")
	project := newProject(t, "ar closed", owner, false)
	ownerToken, otherToken := tokenFor(t, owner), tokenFor(t, other)

	var up, pp postData
	users, projects := fmt.Sprintf("/v1/users/%d/posts", owner), fmt.Sprintf("/v1/projects/%d/posts", project)
	check(t, POSTRequest(users, ownerToken, `{"message": "user post"}`), http.StatusOK, &up)
	check(t, POSTRequest(projects, ownerToken, `{"message": "project post"}`), http.StatusOK, &pp)
	userPost, projectPost := fmt.Sprintf("%s/%d", users, up.Pid), fmt.Sprintf("%s/%d", projects, pp.Pid)

	for _, c := range []struct{ what, method, user, project, token, body string }{
		{"new post, unsupported language", "POST", users, projects, ownerToken, `{"message": "x", "lang": "xx"}`},
		{"new post, empty", "POST", users, projects, ownerToken, `{"message": ""}`},
		{"new post, malformed body", "POST", users, projects, ownerToken, `{"message": `},
		{"edit another's post", "PUT", userPost, projectPost, otherToken, `{"message": "forged"}`},
		{"delete another's post", "DELETE", userPost, projectPost, otherToken, ``},
		{"new comment, empty", "POST", userPost + "/comments", projectPost + "/comments", ownerToken, `{"message": ""}`},
	} {
		for _, path := range []string{c.user, c.project} {
			t.Run(c.what+" "+strings.Split(path, "/")[2], func(t *testing.T) {
				res := POSTRequest(path, c.token, c.body)
				switch c.method {
				case "PUT":
					res = PUTRequest(path, c.token, c.body)
				case "DELETE":
					res = DELETERequest(path, c.token)
				}
				var r struct {
					HumanMessage string `json:"humanMessage"`
				}
				_ = json.Unmarshal(res.Body.Bytes(), &r)
				if res.Code != http.StatusBadRequest || r.HumanMessage == "" {
					t.Errorf("status %d, want 400 with a humanMessage: %s", res.Code, res.Body.String())
				}
			})
		}
	}
	// a closed project refuses who is not a member: the client must be told why
	res := POSTRequest(projects, otherToken, `{"message": "not a member"}`)
	wantStatus(t, "post in a closed project", res, http.StatusBadRequest)
}
