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
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/gommon/log"
	"github.com/nerdzeu/nerdz-api/utils"
	"github.com/openshift/osin"
)

// isValidScope checks if scope is a valid scope
func (s *OAuth2Storage) isValidScope(scope string) error {
	scopes := strings.Split(scope, " ")
	for _, s := range scopes {
		parts := strings.Split(s, ":")
		if len(parts) != 2 {
			return errors.New("Scope (" + s + ") has invalid format. The valid format is: scope:[read,write]")
		}
		if !utils.InSlice(parts[0], Configuration.Scopes) {
			return errors.New("Requested scope (" + s + ") does not exist")
		}
		rw := strings.Split(parts[1], ",")
		for _, permission := range rw {
			if permission != "read" && permission != "write" {
				return errors.New("invalid permission: " + permission + ". Allowed: read,write")
			}
		}
	}
	return nil
}

// AllowsScope returns an error when the client was not registered with every scope of scope: the
// scopes of its registration are the most it can ask for.
func (d *OAuth2Client) AllowsScope(scope string) error {
	registered := FullScopes(d.Scope)
	for _, s := range FullScopes(scope) {
		if !Grants(registered, s) {
			return errors.New("the application is not registered for the scope " + s)
		}
	}
	return nil
}

// ErrOAuth2Storage is the error of a token that could not be read, that may be valid: not the one
// of a token that does not exist
var ErrOAuth2Storage = errors.New("can't read the token")

// notFound returns the error of a token whose query failed with err
func notFound(what string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New(what + " not found")
	}
	return fmt.Errorf("%w: %w", ErrOAuth2Storage, err)
}

// OAuth2Storage implements osin.Storage interface
type OAuth2Storage struct {
}

// Clone the storage if needed. For example, using mgo, you can clone the session with session.Clone
// to avoid concurrent access problems.
// This is to avoid cloning the connection at each method access.
// Can return itself if not a problem.
func (s *OAuth2Storage) Clone() osin.Storage {
	return s
}

// Close the resources the Storage potentially holds (using Clone for example)
func (s *OAuth2Storage) Close() {
}

// GetClient loads the client by id (client_id)
func (s *OAuth2Storage) GetClient(id string) (osin.Client, error) {
	var err error
	var numericID uint64
	if numericID, err = strconv.ParseUint(id, 10, 64); err != nil {
		return nil, fmt.Errorf("invalid client_id: %s", id)
	}

	client := new(OAuth2Client)
	err = Db().First(client, numericID)
	return client, err
}

// SaveAuthorize saves authorize data.
func (s *OAuth2Storage) SaveAuthorize(data *osin.AuthorizeData) error {
	var clientID uint64
	var err error
	if clientID, err = strconv.ParseUint(data.Client.GetId(), 10, 64); err != nil {
		return err
	}

	if err = s.isValidScope(data.Scope); err != nil {
		return fmt.Errorf("saving authorize: %w", err)
	}
	if client, ok := data.Client.(*OAuth2Client); ok {
		if err = client.AllowsScope(data.Scope); err != nil {
			return fmt.Errorf("saving authorize: %w", err)
		}
	}

	d := &OAuth2AuthorizeData{
		ClientID: clientID,
		Code:     HashToken(data.Code),
		// CreatedAt field is automatically filled by the dbms
		ExpiresIn:   uint64(data.ExpiresIn),
		RedirectURI: data.RedirectUri,
		Scope:       data.Scope,
		//State:       data.State,
		CodeChallenge:       data.CodeChallenge,
		CodeChallengeMethod: data.CodeChallengeMethod,
		UserID:              data.UserData.(uint64)}

	return Db().Create(d)
}

