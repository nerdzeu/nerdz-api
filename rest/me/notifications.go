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
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/push"
	"github.com/nerdzeu/nerdz-api/rest"
	"github.com/openshift/osin"
)

func fail(c echo.Context, status int, message string) error {
	return c.JSON(status, &rest.Response{
		HumanMessage: message,
		Message:      message,
		Status:       uint(status),
		Success:      false,
	})
}

func ok(c echo.Context, data interface{}) error {
	return c.JSON(http.StatusOK, &rest.Response{
		Data:         data,
		HumanMessage: "success",
		Message:      "success",
		Status:       http.StatusOK,
		Success:      true,
	})
}

// beforeParam parses the "before" query parameter: a unix timestamp, with fractional seconds
func beforeParam(c echo.Context) *time.Time {
	if b, err := strconv.ParseFloat(c.QueryParam("before"), 64); err == nil && b > 0 {
		t := time.UnixMicro(int64(b * 1e6)).UTC()
		return &t
	}
	return nil
}

// Notifications handles the request and returns the notifications of the current user
func Notifications() echo.HandlerFunc {

	// swagger:route GET /me/notifications me notifications GetMeNotifications
	//
	// Returns the notifications of the current user, newest first.
	// Comments on the same post are grouped in a single notification.
	// A reaction to a message of the user (user_reaction, project_reaction, pm_reaction) is one
	// notification for each user who reacted; user_votes and project_votes tell that the votes of
	// a post, or of its comment hcid, became votes, a multiple of 5: who voted is at .../votes.
	//
	// Query parameters: n (max 100, default 30), before (unix timestamp), unread (if set, only unread)
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: notifications:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("notifications:read", c) {
			return rest.InvalidScopeResponse("notifications:read", c)
		}
		n, _ := strconv.Atoi(c.QueryParam("n"))
		me := c.Get("me").(*nerdz.User)
		notifications, err := me.Notifications(n, beforeParam(c), c.QueryParam("unread") != "")
		if err != nil {
			return fail(c, http.StatusInternalServerError, err.Error())
		}
		return ok(c, notifications)
	}
}

// NotificationCount handles the request and returns the number of unread notifications and pms
func NotificationCount() echo.HandlerFunc {

	// swagger:route GET /me/notifications/count me notifications GetMeNotificationsCount
	//
	// Returns the number of unread notifications and of the conversations with unread messages
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: notifications:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("notifications:read", c) {
			return rest.InvalidScopeResponse("notifications:read", c)
		}
		me := c.Get("me").(*nerdz.User)
		count, err := me.NotificationCount()
		if err != nil {
			return fail(c, http.StatusInternalServerError, err.Error())
		}
		return ok(c, count)
	}
}

// ReadNotifications marks the notifications as read
func ReadNotifications() echo.HandlerFunc {

	// swagger:route POST /me/notifications/read me notifications PostMeNotificationsRead
	//
	// Marks the notifications as read: all of them, the ones of a post when the body is
	// {"hpid": <hpid>, "type": "user" | "project"} (comments, the post, the mentions, the
	// reactions and the votes are read together, as they lead to the same page), or one notification that is not about a
	// post when the body is {"type": <notification type>, "from": <id>, "to": <id>}: from is
	// the follower, or who reacted to a private message, to the project. The answer is the new count.
	//
	//	Consumes:
	//	- application/json
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: notifications:write
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("notifications:write", c) {
			return rest.InvalidScopeResponse("notifications:write", c)
		}
		var body struct {
			Hpid uint64 `json:"hpid"`
			Type string `json:"type"`
			From uint64 `json:"from"`
			To   uint64 `json:"to"`
		}
		// an empty body marks every notification read: a body that isn't valid must not
		if err := c.Bind(&body); err != nil {
			return fail(c, http.StatusBadRequest, "invalid request body: "+err.Error())
		}
		me := c.Get("me").(*nerdz.User)
		var err error
		switch {
		case body.Hpid != 0:
			err = me.MarkPostNotificationsRead(body.Hpid, body.Type == "project" || strings.HasPrefix(body.Type, "project_"))
		case body.Type != "":
			var known bool
			if known, err = me.MarkNotificationRead(body.Type, body.From, body.To); err == nil && !known {
				return fail(c, http.StatusBadRequest, "unknown notification type "+body.Type)
			}
		default:
			err = me.MarkNotificationsRead()
		}
		if err != nil {
			return fail(c, http.StatusInternalServerError, err.Error())
		}
		count, _ := me.NotificationCount()
		return ok(c, count)
	}
}

