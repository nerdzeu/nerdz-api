/*
Copyright (C) 2016-2026 Paolo Galeone <nessuno@nerdz.eu>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <http://www.gnu.org/licenses/>.
*/

package nerdz

import (
	"fmt"
	"testing"
)

// The same cases as the website's (nerdz.eu QuoteTagsTest).
func TestReplaceQuotes(t *testing.T) {
	quote := func(hcid int64, project bool) string { return fmt.Sprintf("<%d %t>", hcid, project) }
	for message, want := range map[string]string{
		"[quote=1|u] a [QUOTE=2|P]":                          "<1 false> a <2 true>",
		"no tags\n\n\n\nhere ":                               "no tags\n\n\n\nhere ",
		"`[quote=1|u]`":                                      "`[quote=1|u]`",
		"``a ` [quote=1|u]`` [quote=2|u]":                    "``a ` [quote=1|u]`` <2 false>",
		"`two\nlines [quote=1|u]`":                           "`two\nlines [quote=1|u]`",
		"```\n[quote=1|u]\n```\n[quote=2|u]":                 "```\n[quote=1|u]\n```\n<2 false>",
		"~~~ php\nx\n\n[quote=1|p]\n~~~":                     "~~~ php\nx\n\n[quote=1|p]\n~~~",
		"```\nnever closed\n[quote=1|u]":                     "```\nnever closed\n[quote=1|u]",
		"> ```\n> [quote=1|u]\n> ```\n\n[quote=2|u]":         "> ```\n> [quote=1|u]\n> ```\n\n<2 false>",
		"- a\n\n  ```\n  [quote=1|u]\n  ```":                 "- a\n\n  ```\n  [quote=1|u]\n  ```",
		"a\n\n    [quote=1|u]\n\nb [quote=2|u]":              "a\n\n    [quote=1|u]\n\nb <2 false>",
		"a ` lone backtick [quote=1|u]":                      "a ` lone backtick <1 false>",
		"\\`[quote=1|u]\\`":                                  "\\`<1 false>\\`",
		"```[quote=1|u]\nx\n```":                             "```[quote=1|u]\nx\n```",
		"è `è [quote=1|u]` è [quote=2|u]":                    "è `è [quote=1|u]` è <2 false>",
		"[commentquote=x]\n`[quote=1|u]`\n[/commentquote]\n": "[commentquote=x]\n`[quote=1|u]`\n[/commentquote]\n",
	} {
		if got := replaceQuotes(message, quote); got != want {
			t.Errorf("%q:\n got %q\nwant %q", message, got, want)
		}
	}
}