// LoadAuthorize looks up osin.AuthorizeData by a code.
// osin.Client information MUST be loaded together.
// Optionally can return error if expired.
func (s *OAuth2Storage) LoadAuthorize(code string) (*osin.AuthorizeData, error) {
	authorize := new(OAuth2AuthorizeData)
	hash, plain := tokenKeys(code)
	if e := Db().Model(OAuth2AuthorizeData{}).Where("code IN (?, ?)", hash, plain).Scan(authorize); e != nil {
		return nil, notFound("authorization code", e)
	}

	authData := &osin.AuthorizeData{
		Code:        code,
		CreatedAt:   authorize.CreatedAt.Round(time.Second),
		ExpiresIn:   int32(authorize.ExpiresIn),
		RedirectUri: authorize.RedirectURI,
		Scope:       authorize.Scope,
		//State:       authorize.State,
		CodeChallenge:       authorize.CodeChallenge,
		CodeChallengeMethod: authorize.CodeChallengeMethod,
		UserData:            authorize.UserID}

	if authData.IsExpired() {
		return nil, errors.New("authorization data expired")
	}

	if client, err := s.GetClient(strconv.FormatUint(authorize.ClientID, 10)); err == nil {
		authData.Client = client
		return authData, nil
	}
	return nil, errors.New("method LoadAuthorize: Client not found")
}

// RemoveAuthorize revokes or deletes the authorization code.
func (s *OAuth2Storage) RemoveAuthorize(code string) error {
	hash, plain := tokenKeys(code)
	return Db().Where("code IN (?, ?)", hash, plain).Delete(OAuth2AuthorizeData{})
}

// SaveAccess writes osin.AccessData.
// If RefreshToken is not blank, it must save in a way that can be loaded using LoadRefresh.
// When it renews other tokens (accessData.AccessData, from LoadRefresh), the ones they renewed end.
func (s *OAuth2Storage) SaveAccess(accessData *osin.AccessData) error {
	var clientID uint64
	var err error
	if clientID, err = strconv.ParseUint(accessData.Client.GetId(), 10, 64); err != nil {
		return errors.New("invalid Client ID")
	}

	if err = s.isValidScope(accessData.Scope); err != nil {
		return fmt.Errorf("saving access: %w", err)
	}

	var accessDataIDPtr sql.NullInt64
	var father OAuth2AccessData
	if accessData.AccessData != nil {
		if err = Db().Model(OAuth2AccessData{}).Where("access_token IN (?, ?)",
			HashToken(accessData.AccessData.AccessToken), accessData.AccessData.AccessToken).Scan(&father); err != nil {
			return errors.New("error fetching parent Access Data ID")
		}

		accessDataIDPtr.Int64, accessDataIDPtr.Valid = int64(father.ID), true
	}

	// required to fill the foreign key
	var authorizeDataIDPtr sql.NullInt64
	if accessData.AuthorizeData != nil {
		var authorizeData OAuth2AuthorizeData
		hash, plain := tokenKeys(accessData.AuthorizeData.Code)
		if err = Db().Model(OAuth2AuthorizeData{}).Where("code IN (?, ?)", hash, plain).Scan(&authorizeData); err != nil {
			return errors.New("SaveAccess: can't load the authorize data of the code")
		}

		authorizeDataIDPtr.Int64, authorizeDataIDPtr.Valid = int64(authorizeData.ID), true
	}

	tx := Db().Begin()

	var refreshTokenFK sql.NullInt64

	oauthAccessData := &OAuth2AccessData{
		AccessDataID:    accessDataIDPtr,
		AccessToken:     HashToken(accessData.AccessToken),
		AuthorizeDataID: authorizeDataIDPtr,
		ClientID:        clientID,
		//CreatedAt:       accessData.CreatedAt, <- dbms handled
		ExpiresIn:   uint64(accessData.ExpiresIn),
		RedirectURI: accessData.RedirectUri,
		Scope:       accessData.Scope,
		UserID:      accessData.UserData.(uint64)}

	if accessData.RefreshToken != "" {
		// Create refresh token
		var newRefreshToken OAuth2RefreshToken
		newRefreshToken.Token = HashToken(accessData.RefreshToken)
		if err := tx.Create(&newRefreshToken); err != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				return fmt.Errorf("SaveAccess(CreateRefreshToken): %w, Rollback: %w", err, rollbackErr)
			}
			return err
		}
		refreshTokenFK.Int64 = int64(newRefreshToken.ID)
		refreshTokenFK.Valid = true
	}

	// Put refresh token id, into OAuth2AccessData.refresh_token fk
	oauthAccessData.RefreshTokenID = refreshTokenFK

	if err := tx.Create(oauthAccessData); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return fmt.Errorf("SaveAccess(CreateAccessData): %w, Rollback: %w", err, rollbackErr)
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	endRenewedBy(&father)
	return nil
}

