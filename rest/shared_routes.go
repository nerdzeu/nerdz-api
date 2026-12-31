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

package rest

// The documentation of the routes that share a handler of reactions.go and of post_actions.go: the
// same action on the posts of the users, of the current user and of the projects, on their comments
// and on the private messages. router/router.go says which handler each route has.

// swagger:route GET /users/{id}/posts/{pid}/reactions users post reactions GetUserPostReactions
//
// Returns who reacted to a post on the board of a user, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /users/{id}/posts/{pid}/reactions users post reactions NewUserPostReaction
//
// Adds a reaction of the current user to a post on the board of a user, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /users/{id}/posts/{pid}/reactions/{reaction} users post reactions DeleteUserPostReaction
//
// Removes a reaction of the current user from a post on the board of a user.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /users/{id}/posts/{pid}/mutes users post locks GetUserPostMutes
//
// Returns the users whose comments on a post on the board of a user do not notify the current user.
//
// They are added with POST /users/{id}/posts/{pid}/locks/{target}.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /users/{id}/posts/{pid}/close users post CloseUserPost
//
// Closes a post on the board of a user, and returns it.
//
// Nobody can comment a closed post. Only who can delete the post can close it.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /users/{id}/posts/{pid}/close users post OpenUserPost
//
// Opens again a post on the board of a user that was closed, and returns it.
//
// Only who can delete the post can open it.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /users/{id}/posts/{pid}/revisions users post revisions GetUserPostRevisions
//
// Returns the earlier versions of a post on the board of a user, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route GET /users/{id}/posts/{pid}/comments/{cid}/reactions users post comment reactions GetUserPostCommentReactions
//
// Returns who reacted to a comment to a post on the board of a user, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /users/{id}/posts/{pid}/comments/{cid}/reactions users post comment reactions NewUserPostCommentReaction
//
// Adds a reaction of the current user to a comment to a post on the board of a user, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /users/{id}/posts/{pid}/comments/{cid}/reactions/{reaction} users post comment reactions DeleteUserPostCommentReaction
//
// Removes a reaction of the current user from a comment to a post on the board of a user.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /users/{id}/posts/{pid}/comments/{cid}/revisions users post comment revisions GetUserPostCommentRevisions
//
// Returns the earlier versions of a comment to a post on the board of a user, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:read
//
//	Responses:
//		default: apiResponse

// swagger:route GET /me/posts/{pid}/reactions me post reactions GetMePostReactions
//
// Returns who reacted to a post on the board of the current user, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /me/posts/{pid}/reactions me post reactions NewMePostReaction
//
// Adds a reaction of the current user to a post on the board of the current user, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /me/posts/{pid}/reactions/{reaction} me post reactions DeleteMePostReaction
//
// Removes a reaction of the current user from a post on the board of the current user.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /me/posts/{pid}/mutes me post locks GetMePostMutes
//
// Returns the users whose comments on a post on the board of the current user do not notify the current user.
//
// They are added with POST /me/posts/{pid}/locks/{target}.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /me/posts/{pid}/close me post CloseMePost
//
// Closes a post on the board of the current user, and returns it.
//
// Nobody can comment a closed post. Only who can delete the post can close it.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /me/posts/{pid}/close me post OpenMePost
//
// Opens again a post on the board of the current user that was closed, and returns it.
//
// Only who can delete the post can open it.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /me/posts/{pid}/revisions me post revisions GetMePostRevisions
//
// Returns the earlier versions of a post on the board of the current user, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route GET /me/posts/{pid}/comments/{cid}/reactions me post comment reactions GetMePostCommentReactions
//
// Returns who reacted to a comment to a post on the board of the current user, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /me/posts/{pid}/comments/{cid}/reactions me post comment reactions NewMePostCommentReaction
//
// Adds a reaction of the current user to a comment to a post on the board of the current user, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /me/posts/{pid}/comments/{cid}/reactions/{reaction} me post comment reactions DeleteMePostCommentReaction
//
// Removes a reaction of the current user from a comment to a post on the board of the current user.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /me/posts/{pid}/comments/{cid}/revisions me post comment revisions GetMePostCommentRevisions
//
// Returns the earlier versions of a comment to a post on the board of the current user, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: profile_comments:read
//
//	Responses:
//		default: apiResponse

// swagger:route GET /projects/{id}/posts/{pid}/reactions project post reactions GetProjectPostReactions
//
// Returns who reacted to a post of a project, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /projects/{id}/posts/{pid}/reactions project post reactions NewProjectPostReaction
//
// Adds a reaction of the current user to a post of a project, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /projects/{id}/posts/{pid}/reactions/{reaction} project post reactions DeleteProjectPostReaction
//
// Removes a reaction of the current user from a post of a project.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /projects/{id}/posts/{pid}/mutes project post locks GetProjectPostMutes
//
// Returns the users whose comments on a post of a project do not notify the current user.
//
// They are added with POST /projects/{id}/posts/{pid}/locks/{target}.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /projects/{id}/posts/{pid}/close project post CloseProjectPost
//
// Closes a post of a project, and returns it.
//
// Nobody can comment a closed post. Only who can delete the post can close it.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /projects/{id}/posts/{pid}/close project post OpenProjectPost
//
// Opens again a post of a project that was closed, and returns it.
//
// Only who can delete the post can open it.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /projects/{id}/posts/{pid}/revisions project post revisions GetProjectPostRevisions
//
// Returns the earlier versions of a post of a project, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_messages:read
//
//	Responses:
//		default: apiResponse

// swagger:route GET /projects/{id}/posts/{pid}/comments/{cid}/reactions project post comment reactions GetProjectPostCommentReactions
//
// Returns who reacted to a comment to a post of a project, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_comments:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /projects/{id}/posts/{pid}/comments/{cid}/reactions project post comment reactions NewProjectPostCommentReaction
//
// Adds a reaction of the current user to a comment to a post of a project, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_comments:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /projects/{id}/posts/{pid}/comments/{cid}/reactions/{reaction} project post comment reactions DeleteProjectPostCommentReaction
//
// Removes a reaction of the current user from a comment to a post of a project.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_comments:write
//
//	Responses:
//		default: apiResponse

// swagger:route GET /projects/{id}/posts/{pid}/comments/{cid}/revisions project post comment revisions GetProjectPostCommentRevisions
//
// Returns the earlier versions of a comment to a post of a project, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: project_comments:read
//
//	Responses:
//		default: apiResponse

// swagger:route GET /me/pms/{other}/{pmid}/reactions me pm reactions GetMePmReactions
//
// Returns who reacted to a private message, and with what, the oldest first.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: pms:read
//
//	Responses:
//		default: apiResponse

// swagger:route POST /me/pms/{other}/{pmid}/reactions me pm reactions NewMePmReaction
//
// Adds a reaction of the current user to a private message, and returns it.
//
// A user can add more than one reaction, each once: adding it again changes nothing.
//
//	Consumes:
//	- application/json
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: pms:write
//
//	Responses:
//		default: apiResponse

// swagger:route DELETE /me/pms/{other}/{pmid}/reactions/{reaction} me pm reactions DeleteMePmReaction
//
// Removes a reaction of the current user from a private message.
//
//	Produces:
//	- application/json
//
//	Security:
//		oauth: pms:write
//
//	Responses:
//		default: apiResponse
