package nerdz_test

import (
	"fmt"
	"testing"
)

// The projects the user can't see don't take the place of the ones they can
func TestSearchProjectsHidden(t *testing.T) {
	for i := range 5 {
		newTestProject(t, 12, fmt.Sprintf("hiddensearch hidden %d", i), false)
	}
	newTestProject(t, 12, "hiddensearch visible", true)
	user := newTestUser(t, 11)
	if got := user.SearchProjects("hiddensearch", 5); len(got) != 1 {
		t.Fatalf("the visible project is not found: %d results", len(got))
	}
	// their owner finds them
	if got := newTestUser(t, 12).SearchProjects("hiddensearch", 10); len(got) != 6 {
		t.Fatalf("the owner finds %d projects, want 6", len(got))
	}
}
