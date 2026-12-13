package utils_test

import (
	"strings"
	"testing"

	"github.com/nerdzeu/nerdz-api/utils"
)

func TestPreview(t *testing.T) {
	cases := map[string]string{
		"hello [b]world[/b] &amp; &lt;you&gt;":                                                  "hello world & <you>",
		"[commentquote=[user]a[/user]][commentquote=x]in[/commentquote]out[/commentquote] mine": "mine",
		"see [spoiler]secret[/spoiler] [quote=bob]old[/quote]this":                              "see this",
		"[img]http://x/y.png[/img]pic [url=http://e.eu]link[/url]":                              "pic link",
		"[code=go]x := 1[/code]\n\n  spaced":                                                    "x := 1 spaced",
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
