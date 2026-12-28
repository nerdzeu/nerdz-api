package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// newTestProject creates a project that no other test knows, until the test ends
func newTestProject(t *testing.T, owner uint64, name string, visible bool) *nerdz.Project {
	t.Helper()
	id := insert(t, `INSERT INTO groups(name, description, visible, open) VALUES ($1, 'd', $2, true) RETURNING counter`, name, visible)
	execute(t, `INSERT INTO groups_owners("from", "to") VALUES ($1, $2)`, owner, id)
	t.Cleanup(func() { execute(t, `DELETE FROM groups WHERE counter = $1`, id) })
	p, err := nerdz.NewProject(id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
