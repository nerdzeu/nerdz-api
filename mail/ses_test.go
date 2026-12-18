package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The expected signature comes from botocore (SigV4Auth, service "ses") for the same request
func TestSignMatchesBotocore(t *testing.T) {
	s := &SES{Region: "eu-central-1", AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	body := []byte(`{"hello":"world"}`)
	req, err := http.NewRequest(http.MethodPost, "https://email.eu-central-1.amazonaws.com/v2/email/outbound-emails", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	s.sign(req, body, time.Date(2026, 12, 18, 10, 11, 12, 0, time.UTC))

	want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20261218/eu-central-1/ses/aws4_request, " +
		"SignedHeaders=content-type;host;x-amz-content-sha256;x-amz-date, " +
		"Signature=18a9ebee745b45ed3b4b0bc0c8d1891e57d2265da626f5489324158731b62c30"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization\n got %s\nwant %s", got, want)
	}
	if got := req.Header.Get("X-Amz-Date"); got != "20261218T101112Z" {
		t.Fatalf("X-Amz-Date %s", got)
	}
}

func TestSend(t *testing.T) {
	var got sendEmail
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/email/outbound-emails" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"MessageId":"1"}`))
	}))
	defer srv.Close()

	s := &SES{Region: "eu-central-1", From: "NERDZ <noreply@example.org>", AccessKeyID: "AKID", SecretAccessKey: "secret",
		Endpoint: srv.URL, Client: srv.Client()}
	if err := s.Send(context.Background(), "admin@example.org", "Report #1", "body è"); err != nil {
		t.Fatal(err)
	}
	if got.FromEmailAddress != s.From || len(got.Destination.ToAddresses) != 1 || got.Destination.ToAddresses[0] != "admin@example.org" ||
		got.Content.Simple.Subject.Data != "Report #1" || got.Content.Simple.Body.Text.Data != "body è" {
		t.Fatalf("sent %+v", got)
	}
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKID/") || !strings.Contains(auth, "/eu-central-1/ses/aws4_request") {
		t.Fatalf("Authorization %s", auth)
	}
}

func TestSendErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Email address is not verified."}`, http.StatusBadRequest)
	}))
	defer srv.Close()
	s := &SES{Region: "eu-central-1", From: "a@example.org", AccessKeyID: "AKID", SecretAccessKey: "secret", Endpoint: srv.URL}
	if err := s.Send(context.Background(), "b@example.org", "s", "b"); err == nil || !strings.Contains(err.Error(), "not verified") {
		t.Fatalf("error %v", err)
	}
	if err := (&SES{}).Send(context.Background(), "b@example.org", "s", "b"); err == nil {
		t.Fatal("an unconfigured SES sent")
	}
}
