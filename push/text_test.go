package push

import "testing"

func TestTextOfReactionsAndVotes(t *testing.T) {
	for _, c := range []struct {
		data             map[string]string
		title, body, tag string
	}{
		{map[string]string{"type": "user_reaction", "username": "ada", "profile": "bob", "pid": "3", "message": "hi *all* :party_cat:"},
			"ada reacted to your post", "hi all :party_cat:", "user_reaction:bob:3"},
		{map[string]string{"type": "project_reaction", "username": "ada", "project": "nerdz", "pid": "3", "hcid": "9"},
			"ada reacted to your comment", "ada reacted to your comment", "project_reaction:nerdz:3:9"},
		{map[string]string{"type": "pm_reaction", "username": "ada", "pmid": "7", "message": "hi"},
			"ada reacted to your message", "hi", "pm_reaction:ada"},
		{map[string]string{"type": "user_votes", "profile": "bob", "pid": "3", "hcid": "9", "votes": "15", "message": "hi"},
			"Your comment received 15 votes", "hi", "user_votes:bob:3:9"},
	} {
		if title, body := Text(c.data); title != c.title || body != c.body {
			t.Errorf("Text(%v) = %q, %q", c.data, title, body)
		}
		if got := tag(c.data); got != c.tag {
			t.Errorf("tag(%v) = %q, want %q", c.data, got, c.tag)
		}
	}
}