// NewDevice registers a device for the push notifications
func NewDevice() echo.HandlerFunc {

	// swagger:route POST /me/devices me notifications PostMeDevices
	//
	// Registers the push notification token of a device: {"token": "...", "platform": "android" | "ios"},
	// or a UnifiedPush endpoint: {"token": "https://...", "platform": "unifiedpush", "p256dh": "...", "auth": "..."}
	// with the keys (base64url) that encrypt the messages for the app, as in a Web Push subscription;
	// a browser's Web Push subscription is the same with "platform": "web"
	//
	//	Consumes:
	//	- application/json
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: notifications:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("notifications:read", c) {
			return rest.InvalidScopeResponse("notifications:read", c)
		}
		var device nerdz.PushDevice
		if err := c.Bind(&device); err != nil || strings.TrimSpace(device.Token) == "" || len(device.Token) > 4096 {
			return fail(c, http.StatusBadRequest, "token required")
		}
		switch device.Platform {
		case nerdz.PushAndroid, nerdz.PushIOS:
			device.P256dh, device.Auth = "", ""
		case "":
			device.Platform = nerdz.PushAndroid
			device.P256dh, device.Auth = "", ""
		case nerdz.PushUnifiedPush, nerdz.PushWeb:
			if err := push.CheckEndpoint(device.Token); err != nil {
				return fail(c, http.StatusBadRequest, err.Error())
			}
			public, secret, err := push.DecodeKeys(device.P256dh, device.Auth)
			if err != nil {
				return fail(c, http.StatusBadRequest, err.Error())
			}
			device.P256dh = base64.RawURLEncoding.EncodeToString(public)
			device.Auth = base64.RawURLEncoding.EncodeToString(secret)
		default:
			return fail(c, http.StatusBadRequest, "platform must be android, ios, unifiedpush or web")
		}
		var clientID uint64
		if accessData, isAccess := c.Get("accessData").(*osin.AccessData); isAccess && accessData.Client != nil {
			clientID, _ = strconv.ParseUint(accessData.Client.GetId(), 10, 64)
		}
		me := c.Get("me").(*nerdz.User)
		if err := me.RegisterPushDevice(clientID, device); err != nil {
			return fail(c, http.StatusInternalServerError, err.Error())
		}
		return ok(c, device)
	}
}

// DeleteDevice removes a device from the push notifications
func DeleteDevice() echo.HandlerFunc {

	// swagger:route DELETE /me/devices/{token} me notifications DeleteMeDevices
	//
	// Removes the push notification token of a device
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: notifications:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("notifications:read", c) {
			return rest.InvalidScopeResponse("notifications:read", c)
		}
		// a UnifiedPush endpoint is a URL: the app escapes it in the path
		token, err := url.PathUnescape(c.Param("token"))
		if err != nil {
			return fail(c, http.StatusBadRequest, "invalid token")
		}
		me := c.Get("me").(*nerdz.User)
		if err := me.UnregisterPushDevice(token); err != nil {
			return fail(c, http.StatusInternalServerError, err.Error())
		}
		return ok(c, nil)
	}
}

// VAPIDKey returns the public key that signs the UnifiedPush notifications
func VAPIDKey() echo.HandlerFunc {

	// swagger:route GET /me/devices/vapid me notifications GetMeDevicesVapid
	//
	// Returns the VAPID public key (base64url, uncompressed P-256 point) that the app gives to its
	// UnifiedPush distributor: the distributor accepts only the messages signed by the API.
	// 404 when the UnifiedPush notifications are disabled.
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: notifications:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("notifications:read", c) {
			return rest.InvalidScopeResponse("notifications:read", c)
		}
		key := push.VAPIDPublicKey()
		if key == "" {
			return fail(c, http.StatusNotFound, "UnifiedPush notifications are disabled")
		}
		return ok(c, key)
	}
}

// Bookmarks returns the posts bookmarked by the current user
func Bookmarks() echo.HandlerFunc {

	// swagger:route GET /me/bookmarks me post GetMeBookmarks
	//
	// Returns the posts bookmarked by the current user, the last bookmarked first.
	// Every element is {"post": Post, "time": <bookmark time>, "timestamp": <unix>}.
	// Query parameters: n (max 20), before (unix timestamp of the last bookmark received)
	//
	//	Produces:
	//	- application/json
	//
	//	Security:
	//		oauth: profile_messages:read
	//
	//	Responses:
	//		default: apiResponse
	return func(c echo.Context) error {
		if !rest.IsGranted("profile_messages:read", c) {
			return rest.InvalidScopeResponse("profile_messages:read", c)
		}
		n, _ := strconv.Atoi(c.QueryParam("n"))
		me := c.Get("me").(*nerdz.User)
		posts, times, err := me.Bookmarks(n, beforeParam(c))
		if err != nil {
			return fail(c, http.StatusInternalServerError, err.Error())
		}
		type bookmark struct {
			Post      *nerdz.PostTO `json:"post"`
			Time      time.Time     `json:"time"`
			Timestamp float64       `json:"timestamp"`
		}
		ret := []bookmark{}
		for i, post := range posts {
			var to *nerdz.PostTO
			switch p := post.(type) {
			case *nerdz.UserPost:
				to = p.GetTO(me)
			case *nerdz.ProjectPost:
				to = p.GetTO(me)
			}
			if to != nil {
				ret = append(ret, bookmark{Post: to, Time: times[i], Timestamp: float64(times[i].UnixMicro()) / 1e6})
			}
		}
		return ok(c, ret)
	}
}
