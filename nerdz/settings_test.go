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

func TestSettingsAcceptedByTheWebsite(t *testing.T) {
	for value, valid := range map[string]bool{"Europe/Rome": true, "UTC": true, "Etc/GMT+5": false, "EST": false, "posix/Europe/Rome": false} {
		_, err := newTestUser(t, 14).UpdateSettings(&nerdz.SettingsUpdate{Timezone: &value})
		if (err == nil) != valid {
			t.Errorf("time zone %q: %v", value, err)
		}
	}
	for value, valid := range map[string]bool{"https://github.com/some-user": true, "https://github.com/some/repo": false} {
		_, err := newTestUser(t, 14).UpdateSettings(&nerdz.SettingsUpdate{Github: &value})
		if (err == nil) != valid {
			t.Errorf("github %q: %v", value, err)
		}
	}
}
