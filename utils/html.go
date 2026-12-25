package utils

import "strings"

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;")

// EscapeHTML escapes s as the website does, htmlspecialchars with ENT_QUOTES: html.EscapeString
// writes the quotes in another way, and the names saved by one were not found by the other.
func EscapeHTML(s string) string {
	return htmlEscaper.Replace(s)
}
