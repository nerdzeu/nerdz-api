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

package rest

import (
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// Response represents the response format of the API
//
// swagger:response apiResponse
type Response struct {
	// The API response data
	// in: body
	Data interface{} `json:"data"`
	// The API generated message
	Message string `json:"message"`
	// The human generated message, easy to understand
	HumanMessage string `json:"humanMessage"`
	// Status Code of the request
	Status uint `json:"status"`
	// Success indicates if the requested succeded
	Success bool `json:"success"`
}

// NewMessage represents a new message from the current user
//
// swagger:parameters addMessage
type NewMessage struct {
	// a Message is a string that contains a new message
	//
	// in: body
	Message string `json:"message"`
	Lang    string `json:"lang,omitempty"`
	// News marks a new post as news: the database keeps it only on the author's own board and,
	// in a project, for its owner and members
	News bool `json:"news,omitempty"`
}

// NewVote represent a new vote from the current user
//
// swagger:parameters addVote
type NewVote struct {
	// a Vote has value in [-1, 0, 1]
	//
	// in: body
	Vote int8 `json:"vote"`
}

// NewReaction represent a new reaction of the current user
//
// swagger:model
type NewReaction struct {
	// the name of a reaction of GET /reactions
	//
	// required: true
	Reaction string `json:"reaction"`
}

// NewReactionBody is the body of the requests that add a reaction
//
// swagger:parameters NewUserPostReaction NewUserPostCommentReaction NewMePostReaction NewMePostCommentReaction NewProjectPostReaction NewProjectPostCommentReaction NewMePmReaction
type NewReactionBody struct {
	// in: body
	// required: true
	Body NewReaction
}

// ReactionName is the name of the reaction to remove
//
// swagger:parameters DeleteUserPostReaction DeleteUserPostCommentReaction DeleteMePostReaction DeleteMePostCommentReaction DeleteProjectPostReaction DeleteProjectPostCommentReaction DeleteMePmReaction
type ReactionName struct {
	// Reaction is the name of a reaction of GET /reactions
	//
	// in: path
	// required: true
	Reaction string `json:"reaction"`
}

// UserInfo represents the user information
//
// swagger:response userInfo
type UserInfo struct {
	// The general information of the User
	// in: body
	Info *nerdz.InfoTO `json:"info"`
	// The contact information of the User
	// in: body
	Contacts *nerdz.ContactInfoTO `json:"contacts"`
	// The personal information of the user
	// in: body
	Personal *nerdz.PersonalInfoTO `json:"personal"`
	// The relation between the current user and the user, present on /users/{id}
	// in: body
	Relation *UserRelation `json:"relation,omitempty"`
}

// UserRelation describes what the current user has to do with another user
//
// swagger:model
type UserRelation struct {
	// the current user follows the user
	Following bool `json:"following"`
	// the user follows the current user
	Follower bool `json:"follower"`
	// the current user blacklisted the user
	Blacklisted bool `json:"blacklisted"`
	// the current user whitelisted the user
	Whitelisted bool `json:"whitelisted"`
	// number of followers and of users followed
	Followers  int `json:"followers"`
	Followings int `json:"followings"`
}

// ProjectDetails are the information of a project shown on its page
//
// swagger:model
type ProjectDetails struct {
	Description  string    `json:"description"`
	Goal         string    `json:"goal"`
	Website      string    `json:"website"`
	Photo        string    `json:"photo"`
	Private      bool      `json:"private"`
	Visible      bool      `json:"visible"`
	Open         bool      `json:"open"`
	CreationTime time.Time `json:"creationTime"`
	Members      int       `json:"members"`
	Followers    int       `json:"followers"`
	// relation with the current user
	Following bool `json:"following"`
	Member    bool `json:"member"`
	Owner     bool `json:"owner"`
}

// ProjectInfo represents the project information
//
// swagger:response projectInfo
type ProjectInfo struct {
	// The general information of the project
	// in: body
	Info *nerdz.InfoTO `json:"info"`
	// Details, present on /projects/{id}
	// in: body
	Details *ProjectDetails `json:"details,omitempty"`
}

// PostID is the post ID swagger parameter
//
// swagger:parameters GetUserPost DeleteUserPost EditUserPost GetUserPostComments GetUserPostComment NewUserPostComment EditUserPostComment DeleteUserPostComment GetUserPostVotes NewUserPostVote GetUserPostCommentsVotes NewUserPostCommentVote GetUserPostBookmarks NewUserPostBookmark DeleteUserPostBookmark GetUserPostLurks NewUserPostLurk DeleteUserPostLurk GetUserPostLock NewUserPostLock DeleteUserPostLock NewUserNewPostUserLock DeleteUserPostUserLock EditMePost DeleteMePostComment DeleteMePost EditMeComment NewMePostComment GetMePostVotes NewMePostVote GetMePostCommentsVotes NewMePostCommentVote GetMePostBookmarks NewMePostBookmark DeleteMePostBookmark GetMePostLurks NewMePostLurk DeleteMePostLurk GetMePostLock NewMePostLock DeleteMePostLock NewMeNewPostUserLock DeleteMePostUserLock getProjectPost DeleteProjectPost EditProjectPost getProjectPostComments GetProjectPostComment NewProjectPostComment EditProjectPostComment DeleteProjectPostComment GetProjectPostVotes NewProjectPostVote GetProjectPostCommentsVotes NewProjectPostCommentVote GetProjectPostBookmarks NewProjectPostBookmark DeleteProjectPostBookmark GetProjectPostLurks NewProjectPostLurk DeleteProjectPostLurk GetProjectPostLock NewProjectPostLock DeleteProjectPostLock NewUserNewPostProjectLock DeleteProjectPostUserLock GetMePostComment GetMePostComments GetMePost GetUserPostReactions NewUserPostReaction DeleteUserPostReaction GetUserPostMutes CloseUserPost OpenUserPost GetUserPostRevisions GetUserPostCommentReactions NewUserPostCommentReaction DeleteUserPostCommentReaction GetUserPostCommentRevisions GetMePostReactions NewMePostReaction DeleteMePostReaction GetMePostMutes CloseMePost OpenMePost GetMePostRevisions GetMePostCommentReactions NewMePostCommentReaction DeleteMePostCommentReaction GetMePostCommentRevisions GetProjectPostReactions NewProjectPostReaction DeleteProjectPostReaction GetProjectPostMutes CloseProjectPost OpenProjectPost GetProjectPostRevisions GetProjectPostCommentReactions NewProjectPostCommentReaction DeleteProjectPostCommentReaction GetProjectPostCommentRevisions
type PostID struct {
	// a Pid is the post id
	//
	// in: path
	// required: true
	Pid uint64 `json:"pid"`
}

// ID is the ID of the referenced board, user or project
//
// swagger:parameters GetUserPosts GetUserPost NewUserPost DeleteUserPost EditUserPost GetUserPostComments GetUserPostComment NewUserPostComment EditUserPostComment DeleteUserPostComment GetUserInfo GetUserFriends GetUserMedia GetUserFollowers GetUserFollowing GetProjectFollowing GetWhitelist GetWhitelisting GetBlacklist GetBlacklisting GetUserPostVotes NewUserPostVote GetUserPostCommentsVotes NewUserPostCommentVote GetUserPostBookmarks NewUserPostBookmark DeleteUserPostBookmark GetUserPostLurks NewUserPostLurk DeleteUserPostLurk GetUserPostLock NewUserPostLock DeleteUserPostLock NewUserNewPostUserLock DeleteUserPostUserLock getProjectPosts getProjectPost NewProjectPost DeleteProjectPost EditProjectPost getProjectPostComments GetProjectPostComment NewProjectPostComment EditProjectPostComment DeleteProjectPostComment getProjectInfo getProjectMembers getProjectFollowers GetProjectPostVotes NewProjectPostVote GetProjectPostCommentsVotes NewProjectPostCommentVote GetProjectPostBookmarks NewProjectPostBookmark DeleteProjectPostBookmark GetProjectPostLurks NewProjectPostLurk DeleteProjectPostLurk GetProjectPostLock NewProjectPostLock DeleteProjectPostLock NewUserNewPostProjectLock DeleteProjectPostUserLock GetUserHashtags EditProject DeleteProject NewProjectMember DeleteProjectMember GetUserPostReactions NewUserPostReaction DeleteUserPostReaction GetUserPostMutes CloseUserPost OpenUserPost GetUserPostRevisions GetUserPostCommentReactions NewUserPostCommentReaction DeleteUserPostCommentReaction GetUserPostCommentRevisions GetProjectPostReactions NewProjectPostReaction DeleteProjectPostReaction GetProjectPostMutes CloseProjectPost OpenProjectPost GetProjectPostRevisions GetProjectPostCommentReactions NewProjectPostCommentReaction DeleteProjectPostCommentReaction GetProjectPostCommentRevisions
type ID struct {
	// a ID is the User ID
	//
	// in: path
	// required: true
	ID uint64 `json:"id"`
}

// Target is the ID of the User referenced by the operation
//
// swagger:parameters NewUserNewPostUserLock DeleteUserPostUserLock NewMeNewPostUserLock DeleteMePostUserLock NewMeFollowing DeleteMeFollowing NewProjectFollowing DeleteProjectFollowing NewWhitelisted DeleteWhitelisted NewBlacklisted DeleteBlacklisted NewUserNewPostProjectLock DeleteProjectPostUserLock NewProjectMember DeleteProjectMember
type Target struct {
	// a Target is the ID of the User referenced by the operation
	//
	// in: path
	// required: true
	Target uint64 `json:"target"`
}

// CommentID is the ID of the comment
//
// swagger:parameters  GetUserPostComment EditUserPostComment DeleteUserPostComment GetUserPostCommentsVotes NewUserPostCommentVote DeleteMePostComment EditMeComment GetMePostCommentsVotes NewMePostCommentVote GetProjectPostComment EditProjectPostComment DeleteProjectPostComment GetProjectPostCommentsVotes NewProjectPostCommentVote GetMePostComment GetUserPostCommentReactions NewUserPostCommentReaction DeleteUserPostCommentReaction GetUserPostCommentRevisions GetMePostCommentReactions NewMePostCommentReaction DeleteMePostCommentReaction GetMePostCommentRevisions GetProjectPostCommentReactions NewProjectPostCommentReaction DeleteProjectPostCommentReaction GetProjectPostCommentRevisions
type CommentID struct {
	// a Cid is the Comment ID
	//
	// in: path
	// required: true
	Cid uint64 `json:"cid"`
}

// PmID is the ID of the PM
//
// swagger:parameters GetMePm EditMePm DeleteMePm GetMePmVotes NewMePmVote GetMePmReactions NewMePmReaction DeleteMePmReaction
type PmID struct {
	// a PMID is the ID of the PM
	//
	// in:path
	// required:true
	Pmid uint64 `json:"pmid"`
}

// OtherID is the ID of the other user
//
// swagger:parameters getMeConversation DeleteMePms GetMePm NewMePm EditMePm DeleteMePm GetMePmVotes NewMePmVote GetMePmReactions NewMePmReaction DeleteMePmReaction
type OtherID struct {
	// Other is the ID of the other user
	//
	// in:path
	// required:true
	Other uint64 `json:"other"`
}

// DeviceToken is the push notification token of a device
//
// swagger:parameters DeleteMeDevices
type DeviceToken struct {
	// Token is the push notification token of the device
	//
	// in: path
	// required: true
	Token string `json:"token"`
}

// ListPage are the parameters of the lists of users and of projects (Page)
//
// swagger:parameters GetUserFriends GetUserFollowers GetUserFollowing GetProjectFollowing GetWhitelist GetWhitelisting GetBlacklist GetBlacklisting GetMeFriends GetMeFollowers GetMeFollowing GetMeProjectFollowing getMeWhitelist getMeWhitelisted getMeBlacklist getMeBlacklisting getProjectMembers getProjectFollowers
type ListPage struct {
	// n is the most elements to return, up to 100, in the order of their ids. Without it, the
	// whole list.
	//
	// in: query
	N int `json:"n"`
	// offset is how many elements to skip, with n: a page shorter than n is the last
	//
	// in: query
	Offset int `json:"offset"`
}
