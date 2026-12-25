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
	"slices"
	"strings"
)

// impliedBy is the wider scope that grants each scope, with the same permission. base grants
// every scope.
var impliedBy = map[string]string{
	"profile_comments": "profile_messages",
	"profile_messages": "messages",
	"project_comments": "project_messages",
	"project_messages": "messages",
}

// FullScopes splits a scope string, "messages:read,write profile:read", in its scopes with one
// permission each: messages:read, messages:write, profile:read. What is not a scope is left out:
// it grants nothing.
func FullScopes(scope string) []string {
	var ret []string
	for _, s := range strings.Fields(scope) {
		name, permissions, ok := strings.Cut(s, ":")
		if !ok || strings.Contains(permissions, ":") {
			continue
		}
		for permission := range strings.SplitSeq(permissions, ",") {
			ret = append(ret, name+":"+permission)
		}
	}
	return ret
}

// Grants reports whether granted, the scopes of FullScopes, include scope (one permission, e.g.
// "profile_comments:read"): itself, a scope that implies it, or base.
// media:write grants media:read too.
func Grants(granted []string, scope string) bool {
	name, permission, _ := strings.Cut(scope, ":")
	for ; name != ""; name = impliedBy[name] {
		if slices.Contains(granted, name+":"+permission) {
			return true
		}
	}
	if slices.Contains(granted, "base:"+permission) {
		return true
	}
	// of the media host, where write is upload, list and delete
	return scope == "media:read" && Grants(granted, "media:write")
}
