package router_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest/me"
)

func TestReports(t *testing.T) {
	at := setUP()
	defer cleanUP()
	defer func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM reports`) }()

	notified := make(chan *nerdz.Report, 20)
	defer func(f func(*nerdz.Report)) { me.NotifyReport = f }(me.NotifyReport)
	me.NotifyReport = func(r *nerdz.Report) { notified <- r }
	next := func() *nerdz.Report {
		select {
		case r := <-notified:
			return r
		case <-time.After(5 * time.Second):
			t.Fatal("no notification")
			return nil
		}
	}

	for _, c := range []struct {
		body   string
		status int
	}{
		{`{"kind": "message", "target": 2, "reason": "spam"}`, http.StatusBadRequest},
		{`{"kind": "post", "target": 2, "reason": "boring"}`, http.StatusBadRequest},
		{`{"kind": "post", "reason": "spam"}`, http.StatusBadRequest},
		{`{"kind": "post", "target": 2, "reason": "spam", "note": "` + strings.Repeat("a", 2001) + `"}`, http.StatusBadRequest},
		{`{"kind": "post", "target": 999999, "reason": "spam"}`, http.StatusNotFound},
		// a private message between two other users
		{`{"kind": "pm", "target": 13, "reason": "harassment"}`, http.StatusNotFound},
	} {
		if res := POSTRequest("/v1/me/reports", at.AccessToken, c.body); res.Code != c.status {
			t.Errorf("%.80s: %d, want %d (%s)", c.body, res.Code, c.status, res.Body.String())
		}
	}

	for _, c := range []struct {
		body, url string
		author    uint64
	}{
		{`{"kind": "post", "target": 2, "reason": "child_safety", "note": "  see the image  "}`, "/admin.1", 1},
		{`{"kind": "comment", "target": 1, "reason": "spam"}`, "/admin.3", 1},
		{`{"kind": "post", "target": 1, "project": true, "reason": "illegal"}`, ":1", 1},
		{`{"kind": "user", "target": 4, "reason": "harassment"}`, "/Gaben.", 4},
		{`{"kind": "pm", "target": 2, "reason": "harassment"}`, "", 2},
	} {
		res := POSTRequest("/v1/me/reports", at.AccessToken, c.body)
		if res.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", c.body, res.Code, res.Body.String())
		}
		r := next()
		if r.ID == 0 || r.From != at.UserID || r.Author != c.author || !strings.HasSuffix(r.URL, c.url) || (c.url == "" && r.URL != "") {
			t.Errorf("%s: report %+v", c.body, r)
		}
	}

	var note, content string
	if err := nerdz.Db().DB().QueryRow(`SELECT note, content FROM reports WHERE kind = 'post' AND target = 2`).Scan(&note, &content); err != nil {
		t.Fatal(err)
	}
	if note != "see the image" || content == "" {
		t.Errorf("stored note %q, content %q", note, content)
	}

	// 10 reports an hour
	for range 5 {
		if res := POSTRequest("/v1/me/reports", at.AccessToken, `{"kind": "post", "target": 3, "reason": "spam"}`); res.Code != http.StatusOK {
			t.Fatalf("report: %d", res.Code)
		}
		next()
	}
	if res := POSTRequest("/v1/me/reports", at.AccessToken, `{"kind": "post", "target": 3, "reason": "spam"}`); res.Code != http.StatusTooManyRequests {
		t.Fatalf("11th report: %d, want 429", res.Code)
	}
}

func TestReportPm(t *testing.T) {
	defer func() { _, _ = nerdz.Db().DB().Exec(`DELETE FROM reports`) }()
	reporter, err := nerdz.NewUser(1)
	if err != nil {
		t.Fatal(err)
	}
	report, err := reporter.Report(nerdz.NewReport{Kind: nerdz.ReportPm, Target: 2, Reason: "harassment", Note: "insults"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // the flood limit of the pms
	if err = nerdz.SendReportPm(report, "Gaben"); err != nil {
		t.Fatal(err)
	}
	var message string
	if err = nerdz.Db().DB().QueryRow(`SELECT message FROM pms WHERE "from" = 1 AND "to" = 4 ORDER BY pmid DESC LIMIT 1`).Scan(&message); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Report #", "harassment", "Reported by: admin", "Author: PeppaPig", "insults", "Content at the time"} {
		if !strings.Contains(message, want) {
			t.Errorf("the pm lacks %q:\n%s", want, message)
		}
	}
	// the reporter is the administrator: no pm
	if err = nerdz.SendReportPm(report, "admin"); err != nil {
		t.Fatal(err)
	}

	// child safety: the content stays out of the notifications
	report.Reason = "child_safety"
	if strings.Contains(report.Describe(report.ShowsContent()), "Content at the time") {
		t.Error("child safety report with the content")
	}
}
