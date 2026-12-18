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

package me

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/mail"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
)

// NotifyReport tells the administrators about a new report: a private message to
// Configuration.ReportsUser and an email to Configuration.ReportsEmail, each when configured.
// The report is stored already: a failure is only logged. A variable, for the tests.
var NotifyReport = func(r *nerdz.Report) {
	conf := nerdz.Configuration
	if conf.ReportsUser != "" {
		if err := nerdz.SendReportPm(r, conf.ReportsUser); err != nil {
			log.Errorf("report %d: private message to %s: %s", r.ID, conf.ReportsUser, err)
		}
	}
	if conf.ReportsEmail != "" && conf.SESFromAddress != "" {
		ses := &mail.SES{Region: conf.SESRegion, From: conf.SESFromAddress,
			AccessKeyID: conf.AWSAccessKeyID, SecretAccessKey: conf.AWSSecretAccessKey}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		body := r.Describe(r.ShowsContent()) + "\nThe report is in the reports table, id " +
			strconv.FormatUint(r.ID, 10) + ".\n"
		if err := ses.Send(ctx, conf.ReportsEmail, "[NERDZ] "+r.Subject(), body); err != nil {
			log.Errorf("report %d: email: %s", r.ID, err)
		}
	}
}

// NewReport handles the request and stores the report of the current user
func NewReport() echo.HandlerFunc {

	// swagger:route POST /me/reports me reports PostMeReports
	//
	// Reports content to the administrators: {"kind": "post" | "comment" | "user" | "project" | "pm",
	// "target": the hpid of the post, the hcid of the comment, the id of the user or project, the pmid
	// of the private message, "project": true for a post or comment in a project,
	// "reason": "child_safety" | "illegal" | "harassment" | "spam" | "other", "note": optional text}.
	// The content must be visible to the user; a private message must be one of the user's.
	//
	//	Consumes:
	//	- application/json
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: profile:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("profile:read", c) {
			return rest.InvalidScopeResponse("profile:read", c)
		}
		var req nerdz.NewReport
		if err := c.Bind(&req); err != nil {
			return fail(c, http.StatusBadRequest, "invalid report")
		}
		me := c.Get("me").(*nerdz.User)
		report, err := me.Report(req)
		switch {
		case errors.Is(err, nerdz.ErrReportNotFound):
			return fail(c, http.StatusNotFound, err.Error())
		case errors.Is(err, nerdz.ErrReportLimit):
			return fail(c, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, nerdz.ErrReportInvalid):
			return fail(c, http.StatusBadRequest, err.Error())
		case err != nil:
			log.Errorf("report: %s", err)
			return fail(c, http.StatusInternalServerError, "the report could not be stored")
		}
		go NotifyReport(report)
		return ok(c, report)
	}
}
