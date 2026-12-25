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

// Package push sends the notifications of the hub to the registered devices: through Firebase
// Cloud Messaging (HTTP v1 API), that delivers to Android and iOS, and through Web Push to the
// UnifiedPush distributors, for the builds without Firebase (F-Droid).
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
	"time"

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
	client := conf.Client(context.Background())
	client.Timeout = 30 * time.Second
	return &Sender{
		client:    client,
		projectID: account.ProjectID,
		endpoint:  "https://fcm.googleapis.com/v1/projects/" + account.ProjectID + "/messages:send",
	}, nil
}

// Dispatcher sends every event to the devices of its recipient, through the sender of their
// platform: a nil sender skips its devices
type Dispatcher struct {
	FCM     *Sender
	WebPush *WebPush
}

// Start sends every event of h to the devices of its recipient
func (p *Dispatcher) Start(h *hub.Hub) {
	h.OnEvent(p.handle)
}

func (p *Dispatcher) handle(ev *hub.Event) {
	var data map[string]string
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		log.Errorf("push: invalid event %s: %s", ev.Data, err)
		return
	}
	// a read event (migration 006) updates the counters of the open clients: nothing to show
	if data["type"] == "read" {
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
		switch {
		case nerdz.IsWebPush(d.Platform) && p.WebPush != nil:
			err = p.WebPush.send(d, title, body, data)
		case !nerdz.IsWebPush(d.Platform) && p.FCM != nil:
			err = p.FCM.send(d.Token, title, body, data)
		default:
			continue
		}
		if err != nil {
			log.Errorf("push: %s", err)
		}
	}
}

// tag identifies the notifications that replace each other: the same kind on the same post
func tag(data map[string]string) string {
	t := data["type"]
	if data["pid"] != "" {
		t += ":" + data["profile"] + data["project"] + ":" + data["pid"]
		if data["hcid"] != "" {
			t += ":" + data["hcid"]
		}
	} else if data["type"] == "pm" || data["type"] == nerdz.NotificationPmReaction {
		t += ":" + data["username"]
	}
	return t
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
	tag := tag(data)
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

// reacted names the message that got a reaction or some votes
func reacted(data map[string]string) string {
	switch {
	case data["type"] == nerdz.NotificationPmReaction:
		return "message"
	case data["hcid"] != "":
		return "comment"
	}
	return "post"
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
	case nerdz.NotificationUserReaction, nerdz.NotificationProjectReaction, nerdz.NotificationPmReaction:
		title = user + " reacted to your " + reacted(data)
		return title, or(data["message"], title)
	case nerdz.NotificationUserVotes, nerdz.NotificationProjectVotes:
		title = "Your " + reacted(data) + " received " + data["votes"] + " votes"
		return title, or(data["message"], title)
	case "pm":
		return user, or(data["message"], "New message")
	}
	return "NERDZ", "You have a new notification"
}

// webPush is the Web Push sender, when configured
var webPush *WebPush

// VAPIDPublicKey returns the public key that signs the Web Push messages, or "" when the
// UnifiedPush notifications are disabled
func VAPIDPublicKey() string {
	if webPush == nil {
		return ""
	}
	return webPush.PublicKey()
}

// Init starts the push notifications of the configured services
func Init(h *hub.Hub) {
	var p Dispatcher
	conf := nerdz.Configuration
	if file := conf.FCMServiceAccountFile; file == "" {
		log.Info("FCM push notifications disabled: FCMServiceAccountFile not configured")
	} else if sender, err := NewSender(file); err != nil {
		log.Errorf("FCM push notifications disabled: %s", err)
	} else {
		p.FCM = sender
		log.Infof("FCM push notifications enabled for the Firebase project %s", sender.projectID)
	}
	if file := conf.VAPIDKeyFile; file == "" {
		log.Info("Web Push notifications (UnifiedPush, browsers) disabled: VAPIDKeyFile not configured")
	} else {
		subject := conf.VAPIDSubject
		if subject == "" {
			subject = conf.NERDZURL().String()
		}
		if sender, err := NewWebPush(file, subject); err != nil {
			log.Errorf("Web Push notifications (UnifiedPush, browsers) disabled: %s", err)
		} else {
			p.WebPush, webPush = sender, sender
			log.Infof("Web Push notifications (UnifiedPush, browsers) enabled, VAPID public key %s", sender.PublicKey())
		}
	}
	if p.FCM != nil || p.WebPush != nil {
		p.Start(h)
	}
}
