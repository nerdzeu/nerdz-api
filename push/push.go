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

// Package push sends the notifications of the hub to the registered devices
// through Firebase Cloud Messaging (HTTP v1 API), that delivers to Android and iOS.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/hub"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/utils"
	"golang.org/x/oauth2/google"
)

const scope = "https://www.googleapis.com/auth/firebase.messaging"

// Sender sends messages to FCM
type Sender struct {
	client    *http.Client
	projectID string
	endpoint  string
}

// NewSender creates a Sender from the Firebase service account JSON file
func NewSender(serviceAccountFile string) (*Sender, error) {
	data, err := os.ReadFile(serviceAccountFile)
	if err != nil {
		return nil, err
	}
	var account struct {
		ProjectID string `json:"project_id"`
	}
	if err = json.Unmarshal(data, &account); err != nil || account.ProjectID == "" {
		return nil, fmt.Errorf("invalid service account file %s", serviceAccountFile)
	}
	conf, err := google.JWTConfigFromJSON(data, scope)
	if err != nil {
		return nil, err
	}
	return &Sender{
		client:    conf.Client(context.Background()),
		projectID: account.ProjectID,
		endpoint:  "https://fcm.googleapis.com/v1/projects/" + account.ProjectID + "/messages:send",
	}, nil
}

// Start sends every event of h to the devices of its recipient
func (s *Sender) Start(h *hub.Hub) {
	h.OnEvent(s.handle)
}

func (s *Sender) handle(ev *hub.Event) {
	var data map[string]string
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		log.Errorf("push: invalid event %s: %s", ev.Data, err)
		return
	}
	devices, err := nerdz.PushDevices(ev.To)
	if err != nil {
		log.Errorf("push: devices of %d: %s", ev.To, err)
		return
	}
	if len(devices) == 0 {
		return
	}
	title, body := Text(data)
	for _, d := range devices {
		if err := s.send(d.Token, title, body, data); err != nil {
			log.Errorf("push: %s", err)
		}
	}
}

// fcmMessage is the body of messages:send
type fcmMessage struct {
	Message struct {
		Token        string            `json:"token"`
		Notification map[string]string `json:"notification"`
		Data         map[string]string `json:"data"`
		Android      map[string]any    `json:"android"`
		Apns         map[string]any    `json:"apns"`
	} `json:"message"`
}

func (s *Sender) send(token, title, body string, data map[string]string) error {
	var m fcmMessage
	m.Message.Token = token
	m.Message.Notification = map[string]string{"title": title, "body": body}
	m.Message.Data = data
	// notifications of the same kind on the same post replace each other
	tag := data["type"]
	if data["pid"] != "" {
		tag += ":" + data["profile"] + data["project"] + ":" + data["pid"]
	} else if data["type"] == "pm" {
		tag += ":" + data["username"]
	}
	m.Message.Android = map[string]any{
		"priority":     "high",
		"notification": map[string]any{"tag": tag, "channel_id": "nerdz"},
	}
	m.Message.Apns = map[string]any{
		"headers": map[string]string{"apns-collapse-id": tag},
		"payload": map[string]any{"aps": map[string]any{"sound": "default"}},
	}
	payload, err := json.Marshal(m)
	if err != nil {
		return err
	}
	resp, err := s.client.Post(s.endpoint, "application/json", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	// the token is no longer valid: the app was uninstalled or the token rotated
	if resp.StatusCode == http.StatusNotFound || strings.Contains(string(answer), "UNREGISTERED") {
		return nerdz.DeletePushDevice(token)
	}
	return fmt.Errorf("fcm answered %d: %s", resp.StatusCode, answer)
}

// Plain returns the preview of a NERDZ message, as the notification list shows it
func Plain(message string) string {
	return utils.Preview(message)
}

// or returns the preview of message, or fallback when there is no text to show
func or(message, fallback string) string {
	if p := Plain(message); p != "" {
		return p
	}
	return fallback
}

// Text returns title and body of the notification described by data
func Text(data map[string]string) (title, body string) {
	user := data["username"]
	switch data["type"] {
	case nerdz.NotificationUserComment:
		return user + " commented", or(data["message"], "New comment")
	case nerdz.NotificationProjectComment:
		return user + " commented in " + data["project"], or(data["message"], "New comment")
	case nerdz.NotificationUserPost:
		return user + " wrote on your profile", or(data["message"], user+" wrote on your profile")
	case nerdz.NotificationProjectPost:
		return "New post in " + data["project"], or(data["message"], user+" wrote in "+data["project"])
	case nerdz.NotificationFollower:
		return "New follower", user + " is following you"
	case nerdz.NotificationProjectFollow:
		return "New follower", user + " is following " + data["project"]
	case nerdz.NotificationProjectMember:
		return data["project"], "You are now a member of " + data["project"]
	case nerdz.NotificationProjectOwner:
		return data["project"], "You are now the owner of " + data["project"]
	case nerdz.NotificationUserMention, nerdz.NotificationProjectMention:
		return user + " mentioned you", or(data["message"], user+" mentioned you")
	case "pm":
		return user, or(data["message"], "New message")
	}
	return "NERDZ", "You have a new notification"
}

// Init starts the push notifications if a service account is configured
func Init(h *hub.Hub) {
	file := nerdz.Configuration.FCMServiceAccountFile
	if file == "" {
		log.Info("push notifications disabled: FCMServiceAccountFile not configured")
		return
	}
	sender, err := NewSender(file)
	if err != nil {
		log.Errorf("push notifications disabled: %s", err)
		return
	}
	sender.Start(h)
	log.Infof("push notifications enabled for the Firebase project %s", sender.projectID)
}
