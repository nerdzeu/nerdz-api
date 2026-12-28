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
	"crypto/hmac"
	"crypto/sha1" // #nosec G505 -- the signature that camo checks is an HMAC-SHA1
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"golang.org/x/net/idna"
)

var (
	// ErrInvalidImageURL is returned for what is not an absolute http or https URL
	ErrInvalidImageURL = errors.New("not a valid image URL")
	// ErrNoImageProxy is returned when Configuration has no CamoURL or no CamoKey
	ErrNoImageProxy = errors.New("the image proxy is not configured")
)

// trustedHostsFile is the list, in the folder of the website, of the hosts whose images are not proxied
const trustedHostsFile = "/data/trusted-hosts.json"

var jsonComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// trustedHosts reads the hosts of trustedHostsFile: regular expressions written for PHP, "#...#i"
func trustedHosts(path string) ([]*regexp.Regexp, error) {
	contents, err := os.ReadFile(path) // #nosec G304 -- the path comes from the configuration
	if err != nil {
		return nil, err
	}
	var entries []struct {
		Regex string `json:"regex"`
	}
	if err = json.Unmarshal(jsonComment.ReplaceAll(contents, nil), &entries); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	hosts := make([]*regexp.Regexp, 0, len(entries))
	for _, entry := range entries {
		pattern, ok := strings.CutPrefix(entry.Regex, "#")
		if ok {
			pattern, ok = strings.CutSuffix(pattern, "#i")
		}
		if !ok {
			return nil, fmt.Errorf("%s: %q is not #...#i", path, entry.Regex)
		}
		host, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		hosts = append(hosts, host)
	}
	return hosts, nil
}

// ImageURL returns the address to load the image at raw from, as Utils::getValidImageURL of the
// website: its own for the images of NERDZ and of the trusted hosts, over https; for any other, the
// one of the proxy (camo), so that its host does not see who looks at it.
func (conf *Config) ImageURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	if !IsValidURL(raw) {
		return "", ErrInvalidImageURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", ErrInvalidImageURL
	}

	if scheme := conf.directImageScheme(u); scheme != "" {
		u.Scheme = scheme
		return u.String(), nil
	}
	if conf.CamoURL == "" || conf.CamoKey == "" {
		return "", ErrNoImageProxy
	}
	// the name of the host in ASCII, as a browser asks for it: the rest stays as it was written
	if ascii, err := idna.Lookup.ToASCII(u.Hostname()); err == nil && ascii != u.Hostname() {
		raw = strings.Replace(raw, u.Hostname(), ascii, 1)
	}
	mac := hmac.New(sha1.New, []byte(conf.CamoKey))
	_, _ = mac.Write([]byte(raw))
	return strings.TrimRight(conf.CamoURL, "/") + "/" + hex.EncodeToString(mac.Sum(nil)) + "/" + hex.EncodeToString([]byte(raw)), nil
}

// directImageScheme returns the scheme to load the image at u with from its own host, or nothing when
// it goes through the proxy
func (conf *Config) directImageScheme(u *url.URL) string {
	for _, own := range []string{conf.NERDZURL().String(), conf.MediaURL} {
		site, err := url.Parse(own)
		if err == nil && site.Host != "" && strings.EqualFold(site.Host, u.Host) {
			return site.Scheme
		}
	}
	// a user or a port is not what the list trusts
	if u.User != nil || u.Port() != "" {
		return ""
	}
	for _, host := range conf.trustedImageHosts {
		if host.MatchString(u.Hostname()) {
			return "https"
		}
	}
	return ""
}
