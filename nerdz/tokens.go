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
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// hashedToken marks a hashed token (HashToken) in the database
const hashedToken = "sha256:"

// HashToken returns what the database keeps of an access token, a refresh token or an
// authorization code: who reads the database can't use it. A plain hash is enough, the tokens are
// long and random. The website (OAuth2::hashToken) and the media host (hashToken) do the same.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hashedToken + hex.EncodeToString(sum[:])
}

// storedSecret returns what the database keeps of the secret of a client: its hash. The empty
// one of a public client stays empty, and a hash is what it already is.
func storedSecret(secret string) string {
	if secret == "" || strings.HasPrefix(secret, hashedToken) {
		return secret
	}
	return HashToken(secret)
}

// tokenKeys returns the values that find in the database the token a client sent: its hash and,
// until 017_oauth2.sql hashes the tokens issued before, the token itself. A hash that a client
// sends as if it were a token finds nothing.
func tokenKeys(token string) (hash, plain string) {
	hash = HashToken(token)
	if strings.HasPrefix(token, hashedToken) {
		return hash, hash
	}
	return hash, token
}
