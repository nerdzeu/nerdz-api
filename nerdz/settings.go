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
	"database/sql"
	"errors"
	"fmt"
	"html"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labstack/gommon/log"
	"github.com/lib/pq"
	"github.com/nerdzeu/nerdz-api/utils"
)

// Settings are the preferences of a user that the website changes in Preferences (profile,
// account, privacy, language), without the username, the email and the password: those stay
// on the website, that confirms them by email. The text is plain (not escaped for HTML).
//
// swagger:model
type Settings struct {
	Name      string `json:"name"`
	Surname   string `json:"surname"`
	BirthDate string `json:"birthDate"` // YYYY-MM-DD
	Timezone  string `json:"timezone"`
	// Lang is the language of the posts the user writes, BoardLang the one of the menus and the
	// texts of the website
	Lang      string `json:"lang"`
	BoardLang string `json:"boardLang"`
	// Private hides the profile from the visitors that are not logged in
	Private bool `json:"private"`
	// Closed lets only the whitelisted users write on the user's board
	Closed bool `json:"closed"`
	// Viewonline false shows the user offline
	Viewonline bool     `json:"viewonline"`
	Dateformat string   `json:"dateformat"`
	Biography  string   `json:"biography"`
	Quotes     string   `json:"quotes"` // one per line
	Interests  []string `json:"interests"`
	Website    string   `json:"website"`
	Github     string   `json:"github"`
	Skype      string   `json:"skype"`
	Jabber     string   `json:"jabber"`
	Telegram   string   `json:"telegram"`
	Facebook   string   `json:"facebook"`
	Twitter    string   `json:"twitter"`
	Steam      string   `json:"steam"`
	Userscript string   `json:"userscript"`
}

// SettingsUpdate is a change of the settings: the fields that are null don't change
type SettingsUpdate struct {
	Name       *string   `json:"name"`
	Surname    *string   `json:"surname"`
	BirthDate  *string   `json:"birthDate"`
	Timezone   *string   `json:"timezone"`
	Lang       *string   `json:"lang"`
	BoardLang  *string   `json:"boardLang"`
	Private    *bool     `json:"private"`
	Closed     *bool     `json:"closed"`
	Viewonline *bool     `json:"viewonline"`
	Dateformat *string   `json:"dateformat"`
	Biography  *string   `json:"biography"`
	Quotes     *string   `json:"quotes"`
	Interests  *[]string `json:"interests"`
	Website    *string   `json:"website"`
	Github     *string   `json:"github"`
	Skype      *string   `json:"skype"`
	Jabber     *string   `json:"jabber"`
	Telegram   *string   `json:"telegram"`
	Facebook   *string   `json:"facebook"`
	Twitter    *string   `json:"twitter"`
	Steam      *string   `json:"steam"`
	Userscript *string   `json:"userscript"`
}

// ErrInvalidSettings wraps the errors of the values a SettingsUpdate can't save
var ErrInvalidSettings = errors.New("invalid settings")

func invalid(format string, a ...interface{}) error {
	return fmt.Errorf("%w: %s", ErrInvalidSettings, fmt.Sprintf(format, a...))
}

// The limits of the website (MIN_LENGTH_NAME, MIN_LENGTH_SURNAME) and of the database columns
const (
	minNameLength  = 2
	maxNameBytes   = 60 // escaped
	maxLinkBytes   = 350
	maxScriptBytes = 128
	maxFormatBytes = 25
	maxSteamLength = 35
	maxInterest    = 90
	maxInterests   = 100
	defaultFormat  = "d/m/Y, H:i"
)

var (
	githubURL   = regexp.MustCompile(`(?i)^https?://(www\.)?github\.com/[a-z0-9-]+$`)
	facebookURL = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^https?://(([a-z]{2}\-[a-z]{2})|www)\.facebook\.com/people/[^/]+/([a-z0-9_\-]+)`),
		regexp.MustCompile(`(?i)^https?://(([a-z]{2}\-[a-z]{2})|www)\.facebook\.com/profile\.php\?id\=([0-9]+)`),
		regexp.MustCompile(`(?i)^https?://(([a-z]{2}\-[a-z]{2})|www)\.facebook\.com/([a-z0-9_\-\.]+)`),
	}
	twitterURL = regexp.MustCompile(`(?i)^https?://(www\.)?(twitter|x)\.com/([a-z0-9_]+)`)
)

// IsValidURL is true for an absolute http or https URL, as Utils::isValidURL of the website
func IsValidURL(value string) bool {
	if strings.HasPrefix(value, "//") {
		value = "http:" + value
	}
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		!strings.ContainsAny(value, " \t\r\n<>\"")
}

// the names of pg_timezone_names a user can choose: PHP, that the website uses, doesn't know the others
const timezoneCondition = `(name !~ '^(posix|Etc|SystemV)/' AND name ~ '^[A-Z][A-Za-z_]+/[A-Za-z0-9_/+-]+$' OR name = 'UTC')`

