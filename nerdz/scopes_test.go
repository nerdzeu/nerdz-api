package nerdz_test

import (
	"slices"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func TestScopes(t *testing.T) {
	if got := nerdz.FullScopes("messages:read,write  profile:read bad a:b:c"); !slices.Equal(got, []string{"messages:read", "messages:write", "profile:read"}) {
		t.Errorf("FullScopes: %v", got)
	}
	for _, test := range []struct {
		granted, scope string
		want           bool
	}{
		{"profile:read", "profile:read", true},
		{"profile:read", "profile:write", false},
		{"profile_messages:read", "profile_messages:read", true},
		{"profile_messages:read", "profile_comments:read", true},
		{"profile_messages:read", "project_messages:read", false},
		{"profile_comments:read", "profile_comments:read", true},
		{"profile_comments:read", "profile_messages:read", false},
		{"messages:write", "project_comments:write", true},
		{"messages:write", "project_comments:read", false},
		{"project_messages:read", "messages:read", false},
		{"base:read", "project_comments:read", true},
		{"base:read", "pms:write", false},
		{"media:write", "media:read", true},
		{"media:read", "media:write", false},
		{"", "pms:read", false},
	} {
		if got := nerdz.Grants(nerdz.FullScopes(test.granted), test.scope); got != test.want {
			t.Errorf("%q grants %q: %t", test.granted, test.scope, got)
		}
	}
}
