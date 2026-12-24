package utils_test

import (
	"strings"
	"testing"

	"github.com/nerdzeu/nerdz-api/utils"
)

func TestPreview(t *testing.T) {
	cases := map[string]string{
		"hello **world** & <you>": "hello world & <you>",
		"[commentquote=[user]a[/user]]\n[commentquote=x]\nin\n[/commentquote]\nout\n[/commentquote]\nmine": "mine",
		"see\n[spoiler]\nsecret\n[/spoiler]\n> old\n\nthis":                                                "see this",
		"![alt](http://x/y.png) pic [link](http://e.eu) <https://a.eu>":                                    "alt pic link https://a.eu",
		"look [](www.piedini.net)":                                "look www.piedini.net",
		"```go\nx := 1\n```\n\n  spaced":                          "x := 1 spaced",
		"# Title\n- one\n1. two\n***\n| a | b |\n|---|---|":       "Title one two a b",
		"[user]bob[/user] <small>small</small> *i* _u_ ~~s~~ `c`": "bob small i u s c",
		"nice :party_cat: _yes_ :a_b":                             "nice :party_cat: yes :ab",
		`\*not\* \_this\_`:                                        "*not* _this_",
		// cut inside a quote or a spoiler: the rest is hidden, not its header or its text
		"[commentquote=[user]strcmp[/user] <small>[→ c1](/a.1#c1)</small>]\nse serve":                           "",
		"reply\n[commentquote=[user]a[/user]]\nx\n[/commentquote]\nmine\n[commentquote=[user]b[/user] <small>→": "reply mine",
		"look\n[spoiler]\nthe killer is": "look",
	}
	for in, want := range cases {
		if got := utils.Preview(in); got != want {
			t.Errorf("Preview(%q) = %q, want %q", in, got, want)
		}
	}
	long := utils.Preview(strings.Repeat("è", 300))
	if r := []rune(long); len(r) != utils.PreviewLength || r[len(r)-1] != '…' {
		t.Errorf("long preview: %d runes, %q", len(r), string(r[len(r)-3:]))
	}
}
