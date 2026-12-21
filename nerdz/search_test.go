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

package nerdz_test

import (
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

func newTestUser(t *testing.T, id uint64) *nerdz.User {
	t.Helper()
	user, err := nerdz.NewUser(id)
	if err != nil {
		t.Fatalf("NewUser(%d): %s", id, err)
	}
	return user
}

// findResult returns the result of the post hpid of type postType, or nil
func findResult(results []nerdz.SearchResult, postType uint8, hpid uint64) *nerdz.SearchResult {
	for i := range results {
		if results[i].Type == postType && results[i].Hpid == hpid {
			return &results[i]
		}
	}
	return nil
}

func TestSearchPostsInComments(t *testing.T) {
	// users that the other tests do not use to comment: the flood control of the database
	mitchell, winter, ananas := newTestUser(t, 3), newTestUser(t, 10), newTestUser(t, 6)
	blacklisted := newTestUser(t, 5) // in my blacklist

	// a post of mitchell, in English, with comments of winter, of MegaNerchia (blacklisted by
	// me) and of Ananas
	post := nerdz.UserPost{}
	post.Message = "A post about music"
	post.Lang = "en"
	if err := mitchell.Add(&post); err != nil {
		t.Fatalf("Add post: %s", err)
	}
	defer func() { _ = mitchell.Delete(&post) }()

	comment := nerdz.UserPostComment{Hpid: post.Hpid, Message: "The xylophonists played all night"}
	comment.Lang = "it"
	if err := winter.Add(&comment); err != nil {
		t.Fatalf("Add comment: %s", err)
	}
	hidden := nerdz.UserPostComment{Hpid: post.Hpid, Message: "quokkaword is here"}
	if err := blacklisted.Add(&hidden); err != nil {
		t.Fatalf("Add comment of blacklisted: %s", err)
	}
	tagged := nerdz.UserPostComment{Hpid: post.Hpid, Message: "look #searchtagx here"}
	if err := ananas.Add(&tagged); err != nil {
		t.Fatalf("Add comment with hashtag: %s", err)
	}

	// the comment has the language of the post, whatever was sent
	if stored, err := nerdz.NewUserPostComment(comment.Hcid); err != nil || stored.Lang != "en" {
		t.Fatalf("the comment should have the language of the post (en), got %+v, %v", stored, err)
	}

	for _, q := range []string{
		"xylophonist",    // a word of the comment, stemmed (english)
		"lophonists pla", // part of the comment, as written
		"XYLOPHONISTS",   // case ignored
	} {
		results := me.SearchPosts(q, nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}})
		result := findResult(results, nerdz.UserPostID, post.Hpid)
		if result == nil {
			t.Fatalf("search %q: the post with the comment that matches should be found, got %+v", q, results)
		}
		if len(result.Comments) != 1 || result.Comments[0].ID() != comment.Hcid {
			t.Fatalf("search %q: the matched comment should be %d, got %+v", q, comment.Hcid, result.Comments)
		}
	}

	// the post itself matches: no matched comments
	results := me.SearchPosts("about music", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}})
	if result := findResult(results, nerdz.UserPostID, post.Hpid); result == nil || len(result.Comments) != 0 {
		t.Fatalf("the post that matches should be found, without comments, got %+v", result)
	}

	// the comments of the users in my blacklist are not read
	if results := me.SearchPosts("quokkaword", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}}); findResult(results, nerdz.UserPostID, post.Hpid) != nil {
		t.Fatalf("a comment of a blacklisted user should not match, got %+v", results)
	}
	if results := winter.SearchPosts("quokkaword", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}}); findResult(results, nerdz.UserPostID, post.Hpid) == nil {
		t.Fatalf("for who does not blacklist the author, the comment should match, got %+v", results)
	}

	// a hashtag in a comment: the post is tagged, the comment is the matched one
	results = me.SearchPosts("#searchtagx", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}})
	result := findResult(results, nerdz.UserPostID, post.Hpid)
	if result == nil || len(result.Comments) != 1 || result.Comments[0].ID() != tagged.Hcid {
		t.Fatalf("the post tagged in a comment should be found with the comment %d, got %+v", tagged.Hcid, result)
	}

	// relevance: found, and the pages by offset
	results = me.SearchPosts("xylophonist", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}, Relevance: true})
	if findResult(results, nerdz.UserPostID, post.Hpid) == nil {
		t.Fatalf("relevance: the post should be found, got %+v", results)
	}
	if results := me.SearchPosts("xylophonist", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}, Relevance: true, Offset: len(results)}); len(results) != 0 {
		t.Fatalf("relevance: the next page should be empty, got %+v", results)
	}

	// the post changes language: its comments too
	post.Lang = "de"
	if err := mitchell.Edit(&post); err != nil {
		t.Fatalf("Edit post: %s", err)
	}
	if stored, err := nerdz.NewUserPostComment(comment.Hcid); err != nil || stored.Lang != "de" {
		t.Fatalf("the comment should follow the language of the post (de), got %+v, %v", stored, err)
	}
}

func TestSearchPostsInProjectComments(t *testing.T) {
	project, err := nerdz.NewProject(1)
	if err != nil {
		t.Fatalf("NewProject: %s", err)
	}
	posts := *project.Postlist(nerdz.PostlistOptions{N: 1})
	if len(posts) == 0 {
		t.Fatal("project 1 should have posts")
	}
	projectPost := posts[0].(*nerdz.ProjectPost)

	mcelloni := newTestUser(t, 14) // the other tests do not use it to comment: flood control
	comment := nerdz.ProjectPostComment{Hpid: projectPost.Hpid, Message: "a zanzibarian comment"}
	if err := mcelloni.Add(&comment); err != nil {
		t.Fatalf("Add project comment: %s", err)
	}
	defer func() { _ = mcelloni.Delete(&comment) }()

	results := me.SearchPosts("zanzibarian", nerdz.SearchOptions{PostlistOptions: nerdz.PostlistOptions{N: 20}})
	result := findResult(results, nerdz.ProjectPostID, projectPost.Hpid)
	if result == nil || len(result.Comments) != 1 || result.Comments[0].ID() != comment.Hcid {
		t.Fatalf("the project post should be found with the comment %d, got %+v", comment.Hcid, result)
	}
}

// A member of a project does not see the posts of the other projects that are not visible
func TestHomeHiddenProjects(t *testing.T) {
	member := newTestUser(t, 15) // a member of project 1 only
	owner := newTestUser(t, 12)  // the owner of project 5
	db := nerdz.Db().DB()
	if _, err := db.Exec(`UPDATE groups SET visible = false WHERE counter = 5`); err != nil {
		t.Fatalf("hide project 5: %s", err)
	}
	defer func() { _, _ = db.Exec(`UPDATE groups SET visible = true WHERE counter = 5`) }()

	post := nerdz.ProjectPost{}
	post.To = 5
	post.Message = "a post of a hidden project"
	if err := owner.Add(&post); err != nil {
		t.Fatalf("Add project post: %s", err)
	}
	defer func() { _ = owner.Delete(&post) }()

	inHome := func(user *nerdz.User) bool {
		for _, message := range *user.Home(nerdz.PostlistOptions{N: 20}) {
			if message.Type == nerdz.ProjectPostID && message.Hpid == post.Hpid {
				return true
			}
		}
		return false
	}
	if inHome(member) {
		t.Fatalf("the post %d of the hidden project 5 should not be in the home of a member of another project", post.Hpid)
	}
	if !inHome(owner) {
		t.Fatalf("the owner of the hidden project 5 should see its post %d in the home", post.Hpid)
	}
}
