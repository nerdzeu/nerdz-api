package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// The posts of a project are listed whatever users exist
func TestProjectPostlistWithoutUserOfSameID(t *testing.T) {
	noFloodControl(t)
	id := insert(t, `INSERT INTO users(username, password, name, surname, email, birth_date, lang, board_lang)
		VALUES ('sameid', 'x', 'na', 'su', 'sameid@example.com', '1990-01-01', 'en', 'en') RETURNING counter`)
	execute(t, `INSERT INTO groups(counter, name, description, visible, open) VALUES ($1, 'sameid project', 'd', true, true)`, id)
	defer execute(t, `DELETE FROM groups WHERE counter = $1`, id)
	execute(t, `INSERT INTO groups_owners("from", "to") VALUES (12, $1)`, id)
	project, err := nerdz.NewProject(id)
	if err != nil {
		t.Fatal(err)
	}
	insert(t, `INSERT INTO groups_posts("from", "to", pid, message, lang) VALUES (12, $1, 0, 'here', 'en') RETURNING hpid`, id)
	if n := len(*project.Postlist(nerdz.PostlistOptions{N: 20})); n != 1 {
		t.Fatalf("before: %d posts", n)
	}
	execute(t, `DELETE FROM users WHERE counter = $1`, id) // an unrelated user leaves NERDZ
	if n := len(*project.Postlist(nerdz.PostlistOptions{N: 20})); n != 1 {
		t.Fatalf("user %d deleted: project %d lists %d posts, want 1", id, id, n)
	}
}
