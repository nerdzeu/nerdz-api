package router_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// newProject creates a visible project that no other test knows, until the test ends
func newProject(t *testing.T, name string, owner uint64, open bool) uint64 {
	t.Helper()
	id := sqlID(t, `INSERT INTO groups (name, description, visible, open) VALUES ($1, 'd', TRUE, $2) RETURNING counter`, name, open)
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM groups WHERE counter = $1`, id) })
	sqlExec(t, `INSERT INTO groups_owners ("from", "to") VALUES ($1, $2)`, owner, id)
	return id
}
