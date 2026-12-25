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

package oauth2

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/nerdzeu/nerdz-api/nerdz"
	"github.com/nerdzeu/nerdz-api/rest"
	"github.com/openshift/osin"
)

var oauth *osin.Server

// authorizedCodeTTL is how long the user has to approve a request on the website's
// authorize page: the code the page signs expires after it
const authorizedCodeTTL = 15 * time.Minute

// AuthorizedCode is the proof, signed by the website (oauth2/authorize.php, User::authorizedCode),
// that the user approved this request: "<expires>.<mac>", where mac is the hex HMAC-SHA256,
// keyed with the user's password hash, of "<user id>|<client_id>|<redirect_uri>|<scope>|<expires>"
// (expires: unix seconds). It is bound to the request and expires, so a leaked one (it travels in
// a URL) can't authorize anything else.
func AuthorizedCode(user *nerdz.User, clientID, redirectURI, scope string, expires int64) string {
	mac := hmac.New(sha256.New, []byte(user.Password))
	_, _ = fmt.Fprintf(mac, "%d|%s|%s|%s|%d", user.ID(), clientID, redirectURI, scope, expires)
	return strconv.FormatInt(expires, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

// ValidAuthorizedCode reports whether code is the AuthorizedCode of this request, not expired at now
func ValidAuthorizedCode(code string, user *nerdz.User, clientID, redirectURI, scope string, now time.Time) bool {
	before, _, found := strings.Cut(code, ".")
	if !found || user == nil || user.Password == "" {
		return false
	}
	expires, err := strconv.ParseInt(before, 10, 64)
	if err != nil || now.Unix() > expires || time.Unix(expires, 0).Sub(now) > authorizedCodeTTL {
		return false
	}
	return hmac.Equal([]byte(code), []byte(AuthorizedCode(user, clientID, redirectURI, scope, expires)))
}

// Init initialize OAuth2 Authorization server. This is the first function to call before using OAuth2
func Init(server *osin.Server) {
	oauth = server
}

// Authorize is the action of GET /oauth2/authorize and POST /oauth2/authorize when authentication is required
func Authorize() echo.HandlerFunc {
	return func(c echo.Context) error {
		resp := oauth.NewResponse()
		defer resp.Close()

		if ar := oauth.HandleAuthorizeRequest(resp, c.Request()); ar != nil {
			if err := checkScope(ar); err != nil {
				// the client gets the error at its redirect_uri, like the ones of osin
				resp.SetErrorState(osin.E_INVALID_SCOPE, err.Error(), ar.State)
			} else if c.QueryParam("authorized") == "" || c.QueryParam("authorized_code") == "" {
				// The user approves the request on the website, that sends it back here with
				// the authorized and authorized_code parameters
				params := url.Values{}
				for _, p := range []string{"client_id", "response_type", "redirect_uri", "scope", "state", "code_challenge", "code_challenge_method"} {
					params.Set(p, c.QueryParam(p))
				}
				return c.Redirect(http.StatusFound, nerdz.Configuration.NERDZURL().String()+"/oauth2/authorize.php?"+params.Encode())
			} else {
				var e error
				var userID uint64
				if userID, e = strconv.ParseUint(c.QueryParam("authorized"), 10, 64); e != nil {
					return c.JSON(http.StatusInternalServerError, &rest.Response{
						HumanMessage: "Invalid authorized (user id) value",
						Message:      e.Error(),
						Status:       http.StatusInternalServerError,
						Success:      false,
					})
				}

				var user *nerdz.User
				if user, e = nerdz.NewUser(userID); e != nil {
					return c.JSON(http.StatusInternalServerError, &rest.Response{
						HumanMessage: "Problem retrieving specified user",
						Message:      e.Error(),
						Status:       http.StatusInternalServerError,
						Success:      false,
					})
				}
				if !ValidAuthorizedCode(c.QueryParam("authorized_code"), user, c.QueryParam("client_id"),
					c.QueryParam("redirect_uri"), c.QueryParam("scope"), time.Now()) {
					message := "invalid or expired authorization code"
					return c.JSON(http.StatusForbidden, &rest.Response{
						HumanMessage: message,
						Message:      message,
						Status:       http.StatusForbidden,
						Success:      false,
					})
				}

				ar.UserData = user.Counter
				ar.Authorized = true
				oauth.FinishAuthorizeRequest(resp, c.Request(), ar)
			}
		}

		if resp.IsError && resp.InternalError != nil {
			return c.JSON(http.StatusInternalServerError, &rest.Response{
				HumanMessage: "Internal Server error",
				Message:      resp.InternalError.Error(),
				Status:       http.StatusInternalServerError,
				Success:      false,
			})
		}

		return osin.OutputJSON(resp, c.Response(), c.Request())
	}
}

// checkScope returns an error when the client asks for a scope it was not registered with
func checkScope(ar *osin.AuthorizeRequest) error {
	client, ok := ar.Client.(*nerdz.OAuth2Client)
	if !ok {
		return errors.New("unknown client")
	}
	return client.AllowsScope(ar.Scope)
}

// Token is the action of Get /oauth2/token
func Token() echo.HandlerFunc {
	return func(c echo.Context) error {
		resp := oauth.NewResponse()
		defer resp.Close()

		if ar := oauth.HandleAccessRequest(resp, c.Request()); ar != nil {
			// A client registered with an empty secret is a public client (e.g. a mobile app,
			// whose secret can't be kept): it is allowed only the authorization code flow
			// with PKCE, and refreshing its tokens. The other grants are disabled (router.Init).
			public := ar.Client != nil && ar.Client.GetSecret() == ""
			switch ar.Type {
			case osin.AUTHORIZATION_CODE:
				ar.Authorized = !public || (ar.AuthorizeData != nil && ar.AuthorizeData.CodeChallenge != "")
			case osin.REFRESH_TOKEN:
				ar.Authorized = true
			}
			oauth.FinishAccessRequest(resp, c.Request(), ar)
		}

		// the other errors are the client's: osin answers with the ones of OAuth2 (RFC 6749, 5.2)
		if resp.IsError && (resp.ErrorId == osin.E_SERVER_ERROR || errors.Is(resp.InternalError, nerdz.ErrOAuth2Storage)) {
			message := "internal server error"
			if resp.InternalError != nil {
				message = resp.InternalError.Error()
			}
			return c.JSON(http.StatusInternalServerError, &rest.Response{
				HumanMessage: "Internal Server error",
				Message:      message,
				Status:       http.StatusInternalServerError,
				Success:      false,
			})
		}

		return osin.OutputJSON(resp, c.Response(), c.Request())
	}
}

// Revoke is the action of POST /oauth2/revoke (RFC 7009), of an app at logout: the access or the
// refresh token in the parameter token of the body, and the other one of the pair, end.
func Revoke() echo.HandlerFunc {
	return func(c echo.Context) error {
		if err := (&nerdz.OAuth2Storage{}).Revoke(c.Request().PostFormValue("token")); err != nil {
			return err
		}
		return c.NoContent(http.StatusOK)
	}
}

// Info is the action of GET /oauth2/info
func Info() echo.HandlerFunc {
	return func(c echo.Context) error {
		resp := oauth.NewResponse()
		defer resp.Close()

		if ir := oauth.HandleInfoRequest(resp, c.Request()); ir != nil {
			oauth.FinishInfoRequest(resp, c.Request(), ir)
		}

		return osin.OutputJSON(resp, c.Response(), c.Request())
	}
}