// endRenewedBy deletes the tokens that father, the ones just renewed, had renewed: the client got
// father, so it doesn't need them any more. father itself stays until its successor is renewed:
// when the answer with the new tokens is lost, the client can still log in with the ones it has.
func endRenewedBy(father *OAuth2AccessData) {
	if !father.AccessDataID.Valid {
		return
	}
	if err := deletePair(`a.id = $1`, father.AccessDataID.Int64); err != nil {
		// not an error of the renewal: the new tokens are saved, and the client must get them
		log.Errorf("the tokens renewed by the access token %d stay: %s", father.ID, err)
	}
}

// LoadAccess retrieves access data by token. osin.Client information MUST be loaded together.
// osin.AuthorizeData and osin.AccessData DON'T NEED to be loaded if not easily available.
// Optionally can return error if expired.
func (s *OAuth2Storage) LoadAccess(token string) (*osin.AccessData, error) {
	oad := new(OAuth2AccessData)
	hash, plain := tokenKeys(token)
	if err := Db().Model(OAuth2AccessData{}).Where("access_token IN (?, ?)", hash, plain).Scan(oad); err != nil {
		return nil, notFound("access token", err)
	}
	ret, err := s.accessData(oad, true)
	if err != nil {
		return nil, err
	}
	// not the refresh token: the database has only its hash
	ret.AccessToken = token
	return ret, nil
}

// accessData returns the access data of the row oad, without its tokens. When checkExpiration is
// false an expired one is returned too: refreshing a token is what you do after it expired.
func (s *OAuth2Storage) accessData(oad *OAuth2AccessData, checkExpiration bool) (*osin.AccessData, error) {
	var ret osin.AccessData

	ret.CreatedAt = oad.CreatedAt
	ret.ExpiresIn = int32(oad.ExpiresIn)
	if checkExpiration && ret.IsExpired() {
		return nil, errors.New("access token expired")
	}

	if client, err := s.GetClient(strconv.FormatUint(oad.ClientID, 10)); err == nil {
		ret.Client = client
	} else {
		return nil, err
	}

	// here, for the requests, the streams and the refresh of the tokens
	if banned, err := (&User{Counter: oad.UserID}).Banned(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrOAuth2Storage, err)
	} else if banned {
		return nil, errors.New("this account is banned")
	}

	ret.Scope = oad.Scope
	ret.RedirectUri = oad.RedirectURI
	ret.UserData = oad.UserID

	return &ret, nil
}

// RemoveAccess revokes or deletes an osin.AccessData.
func (s *OAuth2Storage) RemoveAccess(token string) error {
	hash, plain := tokenKeys(token)
	return Db().Where("access_token IN (?, ?)", hash, plain).Delete(OAuth2AccessData{})
}

// LoadRefresh retrieves refresh osin.AccessData. osin.Client information MUST be loaded together.
// osin.AuthorizeData and osin.AccessData DON'T NEED to be loaded if not easily available.
// Optionally can return error if expired.
// The AccessToken of the returned data is the one in the database, hashed: only SaveAccess uses it.
func (s *OAuth2Storage) LoadRefresh(token string) (*osin.AccessData, error) {
	var pointedAccessData OAuth2AccessData
	var refreshToken OAuth2RefreshToken
	hash, plain := tokenKeys(token)
	if err := Db().Model(OAuth2RefreshToken{}).Where("token IN (?, ?)", hash, plain).Scan(&refreshToken); err != nil {
		return nil, notFound("refresh token", err)
	}

	var refreshTokenNullInt64 sql.NullInt64
	refreshTokenNullInt64.Int64, refreshTokenNullInt64.Valid = int64(refreshToken.ID), true

	if err := Db().Model(OAuth2AccessData{}).Where(&OAuth2AccessData{RefreshTokenID: refreshTokenNullInt64}).Scan(&pointedAccessData); err != nil {
		return nil, notFound("refresh token", err)
	}
	ret, err := s.accessData(&pointedAccessData, false)
	if err != nil {
		return nil, err
	}
	ret.AccessToken, ret.RefreshToken = pointedAccessData.AccessToken, token
	return ret, nil
}

