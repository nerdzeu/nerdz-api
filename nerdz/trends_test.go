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
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// trendMessages makes every message different: the same one twice in a row is flood
var trendMessages int

func trendMessage() string {
	trendMessages++
	return fmt.Sprintf("trend %d", trendMessages)
}

// trendPost adds a post of from without hashtags, deleted with its hashtags when the test ends
func trendPost(t *testing.T, from uint64) uint64 {
	t.Helper()
	id := insertID(t, `INSERT INTO posts("from", "to", message) VALUES ($1, $1, $2) RETURNING hpid`, from, trendMessage())
	deleteAtEnd(t, "posts", "hpid", id)
	return id
}

// useTag records that from used tag in the post hpid, days ago
func useTag(t *testing.T, hpid, from uint64, tag string, days float64) {
	t.Helper()
	insertID(t, `INSERT INTO posts_classification(u_hpid, "from", tag, "time")
		VALUES ($1, $2, $3, (now() AT TIME ZONE 'utc') - $4 * interval '1 day') RETURNING id`, hpid, from, tag, days)
}

// commentPost adds a comment of from to the post hpid, days ago
func commentPost(t *testing.T, hpid, from uint64, days float64) {
	t.Helper()
	insertID(t, `INSERT INTO comments("from", "to", hpid, message, "time")
		SELECT $2, p."to", p.hpid, $4, (now() AT TIME ZONE 'utc') - $3 * interval '1 day'
		FROM posts p WHERE p.hpid = $1 RETURNING hcid`, hpid, from, days, trendMessage())
}

func votePost(t *testing.T, hpid, from uint64, vote int) {
	t.Helper()
	insertID(t, `INSERT INTO thumbs(hpid, "from", "to", vote)
		SELECT p.hpid, $2, p."to", $3 FROM posts p WHERE p.hpid = $1 RETURNING counter`, hpid, from, vote)
}

// trendScore is the score of tag, 0 when it is not a trend
func trendScore(t *testing.T, tag string) (score float64) {
	t.Helper()
	if err := nerdz.Db().DB().QueryRow(`SELECT coalesce(sum(score), 0) FROM trends(1000) WHERE tag = $1`, tag).Scan(&score); err != nil {
		t.Fatal(err)
	}
	return score
}

func wantScore(t *testing.T, tag string, want float64) {
	t.Helper()
	if got := trendScore(t, tag); math.Abs(got-want) > 0.001 {
		t.Errorf("%s: score %f, want %f", tag, got, want)
	}
}

// The value of a use halves every 30 days, and an old hashtag is not a trend until it is used again
func TestTrendsDecay(t *testing.T) {
	noFloodLimits(t)
	a, b := newTestUser(t, 11).ID(), newTestUser(t, 12).ID()
	useTag(t, trendPost(t, a), a, "#TrendNow", 0)
	useTag(t, trendPost(t, a), a, "#trendmonth", 30)
	useTag(t, trendPost(t, a), a, "#trendold", 150)
	wantScore(t, "#trendnow", math.Log(2))
	wantScore(t, "#trendmonth", math.Log(1.5))
	wantScore(t, "#trendold", 0)
	useTag(t, trendPost(t, b), b, "#trendold", 0)
	if trendScore(t, "#trendold") < math.Log(2) {
		t.Error("a hashtag used again is not a trend")
	}
}

// Two people are worth more than one who writes as much alone
func TestTrendsManyPeople(t *testing.T) {
	noFloodLimits(t)
	a, b := newTestUser(t, 11).ID(), newTestUser(t, 12).ID()
	for range 2 {
		useTag(t, trendPost(t, a), a, "#trendalone", 0)
	}
	useTag(t, trendPost(t, a), a, "#trendtwo", 0)
	useTag(t, trendPost(t, b), b, "#trendtwo", 0)
	wantScore(t, "#trendalone", math.Log(3))
	wantScore(t, "#trendtwo", 2*math.Log(2))

	// the same hashtag again in the same post, in another case, is one use
	post := trendPost(t, a)
	useTag(t, post, a, "#trendsame", 0)
	useTag(t, post, a, "#TrendSame", 0)
	wantScore(t, "#trendsame", math.Log(2))
}

