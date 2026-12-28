package router_test

import (
	"fmt"
	"net/http"
	"testing"
)

// Deleting a conversation that is already gone is not an error
func TestDeleteConversationTwice(t *testing.T) {
	a, b := newUser(t, "ar_dca"), newUser(t, "ar_dcb")
	token := tokenFor(t, a)
	path := fmt.Sprintf("/v1/me/pms/%d", b)
	wantStatus(t, "send", POSTRequest(path, token, `{"message": "x"}`), http.StatusOK)
	for i := range 2 {
		wantStatus(t, fmt.Sprintf("delete %d", i), DELETERequest(path, token), http.StatusOK)
	}
}
