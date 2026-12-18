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
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The kinds of content a report can be about
const (
	ReportPost    = "post"
	ReportComment = "comment"
	ReportUser    = "user"
	ReportProject = "project"
	ReportPm      = "pm"
)

// ReportReasons are the reasons of a report, with their description for the administrators
var ReportReasons = map[string]string{
	"child_safety": "child safety",
	"illegal":      "illegal content",
	"harassment":   "harassment or hate",
	"spam":         "spam",
	"other":        "other",
}

const (
	// maxReportNote is the longest note, in characters
	maxReportNote = 2000
	// maxReports is how many reports a user can send in reportWindow
	maxReports   = 10
	reportWindow = time.Hour
)

// ErrReportNotFound is the error of a report about content that doesn't exist, or that the
// reporter can't see
var ErrReportNotFound = errors.New("the reported content doesn't exist")

// ErrReportInvalid is the error of a report with invalid fields
var ErrReportInvalid = errors.New("invalid report")

// ErrReportLimit is the error of a user that sent too many reports in a short time
var ErrReportLimit = errors.New("too many reports: try again later")

// NewReport is what a user reports: Kind and Target say what (the hpid of a post, the hcid of a
// comment, the id of a user or a project, the pmid of a private message), Project if the post or
// comment is in a project
type NewReport struct {
	Kind    string `json:"kind"`
	Target  uint64 `json:"target"`
	Project bool   `json:"project"`
	Reason  string `json:"reason"`
	Note    string `json:"note"`
}

// Report is a stored report
type Report struct {
	ID      uint64    `json:"id"`
	From    uint64    `json:"-"`
	Kind    string    `json:"kind"`
	Target  uint64    `json:"target"`
	Project bool      `json:"project"`
	Author  uint64    `json:"-"`
	Reason  string    `json:"reason"`
	Note    string    `json:"note"`
	Content string    `json:"-"`
	Time    time.Time `json:"time"`
	// URL is the address of the reported content on the website (empty for private messages)
	URL string `json:"-"`
}

// Validate checks the fields of the report and normalizes the note
func (r *NewReport) Validate() error {
	switch r.Kind {
	case ReportPost, ReportComment:
	case ReportUser, ReportProject, ReportPm:
		r.Project = false
	default:
		return errors.New("kind must be post, comment, user, project or pm")
	}
	if r.Target == 0 {
		return errors.New("target required")
	}
	if _, ok := ReportReasons[r.Reason]; !ok {
		return errors.New("reason must be child_safety, illegal, harassment, spam or other")
	}
	r.Note = strings.TrimSpace(r.Note)
	if !utf8.ValidString(r.Note) || utf8.RuneCountInString(r.Note) > maxReportNote {
		return fmt.Errorf("the note must be valid text of at most %d characters", maxReportNote)
	}
	return nil
}

// boardURL is the address of a board on the website: /user. or /project:
func boardURL(name string, project bool) string {
	sep := "."
	if project {
		sep = ":"
	}
	return Configuration.NERDZURL().String() + "/" + name + sep
}

// reported finds what r is about, if user can see it: its author, a copy of its text and its URL
func (user *User) reported(r *NewReport) (author uint64, content, url string, err error) {
	seesUserBoard := func(id uint64) (*User, bool) {
		board, e := NewUser(id)
		return board, e == nil && user.CanSee(board)
	}
	seesProject := func(id uint64) (*Project, bool) {
		board, e := NewProject(id)
		return board, e == nil && user.CanSee(board)
	}
	post := func(hpid uint64) (*Post, string, bool) {
		if r.Project {
			p, e := NewProjectPost(hpid)
			if e != nil {
				return nil, "", false
			}
			board, ok := seesProject(p.To)
			if !ok {
				return nil, "", false
			}
			return &p.Post, boardURL(board.Name, true) + strconv.FormatUint(p.Pid, 10), true
		}
		p, e := NewUserPost(hpid)
		if e != nil {
			return nil, "", false
		}
		board, ok := seesUserBoard(p.To)
		if !ok {
			return nil, "", false
		}
		return &p.Post, boardURL(board.Username, false) + strconv.FormatUint(p.Pid, 10), true
	}

	switch r.Kind {
	case ReportPost:
		if p, u, ok := post(r.Target); ok {
			return p.From, p.Message, u, nil
		}
	case ReportComment:
		var from, hpid uint64
		var message string
		if r.Project {
			c, e := NewProjectPostComment(r.Target)
			if e != nil {
				return 0, "", "", ErrReportNotFound
			}
			from, hpid, message = c.From, c.Hpid, c.Message
		} else {
			c, e := NewUserPostComment(r.Target)
			if e != nil {
				return 0, "", "", ErrReportNotFound
			}
			from, hpid, message = c.From, c.Hpid, c.Message
		}
		if _, u, ok := post(hpid); ok {
			return from, message, u, nil
		}
	case ReportUser:
		if board, ok := seesUserBoard(r.Target); ok {
			return board.Counter, board.Username + " (" + strings.TrimSpace(board.Name+" "+board.Surname) + ")",
				boardURL(board.Username, false), nil
		}
	case ReportProject:
		if board, ok := seesProject(r.Target); ok {
			return board.NumericOwner(), board.Name + "\n" + board.Description, boardURL(board.Name, true), nil
		}
	case ReportPm:
		if pm, e := NewPm(r.Target); e == nil && (pm.From == user.ID() || pm.To == user.ID()) {
			return pm.From, pm.Message, "", nil
		}
	}
	return 0, "", "", ErrReportNotFound
}