// The comments count after the hashtag only: it takes nothing from the past of a post
func TestTrendsComments(t *testing.T) {
	noFloodLimits(t)
	a, b := newTestUser(t, 11).ID(), newTestUser(t, 12).ID()
	post := trendPost(t, a)
	commentPost(t, post, b, 2)
	useTag(t, post, a, "#trendtalk", 1)
	alone := math.Log(1 + math.Pow(0.5, 1.0/30))
	wantScore(t, "#trendtalk", alone)
	commentPost(t, post, b, 0)
	wantScore(t, "#trendtalk", alone+math.Log(1.3))
}

// The negative votes lower the score of their post, not of the others with the hashtag
func TestTrendsVotes(t *testing.T) {
	noFloodLimits(t)
	a, b, c := newTestUser(t, 11).ID(), newTestUser(t, 12).ID(), newTestUser(t, 13).ID()
	good, bad := trendPost(t, a), trendPost(t, b)
	useTag(t, good, a, "#trendvotes", 0)
	useTag(t, bad, b, "#trendvotes", 0)
	votePost(t, bad, a, -1)
	votePost(t, bad, c, -1)
	wantScore(t, "#trendvotes", math.Log(2)+math.Log(1.5))
	votePost(t, good, c, 1)
	wantScore(t, "#trendvotes", math.Log(2)+math.Log(1.5))
}

// The hashtags of a hidden project are not shown to everyone
func TestTrendsHiddenProject(t *testing.T) {
	noFloodLimits(t)
	owner := newTestUser(t, 12)
	for _, visible := range []bool{false, true} {
		name, tag, want := "trends hidden", "#trendhidden", 0.0
		if visible {
			name, tag, want = "trends visible", "#trendvisible", math.Log(2)
		}
		project := newTestProject(t, 12, name, visible)
		post := nerdz.ProjectPost{}
		post.To, post.Message = project.ID(), tag
		if err := owner.Add(&post); err != nil {
			t.Fatal(err)
		}
		wantScore(t, tag, want)
	}
}

// userHashtags are the hashtags of user as a guest, or who is logged in, sees them: "tag posts"
func userHashtags(t *testing.T, user uint64, guest bool) (ret []string) {
	t.Helper()
	rows, err := nerdz.Db().DB().Query(`SELECT tag || ' ' || posts FROM user_hashtags($1, $2, 1000) WHERE tag LIKE '#mine%'`, user, guest)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		ret = append(ret, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ret
}

// The hashtags of a user: the most used first, counted once for each post, of that user only
func TestUserHashtags(t *testing.T) {
	noFloodLimits(t)
	a, b := newTestUser(t, 11).ID(), newTestUser(t, 12).ID()
	first, second := trendPost(t, a), trendPost(t, b)
	useTag(t, first, a, "#mineonce", 0)
	useTag(t, first, a, "#mineoften", 400)
	useTag(t, first, a, "#MineOften", 0)
	useTag(t, second, a, "#mineoften", 300)
	useTag(t, second, b, "#mineother", 0)
	if got := userHashtags(t, a, false); !slices.Equal(got, []string{"#mineoften 2", "#mineonce 1"}) {
		t.Errorf("hashtags: %v", got)
	}

	// a private board: for who is logged in only
	if _, err := nerdz.Db().DB().Exec(`UPDATE users SET private = true WHERE counter = $1`, b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = nerdz.Db().DB().Exec(`UPDATE users SET private = false WHERE counter = $1`, b) })
	if got := userHashtags(t, a, true); !slices.Equal(got, []string{"#mineoften 1", "#mineonce 1"}) {
		t.Errorf("hashtags for a guest: %v", got)
	}
}

// The hashtags used in a hidden project don't tell that the user is in it
func TestUserHashtagsHiddenProject(t *testing.T) {
	noFloodLimits(t)
	owner := newTestUser(t, 12)
	project := newTestProject(t, 12, "mine hidden", false)
	post := nerdz.ProjectPost{}
	post.To, post.Message = project.ID(), "#minehidden"
	if err := owner.Add(&post); err != nil {
		t.Fatal(err)
	}
	if got := userHashtags(t, owner.ID(), false); len(got) != 0 {
		t.Errorf("hashtags: %v", got)
	}
}
