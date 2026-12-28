package nerdz_test

import "testing"

// Who has the user in their blacklist doesn't take the place of the others in the search
func TestSearchUsersBlacklisted(t *testing.T) {
	user := newTestUser(t, 11)
	for _, id := range []uint64{12, 13} {
		other := newTestUser(t, id)
		if got := user.SearchUsers(other.Username, 1); len(got) != 1 || got[0].ID() != id {
			t.Fatalf("%s is not found before the blacklist", other.Username)
		}
	}
	first, second := newTestUser(t, 12), newTestUser(t, 13)
	execute(t, `UPDATE users SET name = 'Searchblacklist' WHERE counter IN (12, 13)`)
	defer func() {
		execute(t, `UPDATE users SET name = $1 WHERE counter = 12`, first.Name)
		execute(t, `UPDATE users SET name = $1 WHERE counter = 13`, second.Name)
	}()
	found := user.SearchUsers("Searchblacklist", 1)
	if len(found) != 1 {
		t.Fatalf("%d results, want 1", len(found))
	}
	// the one that came first leaves its place to the other
	execute(t, `INSERT INTO blacklist("from", "to", motivation) VALUES ($1, $2, 'x')`, found[0].ID(), user.ID())
	defer execute(t, `DELETE FROM blacklist WHERE "from" = $1 AND "to" = $2`, found[0].ID(), user.ID())
	after := user.SearchUsers("Searchblacklist", 1)
	if len(after) != 1 || after[0].ID() == found[0].ID() {
		t.Fatalf("the user who can be seen is not found: %d results", len(after))
	}
}