// Timezones returns the time zones a user can choose: the ones of PostgreSQL, without the
// aliases of the posix and Etc folders
func Timezones() []string {
	var zones []string
	rows, err := Db().DB().Query(`SELECT name FROM pg_timezone_names
		WHERE ` + timezoneCondition + ` ORDER BY name`)
	if err != nil {
		return zones
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var z string
		if rows.Scan(&z) == nil {
			zones = append(zones, z)
		}
	}
	if err := rows.Err(); err != nil {
		log.Errorf("Timezones: %s", err)
	}
	return zones
}

func isTimezone(zone string) bool {
	var ok bool
	_ = Db().DB().QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_timezone_names WHERE name = $1 AND `+timezoneCondition+`)`, zone).Scan(&ok)
	return ok
}

// Settings returns the settings of the user
func (user *User) Settings() (*Settings, error) {
	var s Settings
	var birth time.Time
	var quotes string
	err := Db().DB().QueryRow(`SELECT u.name, u.surname, u.birth_date, u.timezone, u.lang, u.board_lang,
		u.private, u.viewonline, p.closed, p.dateformat, p.biography, p.quotes, p.website, p.github,
		p.skype, p.jabber, p.telegram, p.facebook, p.twitter, p.steam, p.userscript
		FROM users u JOIN profiles p ON p.counter = u.counter WHERE u.counter = $1`, user.ID()).Scan(
		&s.Name, &s.Surname, &birth, &s.Timezone, &s.Lang, &s.BoardLang, &s.Private, &s.Viewonline,
		&s.Closed, &s.Dateformat, &s.Biography, &quotes, &s.Website, &s.Github, &s.Skype, &s.Jabber,
		&s.Telegram, &s.Facebook, &s.Twitter, &s.Steam, &s.Userscript)
	if err != nil {
		return nil, err
	}
	s.BirthDate = birth.Format("2006-01-02")
	s.Quotes = quotes
	// the biography is Markdown, stored as written; the other fields are stored escaped
	for _, field := range []*string{&s.Name, &s.Surname, &s.Dateformat, &s.Quotes,
		&s.Website, &s.Github, &s.Skype, &s.Jabber, &s.Telegram, &s.Facebook, &s.Twitter,
		&s.Steam, &s.Userscript} {
		*field = html.UnescapeString(*field)
	}
	s.Interests = []string{}
	for _, i := range user.Interests() {
		s.Interests = append(s.Interests, html.UnescapeString(i))
	}
	return &s, nil
}

// a column to update and its new value
type assignment struct {
	column string
	value  interface{}
}

func text(value *string) string {
	return utils.EscapeHTML(strings.TrimSpace(*value))
}

// validate checks the update and returns the columns of users and of profiles to change
func (s *SettingsUpdate) validate() (users, profiles []assignment, err error) {
	name := func(field string, value *string) error {
		if value == nil {
			return nil
		}
		v := strings.TrimSpace(*value)
		if utf8.RuneCountInString(v) < minNameLength {
			return invalid("%s: at least %d characters", field, minNameLength)
		}
		if !utf8.ValidString(v) || len(utils.EscapeHTML(v)) > maxNameBytes {
			return invalid("%s: too long", field)
		}
		users = append(users, assignment{field, utils.EscapeHTML(v)})
		return nil
	}
	if err = name("name", s.Name); err != nil {
		return
	}
	if err = name("surname", s.Surname); err != nil {
		return
	}
	if s.BirthDate != nil {
		birth, e := time.Parse("2006-01-02", strings.TrimSpace(*s.BirthDate))
		if e != nil || birth.Year() < 1900 || birth.After(time.Now()) {
			return nil, nil, invalid("birthDate: a past date, YYYY-MM-DD")
		}
		users = append(users, assignment{"birth_date", birth})
	}
	if s.Timezone != nil {
		if !isTimezone(*s.Timezone) {
			return nil, nil, invalid("timezone: unknown time zone %q", *s.Timezone)
		}
		users = append(users, assignment{"timezone", *s.Timezone})
	}
	for _, l := range []struct {
		column string
		value  *string
	}{{"lang", s.Lang}, {"board_lang", s.BoardLang}} {
		if l.value == nil {
			continue
		}
		if !utils.InSlice(*l.value, Configuration.Languages) {
			return nil, nil, invalid("%s: not supported language %q", l.column, *l.value)
		}
		users = append(users, assignment{l.column, *l.value})
	}
	if s.Private != nil {
		users = append(users, assignment{"private", *s.Private})
	}
	if s.Viewonline != nil {
		users = append(users, assignment{"viewonline", *s.Viewonline})
	}

	if s.Closed != nil {
		profiles = append(profiles, assignment{"closed", *s.Closed})
	}
	if s.Dateformat != nil {
		v := text(s.Dateformat)
		if v == "" {
			v = defaultFormat
		}
		if len(v) > maxFormatBytes {
			return nil, nil, invalid("dateformat: too long")
		}
		profiles = append(profiles, assignment{"dateformat", v})
	}
	if s.Biography != nil {
		// Markdown, stored as written
		if !utf8.ValidString(*s.Biography) {
			return nil, nil, invalid("biography: not valid")
		}
		profiles = append(profiles, assignment{"biography", strings.TrimSpace(*s.Biography)})
	}
	if s.Quotes != nil {
		profiles = append(profiles, assignment{"quotes", text(s.Quotes)})
	}

	// the contacts: each one is valid when empty
	contacts := []struct {
		column string
		value  *string
		valid  func(string) bool
		max    int
	}{
		{"website", s.Website, IsValidURL, maxLinkBytes},
		{"userscript", s.Userscript, IsValidURL, maxScriptBytes},
		{"github", s.Github, githubURL.MatchString, maxLinkBytes},
		{"jabber", s.Jabber, func(v string) bool {
			a, err := mail.ParseAddress(v)
			return err == nil && a.Address == v
		}, maxLinkBytes},
		{"facebook", s.Facebook, func(v string) bool {
			for _, r := range facebookURL {
				if r.MatchString(v) {
					return true
				}
			}
			return false
		}, maxLinkBytes},
		{"twitter", s.Twitter, twitterURL.MatchString, maxLinkBytes},
		{"steam", s.Steam, func(v string) bool { return utf8.RuneCountInString(v) <= maxSteamLength }, maxLinkBytes},
		{"skype", s.Skype, func(string) bool { return true }, maxLinkBytes},
		{"telegram", s.Telegram, func(string) bool { return true }, maxLinkBytes},
	}
	for _, c := range contacts {
		if c.value == nil {
			continue
		}
		v := strings.TrimSpace(*c.value)
		if v != "" && (!utf8.ValidString(v) || !c.valid(v)) {
			return nil, nil, invalid("%s: not valid", c.column)
		}
		v = utils.EscapeHTML(v)
		if len(v) > c.max {
			return nil, nil, invalid("%s: too long", c.column)
		}
		profiles = append(profiles, assignment{c.column, v})
	}
	return users, profiles, nil
}

// interests returns the escaped interests of the update, without duplicates (case insensitive)
func (s *SettingsUpdate) interests() ([]string, error) {
	var ret []string
	seen := map[string]bool{}
	for _, i := range *s.Interests {
		v := strings.TrimSpace(i)
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		if !utf8.ValidString(v) || len(utils.EscapeHTML(v)) > maxInterest {
			return nil, invalid("interests: %q is too long", v)
		}
		seen[strings.ToLower(v)] = true
		ret = append(ret, utils.EscapeHTML(v))
	}
	if len(ret) > maxInterests {
		return nil, invalid("interests: at most %d", maxInterests)
	}
	return ret, nil
}

func update(tx *sql.Tx, table string, id uint64, set []assignment) error {
	if len(set) == 0 {
		return nil
	}
	var columns []string
	args := []interface{}{id}
	for i, a := range set {
		columns = append(columns, fmt.Sprintf(`"%s" = $%d`, a.column, i+2))
		args = append(args, a.value)
	}
	_, err := tx.Exec(`UPDATE `+table+` SET `+strings.Join(columns, ", ")+` WHERE counter = $1`, args...)
	return err
}

// UpdateSettings saves the fields of the update that are not null, and returns the settings.
// The errors of invalid values wrap ErrInvalidSettings.
func (user *User) UpdateSettings(s *SettingsUpdate) (*Settings, error) {
	users, profiles, err := s.validate()
	if err != nil {
		return nil, err
	}
	var interests []string
	if s.Interests != nil {
		if interests, err = s.interests(); err != nil {
			return nil, err
		}
	}

	tx, err := Db().DB().Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = update(tx, "users", user.ID(), users); err != nil {
		return nil, err
	}
	if err = update(tx, "profiles", user.ID(), profiles); err != nil {
		return nil, err
	}
	if s.Interests != nil {
		// the interests that stay keep their time
		lower := make([]string, len(interests))
		for i, v := range interests {
			lower[i] = strings.ToLower(v)
		}
		if _, err = tx.Exec(`DELETE FROM interests WHERE "from" = $1 AND NOT (lower(value) = ANY($2))`,
			user.ID(), pq.Array(lower)); err != nil {
			return nil, err
		}
		for _, i := range interests {
			if _, err = tx.Exec(`INSERT INTO interests ("from", value) SELECT $1, $2::varchar
				WHERE NOT EXISTS (SELECT 1 FROM interests WHERE "from" = $1 AND lower(value) = lower($2))`,
				user.ID(), i); err != nil {
				return nil, err
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if u, e := NewUser(user.ID()); e == nil {
		*user = *u
	}
	return user.Settings()
}
