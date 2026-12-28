package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// /me/pms/{other} accepts a username, and so do the routes below it
func TestPmByUsername(t *testing.T) {
	a, b := newUser(t, "ar_pma"), newUser(t, "ar_pmb")
	pmid := sqlID(t, `INSERT INTO pms ("from", "to", message) VALUES ($1, $2, 'one') RETURNING pmid`, a, b)
	token := tokenFor(t, a)
	wantStatus(t, "conversation", GETRequest("/v1/me/pms/ar_pmb", token), http.StatusOK)
	for _, sub := range []string{"", "/votes", "/reactions"} {
		wantStatus(t, "by id"+sub, GETRequest(fmt.Sprintf("/v1/me/pms/%d/%d%s", b, pmid, sub), token), http.StatusOK)
		wantStatus(t, "by name"+sub, GETRequest(fmt.Sprintf("/v1/me/pms/ar_pmb/%d%s", pmid, sub), token), http.StatusOK)
	}
}