// Revoke deletes token, an access or a refresh token, and the other one of the pair. A token that
// does not exist is not an error (RFC 7009).
func (s *OAuth2Storage) Revoke(token string) error {
	if token == "" {
		return nil
	}
	hash, plain := tokenKeys(token)
	return deletePair(`a.access_token IN ($1, $2) OR r.token IN ($1, $2)`, hash, plain)
}

// deletePair deletes the access tokens (a) that match the condition, that can use their refresh
// tokens (r) too, and the refresh tokens
func deletePair(condition string, args ...any) error {
	_, err := Db().DB().Exec(`WITH pair AS (
			SELECT a.id, a.refresh_token_id FROM oauth2_access a LEFT JOIN oauth2_refresh r ON r.id = a.refresh_token_id
			WHERE `+condition+`
		), access AS (DELETE FROM oauth2_access WHERE id IN (SELECT id FROM pair))
		DELETE FROM oauth2_refresh WHERE id IN (SELECT refresh_token_id FROM pair)`, args...)
	return err
}

// RemoveRefresh revokes or deletes refresh osin.AccessData.
func (s *OAuth2Storage) RemoveRefresh(token string) error {
	hash, plain := tokenKeys(token)
	return Db().Where("token IN (?, ?)", hash, plain).Delete(OAuth2RefreshToken{})
}

// Implementing the osin.Client interface

// GetId returns the client ID
func (d *OAuth2Client) GetId() string {
	return strconv.FormatUint(d.ID, 10)
}

// ClientSecretMatches implements osin.ClientSecretMatcher: tells whether secret, sent by who says to
// be the client, is its own. The database keeps the hash (storedSecret) or, until
// 021_client_secrets.sql hashes the ones issued before, the secret itself.
func (d *OAuth2Client) ClientSecretMatches(secret string) bool {
	if strings.HasPrefix(d.Secret, hashedToken) {
		secret = HashToken(secret)
	}
	return subtle.ConstantTimeCompare([]byte(d.Secret), []byte(secret)) == 1
}

// GetSecret returns what the database keeps of the client secret: empty for a public client
func (d *OAuth2Client) GetSecret() string {
	return d.Secret
}

// GetRedirectUri returns the client redirect URI
func (d *OAuth2Client) GetRedirectUri() string {
	return d.RedirectURI
}

// GetUserData returns client UserData
func (d *OAuth2Client) GetUserData() interface{} {
	return d.UserID
}

// Additional methods

// RemoveClient removes the client by id (primary key)
func (s *OAuth2Storage) RemoveClient(id uint64) error {
	if id <= 0 {
		return errors.New("invalid client id")
	}

	return Db().Where(&OAuth2Client{ID: id}).Delete(OAuth2Client{})
}

// CreateClient creates a new OAuth2 Client that may ask for scope
func (s *OAuth2Storage) CreateClient(c osin.Client, name, scope string) (*OAuth2Client, error) {
	client := OAuth2Client{
		Name:        name,
		Scope:       scope,
		RedirectURI: c.GetRedirectUri(),
		Secret:      storedSecret(c.GetSecret()),
		UserID:      c.GetUserData().(uint64),
	}

	if err := Db().Create(&client); err != nil {
		return nil, err
	}

	return &client, nil
}

// UpdateClient update client with id c.GetId()
func (s *OAuth2Storage) UpdateClient(c osin.Client) (*OAuth2Client, error) {
	var numericID uint64
	var err error
	if numericID, err = strconv.ParseUint(c.GetId(), 10, 64); err != nil {
		return nil, fmt.Errorf("invalid client_id: %s", c.GetId())
	}

	client := OAuth2Client{
		ID:          numericID,
		RedirectURI: c.GetRedirectUri(),
		Secret:      storedSecret(c.GetSecret()),
		UserID:      c.GetUserData().(uint64),
	}

	if err := Db().Updates(&client); err != nil {
		return nil, err
	}

	return &client, nil
}
