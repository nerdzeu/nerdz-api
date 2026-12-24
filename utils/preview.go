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

package utils

import (
	"regexp"
	"strings"
)

// PreviewLength is the maximum length, in characters, of the preview of a message
const PreviewLength = 140

var (
	// spoilers must stay hidden: their tags are on lines of their own
	spoiler = regexp.MustCompile(`(?ims)^\[spoiler(?:=[^\n]*)?\][ \t]*$.*?^\[/spoiler\][ \t]*$`)
	// what is left of a quote or a spoiler that is not closed: the text of the push and live
	// notifications is cut, often inside the first quote
	unclosedBlock = regexp.MustCompile(`(?ims)^\[(?:commentquote=|spoiler(?:=[^\n]*)?\][ \t]*$).*`)
	// quotes repeat someone else
	quoteLine = regexp.MustCompile(`(?m)^ {0,3}>.*$`)
	fence     = regexp.MustCompile(`(?m)^ {0,3}(?:` + "```" + `|~~~)[^\n]*$`)
	image     = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	link      = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)
	autolink  = regexp.MustCompile(`<((?:https?://|mailto:)[^<>\s]*)>`)
	kept      = regexp.MustCompile(`(?i)\[/?(?:user|project)\]|\[wat\]|</?(?:small|big|u|b|i|del)>`)
	blockMark = regexp.MustCompile(`(?m)^ {0,3}(?:#{1,6}[ \t]+|[-+*][ \t]+|\d{1,9}[.)][ \t]+|(?:[-*_][ \t]*){3,}$|\|?(?:[ \t]*:?-+:?[ \t]*\|)+[ \t]*:?-*:?[ \t]*$)`)
	emphasis  = regexp.MustCompile("(?:\\*{1,3}|_{1,3}|~~|`+)")
	// an inline reaction, :party_cat:, stays as written
	reaction = regexp.MustCompile(`:[a-z0-9_]{2,32}:`)
	escaped  = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")
)

// Preview returns the text of a message, as stored (Markdown, as written), for a
// notification: plain text without markup, quotes, spoilers or embeds, of at most
// PreviewLength characters. A quote or a spoiler that is not closed hides the rest of the
// text: the message may be cut. The rules are the ones of the website (Notification::preview),
// but the result is not escaped.
func Preview(message string) string {
	text := dropCommentQuotes(strings.ReplaceAll(message, "\r\n", "\n"))
	text = spoiler.ReplaceAllString(text, " ")
	text = unclosedBlock.ReplaceAllString(text, " ")
	text = quoteLine.ReplaceAllString(text, " ")
	text = fence.ReplaceAllString(text, " ")
	text = image.ReplaceAllString(text, "$1")
	// a link without text shows where it goes
	text = link.ReplaceAllStringFunc(text, func(m string) string {
		parts := link.FindStringSubmatch(m)
		if strings.TrimSpace(parts[1]) == "" {
			return strings.TrimSpace(parts[2])
		}
		return parts[1]
	})
	text = autolink.ReplaceAllString(text, "$1")
	text = kept.ReplaceAllString(text, "")
	text = blockMark.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "|", " ")
	// the escaped characters stay: out of the way of the emphasis, as private use characters
	text = escaped.ReplaceAllStringFunc(text, func(s string) string { return string(rune(0xE000 + int(s[1]))) })
	text = reaction.ReplaceAllStringFunc(text, func(s string) string { return strings.ReplaceAll(s, "_", string(rune(0xE000+'_'))) })
	text = emphasis.ReplaceAllString(text, "")
	text = strings.Map(func(r rune) rune {
		if r >= 0xE000 && r < 0xE080 {
			return r - 0xE000
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > PreviewLength {
		text = strings.TrimRight(string(r[:PreviewLength-1]), " ") + "…"
	}
	return text
}

// dropCommentQuotes removes the quoted comments, innermost first: they are expanded on save.
func dropCommentQuotes(text string) string {
	const open, closing = "[commentquote=", "[/commentquote]"
	for i := 0; i < 10; i++ {
		lower := asciiLower(text)
		end := strings.Index(lower, closing)
		if end < 0 {
			break
		}
		start := strings.LastIndex(lower[:end], open)
		if start < 0 {
			break
		}
		text = text[:start] + " " + text[end+len(closing):]
	}
	return text
}

// asciiLower lowercases only ASCII letters, so that byte offsets stay the same
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
