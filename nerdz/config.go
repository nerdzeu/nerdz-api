/*
Copyright (C) 2016-2020 Paolo Galeone <nessuno@nerdz.eu>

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
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Config represents the configuration file structure
type Config struct {
	DbUsername string
	DbPassword string // optional -> default:
	DbName     string
	DbHost     string // optional -> default: localhost
	DbPort     uint16 // optional -> default: 5432
	DbSSLMode  string // optional -> default: disable
	// DbMaxConnections is the most connections to the database: optional -> default: 20
	DbMaxConnections int
	NERDZPath        string
	NERDZHost        string
	Languages        []string
	Scopes           []string
	Templates        map[uint8]string
	EnableLog        bool   //optional: default: false. The requests
	EnableQueryLog   bool   //optional: default: false. Every query: only to debug, they are hundreds for a page
	Port             uint16 // API port, optional -> default: 7536
	Host             string
	Scheme           string
	// NERDZScheme is the scheme of the website (NERDZHost): optional -> default: https
	NERDZScheme string
	// FCMServiceAccountFile is the path of the Firebase service account JSON used to send
	// push notifications: optional -> push notifications disabled when empty
	FCMServiceAccountFile string
	// VAPIDKeyFile is the path of the PEM P-256 private key that signs the Web Push messages to
	// the UnifiedPush distributors: optional -> UnifiedPush notifications disabled when empty
	VAPIDKeyFile string
	// VAPIDSubject is the contact that the push services see (mailto: or https: URL):
	// optional -> default: the URL of the website
	VAPIDSubject string
	// ReportsUser is the username that receives the reports (POST /me/reports) as private
	// messages, sent by the reporter: optional -> no private message when empty
	ReportsUser string
	// ReportsEmail is the address that receives the reports by email, through SES:
	// optional -> no email when empty or when SES isn't configured
	ReportsEmail string
	// SESRegion, SESFromAddress, AWSAccessKeyID and AWSSecretAccessKey configure Amazon SES, that
	// sends the email (e.g. "eu-central-1", "NERDZ <noreply@nerdz.eu>"): optional
	SESRegion          string
	SESFromAddress     string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	// MediaURL is where the media host (nerdzeu/nerdz-media) serves the files, e.g.
	// https://i.nerdz.eu: optional -> GET /users/{id}/media is always empty, and the profile
	// pictures are the ones of Gravatar
	MediaURL string
	// CamoURL and CamoKey are the image proxy (nerdzeu/docker-camo) and the key that signs its
	// addresses, the CAMO_KEY of the website, e.g. https://media.nerdz.eu/camo: optional -> GET
	// /images/proxy answers only for the images that need no proxy
	CamoURL string
	CamoKey string
	// the hosts whose images are not proxied: data/trusted-hosts.json of the website
	trustedImageHosts []*regexp.Regexp
}

// Configuration represent the parsed configuration file
var Configuration *Config

var scopes = []string{
	"profile",
	"projects",
	"pms",
	"notifications",
	"messages",         // implies profile_messages and project_messages
	"profile_messages", // implies "profile_comments"
	"project_messages", // implies "project_comments"
	"followers",
	"following",
	"friends",
	"profile_comments",
	"project_comments",
	"media", // of the media host, nerdzeu/nerdz-media: it checks it (and base) itself
	"base",  // access to every scope above
}

// initConfiguration initialize the API parsing the configuration file
func initConfiguration(path string) error {
	log.Println("Parsing JSON config file " + path)

	contents, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	Configuration = new(Config)
	if err = json.Unmarshal(contents, Configuration); err != nil {
		return err
	}

	var dirs []fs.DirEntry
	if dirs, err = os.ReadDir(Configuration.NERDZPath + "/data/langs/"); err != nil || len(dirs) == 0 {
		return errors.New("Check your NERDZPath: " + Configuration.NERDZPath)
	}

	for _, language := range dirs {
		if language.Name() != "index.html" {
			Configuration.Languages = append(Configuration.Languages, language.Name())
		}
	}

	Configuration.Scopes = scopes

	if dirs, err = os.ReadDir(Configuration.NERDZPath + "/tpl/"); err != nil {
		return err
	}

	Configuration.Templates = make(map[uint8]string)
	for _, tpl := range dirs {
		if tpl.Name() != "index.html" {
			var tplNumber int
			if tplNumber, err = strconv.Atoi(tpl.Name()); err != nil {
				return err
			}

			var byteName []byte
			if byteName, err = os.ReadFile(Configuration.NERDZPath + "/tpl/" + tpl.Name() + "/NAME"); err != nil {
				return err
			}
			Configuration.Templates[uint8(tplNumber)] = string(byteName)
		}
	}

	// without the list every image is proxied
	if Configuration.trustedImageHosts, err = trustedHosts(Configuration.NERDZPath + trustedHostsFile); err != nil {
		log.Println("The trusted image hosts: " + err.Error())
	}

	if Configuration.DbMaxConnections <= 0 {
		Configuration.DbMaxConnections = 20
	}

	if Configuration.Port == 0 {
		Configuration.Port = 7536
	}

	if Configuration.NERDZHost == "" {
		return errors.New("NERDZHost is a required field")
	}

	if _, err = url.Parse(Configuration.NERDZHost); err != nil {
		return err
	}

	if Configuration.Host == "" {
		return errors.New("host is a required field")
	}

	if _, err = url.Parse(Configuration.Host); err != nil {
		return err
	}

	if !strings.HasPrefix(Configuration.Scheme, "http") {
		return errors.New("scheme should be http or https only. https is mandatory in production environment")
	}

	return nil
}

// APIURL returns the the API host:port URL
func (conf *Config) APIURL() *url.URL {
	host := Configuration.Host
	if Configuration.Port != 80 && Configuration.Port != 443 {
		host += ":" + strconv.Itoa(int(Configuration.Port))
	}
	return &url.URL{
		Scheme: Configuration.Scheme,
		Host:   host,
	}
}

// NERDZURL returns the NERDZ URL, with https protocol
func (conf *Config) NERDZURL() *url.URL {
	scheme := "https"
	if Configuration.NERDZScheme != "" {
		scheme = Configuration.NERDZScheme
	}
	return &url.URL{
		Scheme: scheme,
		Host:   Configuration.NERDZHost,
	}
}

// ConnectionString returns a valid connection string on success, Error otherwise
func (conf *Config) ConnectionString() (string, error) {
	if Configuration.DbUsername == "" {
		return "", errors.New("postgresql doesn't support empty username")
	}

	if Configuration.DbName == "" {
		return "", errors.New("empty dbname field")
	}

	var ret bytes.Buffer
	ret.WriteString("user=" + Configuration.DbUsername + " dbname=" + Configuration.DbName + " host=")

	if Configuration.DbHost == "" {
		ret.WriteString("localhost")
	} else {
		ret.WriteString(Configuration.DbHost)
	}

	if Configuration.DbPassword != "" {
		ret.WriteString(" password=" + Configuration.DbPassword)
	}

	ret.WriteString(" sslmode=")

	if Configuration.DbSSLMode == "" {
		ret.WriteString("disable")
	} else {
		ret.WriteString(Configuration.DbSSLMode)
	}

	ret.WriteString(" port=")

	if Configuration.DbPort == 0 {
		ret.WriteString("5432")
	} else {
		ret.WriteString(strconv.Itoa(int(Configuration.DbPort)))
	}

	return ret.String(), nil
}
