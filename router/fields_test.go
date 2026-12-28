package router_test

import (
	"net/http"
	"testing"
)

// An empty name in fields is a field that does not exist: it must not panic
func TestFieldsEmptyName(t *testing.T) {
	user := newUser(t, "empty_field")
	token := tokenFor(t, user)
	check(t, POSTRequest("/v1/me/posts", token, `{"message": "x"}`), http.StatusOK, nil)
	for _, fields := range []string{"message,", ",", "message,,pid"} {
		wantStatus(t, "fields="+fields, GETRequest("/v1/me/posts?fields="+fields, token), http.StatusBadRequest)
	}
	wantStatus(t, "fields=message", GETRequest("/v1/me/posts?fields=message", token), http.StatusOK)
}
