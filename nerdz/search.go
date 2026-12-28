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

package nerdz

import (
	"regexp"
	"strings"
	"time"

	"github.com/galeone/igor"
	"github.com/labstack/gommon/log"
	"github.com/lib/pq"
)

// likePattern escapes the LIKE wildcards in s
func likePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// SearchUsers returns at most n users whose username starts with q, or whose
// name and surname contain q. Exact matches come first.
func (user *User) SearchUsers(q string, n int) []*User {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	p := likePattern(q)
	var ret []*User
	for _, other := range Users(directoryIDs(`SELECT counter FROM users
        WHERE (username ILIKE $1 || '%' OR (name || ' ' || surname) ILIKE '%' || $1 || '%')
            AND NOT EXISTS (SELECT 1 FROM blacklist WHERE "from" = users.counter AND "to" = $4)
        ORDER BY lower(username) = lower($2) DESC, username ILIKE $1 || '%' DESC, last DESC
        LIMIT $3`, p, q, n, user.ID())) {
		if user.CanSee(other) {
			ret = append(ret, other)
		}
	}
	return ret
}

// SearchProjects returns at most n projects whose name contains q (prefix matches first)
func (user *User) SearchProjects(q string, n int) []*Project {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	p := likePattern(q)
	var ret []*Project
	for _, project := range Projects(directoryIDs(`SELECT counter FROM groups
        WHERE (name ILIKE '%' || $1 || '%' OR description ILIKE '%' || $1 || '%')
            AND (visible OR EXISTS (SELECT 1 FROM groups_owners WHERE "to" = groups.counter AND "from" = $4)
                OR EXISTS (SELECT 1 FROM groups_members WHERE "to" = groups.counter AND "from" = $4))
        ORDER BY lower(name) = lower($2) DESC, name ILIKE $1 || '%' DESC, name ILIKE '%' || $1 || '%' DESC, name
        LIMIT $3`, p, q, n, user.ID())) {
		if user.CanSee(project) {
			ret = append(ret, project)
		}
	}
	return ret
}

// MaxMatchedComments is the most comments that SearchPosts returns with a post
const MaxMatchedComments = 5

// SearchOptions are the options of SearchPosts
type SearchOptions struct {
	PostlistOptions
	// Hashtag: q is a hashtag (it is, when it starts with #)
	Hashtag bool
	// Relevance orders the posts by relevance, the newest first among the equal ones, and not
	// by time. The pages are then Offset, not Older and Newer (ignored).
	Relevance bool
	Offset    int
}

// SearchResult is a post that matched a search, with its comments that matched
type SearchResult struct {
	Message
	// Comments are the comments that matched (at most MaxMatchedComments, oldest first):
	// a post matches when its comments do.
	Comments []ExistingComment
}

// hashtagPattern is a valid hashtag, without #: the hashtag function of the database
var hashtagPattern = regexp.MustCompile(`^[\p{L}\p{N}_]{1,44}$`)

// SearchPosts returns the posts the user can see that match q, or that have comments that match q:
// their words match the words of q (full text search, in the language of the post: the
// language of its comments) or they contain q as written, case ignored. The comments written
// by the users in the blacklist are not read.
// When q starts with # (or options.Hashtag is true) the posts tagged with q are returned: a
// hashtag in a comment tags the post.
// Pagination works like Home (options.Older, options.OlderModel), or with options.Offset when
// options.Relevance.
func (user *User) SearchPosts(q string, options SearchOptions) []SearchResult {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	hashtag := options.Hashtag || strings.HasPrefix(q, "#")
	var query *igor.Database
	if hashtag {
		tag := "#" + strings.TrimLeft(q, "#")
		query = user.homeQuery().Where(`CASE type
            WHEN 1 THEN hpid IN (SELECT u_hpid FROM posts_classification WHERE u_hpid IS NOT NULL AND lower(tag) = lower(?))
            ELSE hpid IN (SELECT g_hpid FROM posts_classification WHERE g_hpid IS NOT NULL AND lower(tag) = lower(?))
            END`, tag, tag)
		options.Relevance = false
	} else {
		// matches: the posts that match, with their best rank (search_matches, 010_search.sql)
		query = user.homeConditions(Db().
			CTE(`WITH blist AS (SELECT "to" FROM blacklist WHERE "from" = ?),
            matches AS (SELECT type AS mtype, hpid AS mhpid, max(rank) AS mrank FROM search_matches(?, ?, ?) GROUP BY 1, 2)`,
				user.ID(), q, user.ID(), options.Relevance).
			Table(Message{}.TableName()).
			Joins(`JOIN matches ON matches.mtype = messages.type AND matches.mhpid = messages.hpid`))
		if options.Relevance {
			query = query.Order("mrank DESC, time DESC")
		} else {
			query = query.Order("time DESC")
		}
	}
	postlist := options.PostlistOptions
	postlist.Model = Message{}
	if options.Relevance {
		postlist.Older, postlist.Newer = 0, 0
		if options.Offset > 0 {
			query = query.Offset(options.Offset)
		}
	}
	query = postlistQueryBuilder(query, postlist, user)
	var posts []Message
	if err := query.Scan(&posts); err != nil {
		logScan("SearchPosts", err)
		return nil
	}
	results := make([]SearchResult, len(posts))
	for i := range posts {
		results[i].Message = posts[i]
	}
	user.matchedComments(results, q, hashtag)
	return results
}