// Report stores the report of user about r, that the user must be able to see
func (user *User) Report(r NewReport) (*Report, error) {
	if err := r.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReportInvalid, err)
	}
	var recent int
	if err := Db().DB().QueryRow(`SELECT count(*) FROM reports WHERE "from" = $1 AND "time" > timezone('utc'::text, now()) - $2::interval`,
		user.ID(), strconv.Itoa(int(reportWindow.Seconds()))+" seconds").Scan(&recent); err != nil {
		return nil, err
	}
	if recent >= maxReports {
		return nil, ErrReportLimit
	}
	author, content, url, err := user.reported(&r)
	if err != nil {
		return nil, err
	}
	report := &Report{From: user.ID(), Kind: r.Kind, Target: r.Target, Project: r.Project, Author: author,
		Reason: r.Reason, Note: r.Note, Content: content, URL: url}
	if err = Db().DB().QueryRow(`INSERT INTO reports("from", kind, project, target, author, reason, note, content)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id, "time"`,
		report.From, report.Kind, report.Project, report.Target, report.Author, report.Reason, report.Note, report.Content,
	).Scan(&report.ID, &report.Time); err != nil {
		return nil, err
	}
	return report, nil
}

// Subject is a one-line description of the report
func (r *Report) Subject() string {
	what := r.Kind
	switch {
	case r.Kind == ReportPm:
		what = "private message"
	case r.Project && (r.Kind == ReportPost || r.Kind == ReportComment):
		what = "project " + r.Kind
	}
	return fmt.Sprintf("Report #%d: %s (%s)", r.ID, ReportReasons[r.Reason], what)
}

// ShowsContent says whether the notifications of the report may carry the copy of the reported
// text: never for child safety, where the text may link to abuse material (the copy stays in the
// database, as evidence).
func (r *Report) ShowsContent() bool {
	return r.Reason != "child_safety"
}

// Describe is the text of the report for the administrators: what, who, where. withContent adds
// the copy of the reported text.
func (r *Report) Describe(withContent bool) string {
	name := func(id uint64) string {
		if u, e := NewUser(id); e == nil {
			return u.Username
		}
		return "#" + strconv.FormatUint(id, 10)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", r.Subject())
	fmt.Fprintf(&b, "Reported by: %s\n", name(r.From))
	if r.Author != 0 {
		fmt.Fprintf(&b, "Author: %s\n", name(r.Author))
	}
	switch {
	case r.URL != "":
		fmt.Fprintf(&b, "Where: %s\n", r.URL)
	case r.Kind == ReportPm:
		fmt.Fprintf(&b, "Where: private message %d\n", r.Target)
	}
	if r.Kind == ReportComment {
		fmt.Fprintf(&b, "Comment: %d\n", r.Target)
	}
	if r.Note != "" {
		fmt.Fprintf(&b, "\nNote:\n%s\n", r.Note)
	}
	if withContent && r.Content != "" {
		fmt.Fprintf(&b, "\nContent at the time of the report:\n%s\n", r.Content)
	}
	return b.String()
}

// SendReportPm sends the report as a private message from its author to the user named to.
// Nothing is sent when the reporter is that user (one can't write to oneself).
func SendReportPm(r *Report, to string) error {
	admin, err := NewUserWhere(&User{Username: to})
	if err != nil {
		return err
	}
	if admin.ID() == r.From {
		return nil
	}
	reporter, err := NewUser(r.From)
	if err != nil {
		return err
	}
	// the content only for private messages, which the administrators can't read elsewhere
	text := r.Describe(r.Kind == ReportPm && r.ShowsContent()) + "\n(Sent by the report feature of NERDZ.)"
	return reporter.Add(&Pm{To: admin.ID(), Message: text, Lang: reporter.Lang})
}
