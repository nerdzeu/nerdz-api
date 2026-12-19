package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func TestIsValidURL(t *testing.T) {
	for url, valid := range map[string]bool{
		"https://nerdz.eu":             true,
		"http://nerdz.eu/path?q=1#x":   true,
		"//nerdz.eu/protocol-relative": true,
		"":                             false,
		"nerdz.eu":                     false,
		"javascript:alert(1)":          false,
		"ftp://nerdz.eu":               false,
		"https://":                     false,
		"https://nerdz.eu/a b":         false,
		`https://nerdz.eu/"onclick`:    false,
	} {
		if nerdz.IsValidURL(url) != valid {
			t.Errorf("IsValidURL(%q) = %v", url, !valid)
		}
	}
}