// matchedComments fills the Comments of results: the comments that match q (as in search_matches),
// or that have the hashtag q
func (user *User) matchedComments(results []SearchResult, q string, hashtag bool) {
	condition := `(search_vector(lang, message) @@ search_query($3) OR message ILIKE search_pattern($3))`
	if hashtag {
		tag := strings.TrimLeft(q, "#")
		if !hashtagPattern.MatchString(tag) {
			return
		}
		// the tag is letters, digits and _: nothing to escape
		condition = `message ~* $3`
		q = `(^|[^[:alnum:]_])#` + tag + `([^[:alnum:]_]|$)`
	}
	for _, postType := range []uint8{UserPostID, ProjectPostID} {
		var hpids []uint64
		index := map[uint64]int{}
		for i, result := range results {
			if result.Type == postType {
				hpids = append(hpids, result.Hpid)
				index[result.Hpid] = i
			}
		}
		if len(hpids) == 0 {
			continue
		}
		table := UserPostComment{}.TableName()
		if postType == ProjectPostID {
			table = ProjectPostComment{}.TableName()
		}
		rows, err := Db().DB().Query(`SELECT hcid, hpid FROM `+table+`
            WHERE hpid = ANY($1) AND "from" NOT IN (SELECT "to" FROM blacklist WHERE "from" = $2) AND `+condition+`
            ORDER BY hcid`, pq.Array(hpids), user.ID(), q)
		if err != nil {
			log.Errorf("(SearchPosts) matched comments: %s", err)
			continue
		}
		// the comments are read after the rows: a query while they are open needs another
		// connection of the pool, that may not come (nerdz.init)
		matched := map[uint64][]uint64{}
		for rows.Next() {
			var hcid, hpid uint64
			if rows.Scan(&hcid, &hpid) == nil && len(matched[hpid]) < MaxMatchedComments {
				matched[hpid] = append(matched[hpid], hcid)
			}
		}
		if err := rows.Err(); err != nil {
			log.Errorf("(SearchPosts) matched comments: %s", err)
		}
		_ = rows.Close()
		for _, hpid := range hpids {
			results[index[hpid]].addComments(postType, matched[hpid])
		}
	}
}

// addComments adds to the result, a post of type postType, its comments hcids
func (result *SearchResult) addComments(postType uint8, hcids []uint64) {
	for _, hcid := range hcids {
		var comment ExistingComment
		var err error
		if postType == UserPostID {
			comment, err = NewUserPostComment(hcid)
		} else {
			comment, err = NewProjectPostComment(hcid)
		}
		if err == nil {
			result.Comments = append(result.Comments, comment)
		}
	}
}

// Bookmarks returns at most n posts bookmarked by the user, bookmarked before the
// specified time (if not nil), the last bookmarked first.
func (user *User) Bookmarks(n int, before *time.Time) ([]ExistingPost, []time.Time, error) {
	if n <= 0 || n > int(MaxPosts) {
		n = int(MaxPosts)
	}
	var beforeArg interface{}
	if before != nil {
		beforeArg = *before
	}
	// not the posts the user can no longer see (CanSee)
	rows, err := Db().DB().Query(`SELECT b.hpid, b."time", 1 AS type FROM bookmarks b JOIN posts p ON p.hpid = b.hpid
        WHERE b."from" = $1 AND ($2::timestamp IS NULL OR b."time" < $2)
        AND NOT EXISTS (SELECT 1 FROM blacklist l WHERE l."from" = p."to" AND l."to" = $1)
        UNION ALL
        SELECT b.hpid, b."time", 0 AS type FROM groups_bookmarks b JOIN groups_posts p ON p.hpid = b.hpid
        JOIN groups g ON g.counter = p."to"
        WHERE b."from" = $1 AND ($2::timestamp IS NULL OR b."time" < $2)
        AND (g.visible OR EXISTS (SELECT 1 FROM groups_owners o WHERE o."to" = g.counter AND o."from" = $1)
            OR EXISTS (SELECT 1 FROM groups_members m WHERE m."to" = g.counter AND m."from" = $1))
        ORDER BY "time" DESC LIMIT $3`, user.ID(), beforeArg, n)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()
	type bookmark struct {
		hpid uint64
		when time.Time
		t    uint8
	}
	var bookmarks []bookmark
	for rows.Next() {
		var b bookmark
		if err = rows.Scan(&b.hpid, &b.when, &b.t); err != nil {
			return nil, nil, err
		}
		bookmarks = append(bookmarks, b)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	// the posts after the rows, as in matchedComments
	var posts []ExistingPost
	var times []time.Time
	for _, b := range bookmarks {
		var post ExistingPost
		if b.t == UserPostID {
			post, err = NewUserPost(b.hpid)
		} else {
			post, err = NewProjectPost(b.hpid)
		}
		if err != nil {
			continue
		}
		posts = append(posts, post)
		times = append(times, b.when)
	}
	return posts, times, nil
}
