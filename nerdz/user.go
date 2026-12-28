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
	"database/sql"
	"errors"
	"fmt"
	"github.com/galeone/igor"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/nerdzeu/nerdz-api/utils"
)

// NewUser returns the user with the specified id
func NewUser(id uint64) (*User, error) {
	return NewUserWhere(&User{Counter: id})
}

// NewUserWhere returns the first user that matches the description
func NewUserWhere(description *User) (user *User, e error) {
	user = new(User)
	if e = Db().Where(description).Scan(user); e != nil {
		return
	}

	if e = Db().First(&user.Profile, user.ID()); e != nil {
		return
	}

	return
}

// Login initializes a User struct if login (id | email | username) and password are correct
func Login(login, password string) (*User, error) {
	var email *mail.Address
	var username string
	var id uint64
	var e error

	if email, e = mail.ParseAddress(login); e == nil { // is a mail
		if e = Db().Model(User{}).Select("username").Where(&User{Email: email.Address}).Scan(&username); e != nil {
			return nil, e
		}
	} else if id, e = strconv.ParseUint(login, 10, 64); e == nil { // if login the user ID
		if e = Db().Model(User{}).Select("username").Where(&User{Counter: id}).Scan(&username); e != nil {
			return nil, e
		}
	} else { // otherwise is the username
		username = login
	}

	var logged bool
	var counter uint64

	if e = Db().Model(User{}).Select("login(?, ?) AS logged, counter", username, password).Where("LOWER(username) = ?", username).Scan(&logged, &counter); e != nil {
		return nil, e
	}

	if !logged {
		return nil, errors.New("wrong username or password")
	}

	return NewUser(counter)
}

// Begin *Numeric* Methods

// NumericBlacklist returns a slice containing the counters (IDs) of blacklisted user
func (user *User) NumericBlacklist() (blacklist []uint64) {
	_ = Db().Model(Blacklist{}).Where(&Blacklist{From: user.ID()}).Pluck(`"to"`, &blacklist)
	return
}

// NumericBlacklisting returns a slice  containing the IDs of users that puts user (*User) in their blacklist
func (user *User) NumericBlacklisting() (blacklist []uint64) {
	_ = Db().Model(Blacklist{}).Where(&Blacklist{To: user.ID()}).Pluck(`"from"`, &blacklist)
	return
}

// NumericFollowers returns a slice containing the IDs of User that are user's followers
func (user *User) NumericFollowers() (followers []uint64) {
	_ = Db().Model(UserFollower{}).Where(UserFollower{To: user.ID()}).Pluck(`"from"`, &followers)
	return
}

// NumericUserFollowing returns a slice containing the IDs of User that user (User *) is following
func (user *User) NumericUserFollowing() (following []uint64) {
	_ = Db().Model(UserFollower{}).Where(&UserFollower{From: user.ID()}).Pluck(`"to"`, &following)
	return
}

// NumericProjectFollowing returns a slice containing the IDs of Project that user (User *) is following
func (user *User) NumericProjectFollowing() (following []uint64) {
	_ = Db().Model(ProjectFollower{}).Where(&ProjectFollower{From: user.ID()}).Pluck(`"to"`, &following)
	return
}

// NumericFriends returns a slice containing the IDs of Users that are user's friends (follows each other)
func (user *User) NumericFriends() (friends []uint64) {
	_ = Db().Raw(`SELECT "to" FROM (
		select "to" from followers where "from" = ?) as f
		inner join
		(select "from" from followers where "to" = ?) as e
		on f.to = e.from
		inner join users u on u.counter = f.to`, user.ID(), user.ID()).Scan(&friends)
	return
}

// NumericWhitelist returns a slice containing the IDs of users that are in user whitelist
func (user *User) NumericWhitelist() []uint64 {
	var whitelist []uint64
	_ = Db().Model(Whitelist{}).Where(Whitelist{From: user.ID()}).Pluck(`"to"`, &whitelist)
	return append(whitelist, user.ID())
}

// NumericWhitelisting returns a slice containing thr IDs of users that whitelisted the user
func (user *User) NumericWhitelisting() (whitelisting []uint64) {
	_ = Db().Model(Whitelist{}).Where(Whitelist{To: user.ID()}).Pluck(`"from"`, &whitelisting)
	return
}

// NumericProjects returns a slice containing the IDs of the projects owned by user
func (user *User) NumericProjects() (projects []uint64) {
	_ = Db().Model(ProjectOwner{}).Where(ProjectOwner{From: user.ID()}).Pluck(`"to"`, &projects)
	return
}

// End *Numeric* Methods

// Interests returns a []string of user interests
func (user *User) Interests() (interests []string) {
	_ = Db().Model(Interest{}).Where(Interest{From: user.ID()}).Pluck(`"value"`, &interests)
	return
}

// PersonalInfo returns a *PersonalInfo struct
func (user *User) PersonalInfo() *PersonalInfo {
	online, devices := user.online()
	return &PersonalInfo{
		Username:  user.Username,
		IsOnline:  online,
		Devices:   devices,
		Nation:    user.Lang,
		Timezone:  user.Timezone,
		Name:      user.Name,
		Surname:   user.Surname,
		Birthday:  user.BirthDate,
		Gravatar:  user.Image(),
		Interests: user.Interests(),
		Quotes:    strings.Split(user.Profile.Quotes, "\n"),
		Biography: user.Profile.Biography}
}

// avatarName is what users.avatar can be: the id of a file of the media host, or "avatar", the
// name of its default picture
var avatarName = regexp.MustCompile(`^([0-9A-Za-z]{7}|avatar)$`)

// Image returns the profile picture of the user: the one on the media host (nerdzeu/nerdz-media),
// that the user set there, or the default one when they removed it; the one of Gravatar for who
// never set any, and without Configuration.MediaURL. On the media host the picture is a square
// WebP at 64, 128 and 256 pixels, <MediaURL>/<name>.<side>.webp: this is the largest, a client
// can ask for a smaller one by changing the side.
func (user *User) Image() *url.URL {
	if base := strings.TrimRight(Configuration.MediaURL, "/"); base != "" && avatarName.MatchString(user.Avatar) {
		if image, err := url.Parse(base + "/" + user.Avatar + ".256.webp"); err == nil {
			return image
		}
	}
	return utils.Gravatar(user.Email)
}

// ContactInfo returns a *ContactInfo struct
func (user *User) ContactInfo() *ContactInfo {
	// Errors should never occurs, since values are stored in db after have been controlled
	telegram, _ := url.Parse(user.Profile.Telegram)
	website, _ := url.Parse(user.Profile.Website)
	github, _ := url.Parse(user.Profile.Github)
	facebook, _ := url.Parse(user.Profile.Facebook)
	twitter, _ := url.Parse(user.Profile.Twitter)

	return &ContactInfo{
		Website:  website,
		GitHub:   github,
		Skype:    user.Profile.Skype,
		Jabber:   user.Profile.Jabber,
		Telegram: telegram,
		Facebook: facebook,
		Twitter:  twitter,
		Steam:    user.Profile.Steam}
}

// BoardInfo returns a *BoardInfo struct
func (user *User) BoardInfo() *BoardInfo {
	defaultTemplate := Template{
		Name:   Configuration.Templates[user.Profile.Template],
		Number: user.Profile.Template}

	mobileTemplate := Template{
		Name:   Configuration.Templates[user.Profile.MobileTemplate],
		Number: user.Profile.MobileTemplate}

	return &BoardInfo{
		Language:       user.BoardLang,
		Template:       &defaultTemplate,
		MobileTemplate: &mobileTemplate,
		Dateformat:     user.Profile.Dateformat,
		IsClosed:       user.Profile.Closed,
		Private:        user.Private,
		Whitelist:      user.Whitelist()}
}

// Whitelist returns a slice of users that are in the user whitelist
func (user *User) Whitelist() []*User {
	return Users(user.NumericWhitelist())
}

// Whitelisting returns a slice of users that whitelisted the user
func (user *User) Whitelisting() []*User {
	return Users(user.NumericWhitelisting())
}

// Followers returns a slice of User that are user's followers
func (user *User) Followers() []*User {
	return Users(user.NumericFollowers())
}

// UserFollowing returns a slice of User that user (User *) is following
func (user *User) UserFollowing() []*User {
	return Users(user.NumericUserFollowing())
}

// ProjectFollowing returns a slice of Project that user (User *) is following
func (user *User) ProjectFollowing() []*Project {
	return Projects(user.NumericProjectFollowing())
}

// Blacklist returns a slice of users that user (*Project) put in his blacklist
func (user *User) Blacklist() []*User {
	return Users(user.NumericBlacklist())
}

// Blacklisting returns a slice of users that puts user (*User) in their blacklist
func (user *User) Blacklisting() []*User {
	return Users(user.NumericBlacklisting())
}

// Projects returns a slice of projects owned by the user
func (user *User) Projects() []*Project {
	return Projects(user.NumericProjects())
}

// ProjectHome returns a slice of ProjectPost selected by options
func (user *User) ProjectHome(options PostlistOptions) *[]ProjectPost {
	var projectPost ProjectPost

	query := Db().Model(projectPost).Order("hpid DESC")
	query = projectPostlistConditions(query, user)

	options.Model = projectPost
	query = postlistQueryBuilder(query, options, user)

	var projectPosts []ProjectPost
	logScan("Postlist", query.Scan(&projectPosts))

	return &projectPosts
}

// UserHome returns a slice of UserPost specified by options
func (user *User) UserHome(options PostlistOptions) *[]UserPost {
	var userPost UserPost

	query := Db().Model(userPost).Order("hpid DESC")
	query = query.Where("("+UserPost{}.TableName()+`."to" NOT IN (SELECT "to" FROM blacklist WHERE "from" = ?))`, user.ID())
	query = query.Where("("+UserPost{}.TableName()+`."from" NOT IN (SELECT "to" FROM blacklist WHERE "from" = ?))`, user.ID())

	options.Model = userPost
	query = postlistQueryBuilder(query, options, user)

	var posts []UserPost
	logScan("UserHome", query.Scan(&posts))
	return &posts
}

// homeQuery returns the query of the posts (from users and projects) the user can see
func (user *User) homeQuery() *igor.Database {
	return user.homeConditions(Db().
		CTE(`WITH blist AS (SELECT "to" FROM blacklist WHERE "from" = ?)`, user.ID()). // WITH cte
		Table(Message{}.TableName())).                                                 // select * from messages
		Order("time DESC")
}

// homeConditions adds to query, a query on the messages view with the CTE blist (the blacklist
// of the user), the conditions of the messages the user can see in the home.
// The "to" of the subqueries is qualified: in groups_members and groups_owners "to" alone is
// their own column.
func (user *User) homeConditions(query *igor.Database) *igor.Database {
	return query.Where(`messages."from" NOT IN (SELECT * FROM blist) AND
		CASE messages.type
		WHEN 1 THEN messages."to" NOT IN (SELECT * FROM blist)
		ELSE ( -- groups conditions
			TRUE IN (SELECT visible FROM groups g WHERE g.counter = messages."to")
			OR
			(? IN (
				SELECT "from" FROM groups_members gm WHERE gm."to" = messages."to"
				UNION ALL
				SELECT "from" FROM groups_owners go WHERE go."to" = messages."to")
			)
		)
		END`, user.ID())
}

// Home returns a slice of Post representing the user home. Posts are
// filtered by specified options.
func (user *User) Home(options PostlistOptions) *[]Message {
	var message Message
	query := user.homeQuery()

	options.Model = message
	query = postlistQueryBuilder(query, options, user) // handle following, followers, language, newer, older, between...
	var posts []Message
	logScan("Home", query.Scan(&posts))
	return &posts
}

// Pms returns a slice of Pm, representing the list of the last messages exchanged with other users
func (user *User) Pms(otherUser uint64, options PmsOptions) (*[]Pm, error) {
	var pms []Pm

	query := Db().Model(Pm{}).Where(
		`(("from" = ? AND "to" = ?) OR ("from" = ? AND "to" = ?))`,
		user.ID(), otherUser, otherUser, user.ID())
	// build query in function of parameters
	query = pmsQueryBuilder(query, options)

	// an empty conversation is an empty list, not an error
	if e := query.Scan(&pms); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return &pms, e
	}
	return &pms, nil
}

// Vote express a positive/negative preference for a post or comment.
// Returns the vote if everything went ok
func (user *User) Vote(message existingMessage, vote int8) (Vote, error) {
	if vote > 0 {
		vote = 1
	} else if vote == 0 {
		vote = 0
	} else {
		vote = -1
	}

	// A vote is identified by the message and the voter: the triggers of the vote tables set
	// "to" to the author of the message (not to the owner of the board), and they turn the
	// insertion of a second vote into an update and of a 0 vote into a delete.
	var err error
	switch message := message.(type) {
	case *UserPost:
		dbVote := UserPostVote{Hpid: message.ID(), From: user.ID()}
		if vote == 0 {
			err = removeRelation(UserPostVote{}.TableName(), "hpid", user.ID(), message.ID())
		} else {
			if errors.Is(Db().Where(&dbVote).Scan(&dbVote), sql.ErrNoRows) {
				dbVote.Vote = vote
				err = Db().Create(&dbVote)
			} else {
				dbVote.Vote = vote
				err = Db().Updates(&dbVote)
			}
		}
		return &dbVote, err

	case *ProjectPost:
		dbVote := ProjectPostVote{Hpid: message.ID(), From: user.ID()}
		if vote == 0 {
			err = removeRelation(ProjectPostVote{}.TableName(), "hpid", user.ID(), message.ID())
		} else {
			if errors.Is(Db().Where(&dbVote).Scan(&dbVote), sql.ErrNoRows) {
				dbVote.Vote = vote
				err = Db().Create(&dbVote)
			} else {
				dbVote.Vote = vote
				err = Db().Updates(&dbVote)
			}
		}
		return &dbVote, err

	case *UserPostComment:
		dbVote := UserPostCommentVote{Hcid: message.Hcid, From: user.ID()}
		if vote == 0 {
			err = removeRelation(UserPostCommentVote{}.TableName(), "hcid", user.ID(), message.Hcid)
		} else {
			if errors.Is(Db().Where(&dbVote).Scan(&dbVote), sql.ErrNoRows) {
				dbVote.Vote = vote
				err = Db().Create(&dbVote)
			} else {
				dbVote.Vote = vote
				err = Db().Updates(&dbVote)
			}
		}
		return &dbVote, err

	case *ProjectPostComment:
		dbVote := ProjectPostCommentVote{Hcid: message.Hcid, From: user.ID()}
		if vote == 0 {
			err = removeRelation(ProjectPostCommentVote{}.TableName(), "hcid", user.ID(), message.Hcid)
		} else {
			if errors.Is(Db().Where(&dbVote).Scan(&dbVote), sql.ErrNoRows) {
				dbVote.Vote = vote
				err = Db().Create(&dbVote)
			} else {
				dbVote.Vote = vote
				err = Db().Updates(&dbVote)
			}
		}
		return &dbVote, err

	case *Pm:
		dbVote := PmVote{Pmid: message.Pmid, From: user.ID()}
		if vote == 0 {
			err = removeRelation(PmVote{}.TableName(), "pmid", user.ID(), message.Pmid)
		} else {
			if errors.Is(Db().Where(&dbVote).Scan(&dbVote), sql.ErrNoRows) {
				dbVote.Vote = vote
				err = Db().Create(&dbVote)
			} else {
				dbVote.Vote = vote
				err = Db().Updates(&dbVote)
			}
		}
		return &dbVote, err
	}

	return nil, fmt.Errorf("invalid parameter type: %s", reflect.TypeOf(message))
}

// Conversations returns all the private conversations done by the user
func (user *User) Conversations() (*[]Conversation, error) {
	// One row per conversation: the last message (with its real sender and recipient),
	// and to_read true when the conversation has messages to user still to be read.
	var convList []Conversation
	err := Db().Raw(`SELECT p."from", p."to", p.message AS last_message, p."time", c.unread AS to_read
	FROM (
		SELECT CASE WHEN "from" = ? THEN "to" ELSE "from" END AS other,
			MAX(pmid) AS last,
			bool_or("to" = ? AND to_read) AS unread
		FROM pms WHERE "from" = ? OR "to" = ?
		GROUP BY other
	) c
	INNER JOIN pms p ON p.pmid = c.last
	ORDER BY c.unread DESC, p."time" DESC`, user.ID(), user.ID(), user.ID(), user.ID()).Scan(&convList)
	// no conversations is an empty list, not an error
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return &convList, err
}

// DeleteConversation deletes the conversation of user with other user
func (user *User) DeleteConversation(other uint64) error {
	_, err := Db().DB().Exec(`DELETE FROM `+Pm{}.TableName()+` WHERE ("from" = $1 AND "to" = $2) OR ("from" = $2 AND "to" = $1)`, user.ID(), other)
	return err
}

//Implements Board interface

// Info returns a *info struct
func (user *User) Info() *Info {
	website, _ := url.Parse(user.Profile.Website)
	boardURL, _ := url.Parse(Configuration.NERDZHost)
	boardURL.Path = user.Username + "."

	return &Info{
		ID:          user.ID(),
		Owner:       nil,
		Name:        user.Name,
		Username:    user.Username,
		Website:     website,
		Image:       user.Image(),
		Closed:      user.Profile.Closed,
		BoardString: boardURL.String(),
		Type:        UserBoardID}
}

// Postlist returns the specified slice of post on the user board
func (user *User) Postlist(options PostlistOptions) *[]ExistingPost {
	users := User{}.TableName()
	var post UserPost

	query := Db().Model(UserPost{}).Order("hpid DESC").
		Joins("JOIN "+users+" ON "+users+".counter = "+post.TableName()+".to").
		Where(`"to" = ?`, user.ID())

	if options.Viewer != 0 {
		// as the website: nothing of the board of a blacklisted user, nor of who is blacklisted
		query = query.Where(post.TableName()+`."from" NOT IN (SELECT "to" FROM blacklist WHERE "from" = ?) AND `+
			post.TableName()+`."to" NOT IN (SELECT "to" FROM blacklist WHERE "from" = ?)`, options.Viewer, options.Viewer)
	}

	options.Model = post

	var userPosts []UserPost
	query = postlistQueryBuilder(query, options, user)
	logScan("User::Postlist", query.Scan(&userPosts))

	var retPosts []ExistingPost
	for _, p := range userPosts {
		userPost := p
		retPosts = append(retPosts, ExistingPost(&userPost))
	}

	return &retPosts
}

// User actions

// appendComment does what the website does with a new comment: when the last comment of the
// post is its author's and can still be edited, the new one is appended to it (consecutive
// comments of one author are one comment; the edit notifies like a new comment). It returns the
// comment appended to, or 0 when the message is a new comment. The same text as the last one,
// whoever wrote it, is refused as flood.
func appendComment(table string, hpid, from uint64, message string) (uint64, error) {
	var hcid, author uint64
	var last string
	var editable, closed bool
	err := Db().DB().QueryRow(
		`SELECT c.hcid, c."from", c.message, c.editable, p.closed FROM `+table+` c
		JOIN `+strings.TrimSuffix(table, "comments")+`posts p ON p.hpid = c.hpid
		WHERE c.hpid = $1 ORDER BY c.hcid DESC LIMIT 1`,
		hpid).Scan(&hcid, &author, &last, &editable, &closed)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	parts := strings.Split(last, "\n\n")
	if strings.TrimSpace(parts[len(parts)-1]) == strings.TrimSpace(message) {
		return 0, errors.New("FLOOD")
	}
	if author != from || !editable || closed {
		// a new comment: the database refuses it when the post is closed
		return 0, nil
	}
	if _, err = Db().DB().Exec(`UPDATE `+table+` SET message = message || E'\n\n' || $2 WHERE hcid = $1`, hcid, message); err != nil {
		return 0, err
	}
	return hcid, nil
}

// Add a newMessage
func (user *User) Add(message newMessage) error {
	switch message := message.(type) {
	case *UserPost:
		if message.To == 0 {
			message.To = user.ID()
		}
		if err := createMessage(message, user.ID(), message.To, user.expandQuotes(message.Text()), message.Language()); err != nil {
			return err
		}

		return Db().Create(message)

	case *ProjectPost:
		if err := createMessage(message, user.ID(), message.To, user.expandQuotes(message.Text()), message.Language()); err != nil {
			return err
		}

		return Db().Create(message)

	case *UserPostComment:
		if err := createMessage(message, user.ID(), message.Hpid, user.expandQuotes(message.Text()), message.Language()); err != nil {
			return err
		}
		hcid, err := appendComment("comments", message.Hpid, user.ID(), message.Message)
		if err != nil {
			return err
		}
		if hcid != 0 {
			return Db().Model(UserPostComment{}).Where(&UserPostComment{Hcid: hcid}).Scan(message)
		}

		return Db().Create(message)

	case *ProjectPostComment:
		if err := createMessage(message, user.ID(), message.Hpid, user.expandQuotes(message.Text()), message.Language()); err != nil {
			return err
		}
		hcid, err := appendComment("groups_comments", message.Hpid, user.ID(), message.Message)
		if err != nil {
			return err
		}
		if hcid != 0 {
			return Db().Model(ProjectPostComment{}).Where(&ProjectPostComment{Hcid: hcid}).Scan(message)
		}

		return Db().Create(message)

	case *Pm:
		if err := createMessage(message, user.ID(), message.To, message.Text(), message.Language()); err != nil {
			return err
		}
		return Db().Create(message)
	}

	return fmt.Errorf("invalid parameter type: %s", reflect.TypeOf(message))
}

// Delete an existing message
func (user *User) Delete(message existingMessage) error {
	if !user.CanDelete(message) {
		return errors.New("you can't delete this message")
	}
	switch message := message.(type) {
	case *UserPostComment:
		return deleteComment(message.TableName(), message.Hcid)
	case *ProjectPostComment:
		return deleteComment(message.TableName(), message.Hcid)
	}
	return Db().Delete(message)
}

// deleteComment deletes a comment of table (comments or groups_comments) as the website does:
// with its notifications and, when it was the last one of its author on the post, with the
// users the author muted there.
func deleteComment(table string, hcid uint64) error {
	var deleted int
	err := Db().DB().QueryRow(`WITH c AS (
			DELETE FROM `+table+` WHERE hcid = $1 RETURNING hpid, "from", "time"
		), notified AS (
			DELETE FROM `+table+`_notify n USING c
			WHERE n.hpid = c.hpid AND n."from" = c."from" AND n."time" = c."time"
		), muted AS (
			DELETE FROM `+table+`_no_notify m USING c
			WHERE m.hpid = c.hpid AND m."to" = c."from" AND NOT EXISTS (
				SELECT 1 FROM `+table+` o WHERE o.hpid = c.hpid AND o."from" = c."from" AND o.hcid <> $1)
		)
		SELECT COUNT(*) FROM c`, hcid).Scan(&deleted)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return errors.New("the comment does not exist")
	}
	return nil
}

// createOnce inserts row, a relation of a user (a follow, a bookmark...), unless it is already
// there: then row becomes the existing one. Doing something twice is not an error, as on the
// website. The insert is not tried on an existing row: it would count for the flood control.
func createOnce(row igor.DBModel) error {
	if err := Db().Model(row).Where(row).Scan(row); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return Db().Create(row)
}

// removeRelation deletes from table the row of the user "from" on id, a value of column.
// Removing what is not there is not an error, as on the website.
func removeRelation(table, column string, from, id uint64) error {
	_, err := Db().DB().Exec(`DELETE FROM `+table+` WHERE "from" = $1 AND "`+column+`" = $2`, from, id)
	return err
}

// Edit an existing message
func (user *User) Edit(message editingMessage) error {
	if user.CanEdit(message) {
		rollBackText := message.Text() //unencoded
		if _, isPm := message.(*Pm); !isPm {
			message.SetText(user.expandQuotes(rollBackText))
		}
		if err := updateMessage(message); err != nil {
			message.SetText(rollBackText)
			return err
		}
		if err := Db().Updates(message); err != nil {
			message.SetText(rollBackText)
			return err
		}
		return nil
	}
	return errors.New("you can't edit this message")
}

// Follow creates a new "follow" relationship between the current user
// and another NERDZ board. The board could represent a NERDZ's project
// or another NERDZ's user.
func (user *User) Follow(board Board) error {
	if board == nil {
		return errors.New("unable to follow an undefined board")
	}

	switch board := board.(type) {
	case *User:
		return createOnce(&UserFollower{From: user.ID(), To: board.ID()})

	case *Project:
		return createOnce(&ProjectFollower{From: user.ID(), To: board.ID()})

	}

	return errors.New("invalid follower type " + reflect.TypeOf(board).String())
}

// WhitelistUser add other user to the user whitelist
func (user *User) WhitelistUser(other *User) error {
	if other == nil {
		return errors.New("other user should be a vaid user")
	}
	return Db().Create(&Whitelist{From: user.ID(), To: other.ID()})
}

// UnwhitelistUser removes other user to the user whitelist
func (user *User) UnwhitelistUser(other *User) error {
	if other == nil {
		return errors.New("other user should be a vaid user")
	}
	return removeRelation(Whitelist{}.TableName(), "to", user.ID(), other.ID())
}

// BlacklistUser add other user to the user blacklist
func (user *User) BlacklistUser(other *User, motivation string) error {
	if other == nil {
		return errors.New("other user should be a vaid user")
	}
	return Db().Create(&Blacklist{From: user.ID(), To: other.ID(), Motivation: motivation})
}

// UnblacklistUser removes other user to the user blacklist
func (user *User) UnblacklistUser(other *User) error {
	if other == nil {
		return errors.New("other user should be a vaid user")
	}
	return removeRelation(Blacklist{}.TableName(), "to", user.ID(), other.ID())
}

// Unfollow delete a "follow" relationship between the current user
// and another NERDZ board. The board could represent a NERDZ's project
// or another NERDZ's user.
func (user *User) Unfollow(board Board) error {
	if board == nil {
		return errors.New("unable to unfollow an undefined board")
	}

	switch board := board.(type) {
	case *User:
		return removeRelation(UserFollower{}.TableName(), "to", user.ID(), board.ID())

	case *Project:
		// as on the website, a member that unfollows the project leaves it
		if err := removeRelation(ProjectMember{}.TableName(), "to", user.ID(), board.ID()); err != nil {
			return err
		}
		return removeRelation(ProjectFollower{}.TableName(), "to", user.ID(), board.ID())

	}

	return errors.New("invalid follower type " + reflect.TypeOf(board).String())
}

// Bookmark bookmarks the specified post by a specific user. An error is returned if the
// post isn't defined or if there are other errors returned by the
// DBMS
func (user *User) Bookmark(post ExistingPost) (Bookmark, error) {
	if post == nil {
		return nil, errors.New("unable to bookmark undefined post")
	}

	switch post := post.(type) {
	case *UserPost:
		bookmark := UserPostBookmark{From: user.ID(), Hpid: post.ID()}
		err := createOnce(&bookmark)
		return &bookmark, err

	case *ProjectPost:
		bookmark := ProjectPostBookmark{From: user.ID(), Hpid: post.ID()}
		err := createOnce(&bookmark)
		return &bookmark, err
	}

	return nil, errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// Unbookmark the specified post by a specific user. An error is returned if the
// post isn't defined or if there are other errors returned by the DBMS
func (user *User) Unbookmark(post ExistingPost) error {
	if post == nil {
		return errors.New("unable to unbookmark undefined post")
	}

	switch post := post.(type) {
	case *UserPost:
		return removeRelation(UserPostBookmark{}.TableName(), "hpid", user.ID(), post.ID())

	case *ProjectPost:
		return removeRelation(ProjectPostBookmark{}.TableName(), "hpid", user.ID(), post.ID())
	}

	return errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// Lurk lurkes the specified post by a specific user. An error is returned if the
// post isn't defined or if there are other errors returned by the
// DBMS
func (user *User) Lurk(post ExistingPost) (Lurk, error) {
	if post == nil {
		return nil, errors.New("unable to lurk undefined post")
	}

	switch post := post.(type) {
	case *UserPost:
		lurk := UserPostLurk{From: user.ID(), Hpid: post.ID()}
		err := createOnce(&lurk)
		return &lurk, err

	case *ProjectPost:
		lurk := ProjectPostLurk{From: user.ID(), Hpid: post.ID()}
		err := createOnce(&lurk)
		return &lurk, err
	}

	return nil, errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// Unlurk the specified post by a specific user. An error is returned if the
// post isn't defined or if there are other errors returned by the DBMS
func (user *User) Unlurk(post ExistingPost) error {
	if post == nil {
		return errors.New("unable to unlurk undefined post")
	}

	switch post := post.(type) {
	case *UserPost:
		return removeRelation(UserPostLurk{}.TableName(), "hpid", user.ID(), post.ID())

	case *ProjectPost:
		return removeRelation(ProjectPostLurk{}.TableName(), "hpid", user.ID(), post.ID())
	}

	return errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// Lock lockes the specified post. If users are present, indiidual notifications
// are disabled from the user presents in the users list: their comments on the post don't
// notify the user anymore ("from" is the muted user, "to" the user, as the database triggers
// and the website read them).
func (user *User) Lock(post ExistingPost, users ...*User) (*[]Lock, error) {
	if post == nil {
		return nil, errors.New("unable to lurk undefined post")
	}

	switch post := post.(type) {
	case *UserPost:
		if len(users) == 0 {
			lock := UserPostLock{User: user.ID(), Hpid: post.ID()}
			err := createOnce(&lock)
			return &[]Lock{&lock}, err
		}
		var locks []Lock
		for _, other := range users {
			lock := UserPostUserLock{From: other.ID(), To: user.ID(), Hpid: post.ID()}
			if err := createOnce(&lock); err != nil {
				return nil, err
			}
			locks = append(locks, Lock(&lock))
		}
		return &locks, nil

	case *ProjectPost:
		if len(users) == 0 {
			lock := ProjectPostLock{User: user.ID(), Hpid: post.ID()}
			err := createOnce(&lock)
			return &[]Lock{&lock}, err
		}
		var locks []Lock
		for _, other := range users {
			lock := ProjectPostUserLock{From: other.ID(), To: user.ID(), Hpid: post.ID()}
			if err := createOnce(&lock); err != nil {
				return nil, err
			}
			locks = append(locks, Lock(&lock))
		}
		return &locks, nil
	}

	return nil, errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// Unlock the specified post by a specific user. An error is returned if the
// post isn't defined or if there are other errors returned by the DBMS
func (user *User) Unlock(post ExistingPost, users ...*User) error {
	if post == nil {
		return errors.New("unable to unlock undefined post")
	}

	switch post := post.(type) {
	case *UserPost:
		if len(users) == 0 {
			_, err := Db().DB().Exec(`DELETE FROM `+UserPostLock{}.TableName()+` WHERE "user" = $1 AND hpid = $2`, user.ID(), post.ID())
			return err
		}
		for _, other := range users {
			_, err := Db().DB().Exec(`DELETE FROM `+UserPostUserLock{}.TableName()+` WHERE "from" = $1 AND "to" = $2 AND hpid = $3`, other.ID(), user.ID(), post.ID())
			if err != nil {
				return err
			}
		}
		return nil

	case *ProjectPost:
		if len(users) == 0 {
			_, err := Db().DB().Exec(`DELETE FROM `+ProjectPostLock{}.TableName()+` WHERE "user" = $1 AND hpid = $2`, user.ID(), post.ID())
			return err
		}
		for _, other := range users {
			_, err := Db().DB().Exec(`DELETE FROM `+ProjectPostUserLock{}.TableName()+` WHERE "from" = $1 AND "to" = $2 AND hpid = $3`, other.ID(), user.ID(), post.ID())
			if err != nil {
				return err
			}
		}
		return nil
	}

	return errors.New("invalid post type " + reflect.TypeOf(post).String())
}

// AddInterest adds the specified interest. An error is returned if the
// interests already exists or some DBMS constraint is violated
func (user *User) AddInterest(interest *Interest) error {
	interest.From = user.ID()
	if interest.Value == "" {
		return errors.New("invalid interest value: empty string")
	}
	return Db().Create(interest)
}

// DeleteInterest removes the specified interest (by its ID or its Value).
func (user *User) DeleteInterest(interest *Interest) error {
	var toDelete Interest
	if interest.ID <= 0 {
		if interest.Value == "" {
			return errors.New("invalid interest ID and empty interest")
		}
		toDelete.Value = interest.Value
	} else {
		toDelete.ID = interest.ID
	}

	if interest.From != user.ID() {
		return errors.New("you can't remove other user interests")
	}

	toDelete.From = interest.From

	return Db().Where(&toDelete).Delete(Interest{})
}

// Friends returns the current user's friends
func (user *User) Friends() []*User {
	return Users(user.NumericFriends())
}

// Implements Reference interface

// ID returns the user ID
func (user *User) ID() uint64 {
	return user.Counter
}

// Language returns the user language
func (user *User) Language() string {
	return user.Lang
}

// Banned tells whether the account is banned: it can't use the API, like the website
func (user *User) Banned() (banned bool, err error) {
	err = Db().DB().QueryRow(`SELECT EXISTS(SELECT 1 FROM ban WHERE "user" = $1)`, user.ID()).Scan(&banned)
	return
}

// Can* methods

// CanEdit returns true if user can edit the editingMessage
func (user *User) CanEdit(message editingMessage) bool {
	return message.ID() > 0 && message.IsEditable() && utils.InSlice(user.ID(), message.NumericEditors())
}

// CanDelete returns true if user can delete the existingMessage
func (user *User) CanDelete(message existingMessage) bool {
	return message.ID() > 0 && utils.InSlice(user.ID(), message.NumericOwners())
}

// CanBookmark returns true if user haven't bookamrked to existingPost yet
func (user *User) CanBookmark(message ExistingPost) bool {
	return message.ID() > 0 && !utils.InSlice(user.ID(), message.NumericBookmarkers())
}

// CanLurk returns true if the user haven't lurked the existingPost yet
func (user *User) CanLurk(message ExistingPost) bool {
	return message.ID() > 0 && !utils.InSlice(user.ID(), message.NumericLurkers())
}

// CanComment returns true if the user can comment to the existingPost
func (user *User) CanComment(message ExistingPost) bool {
	return !utils.InSlice(user.ID(), message.Sender().NumericBlacklist()) && message.ID() > 0 && !message.IsClosed()
}

// CanSee returns true if the user can see the Board content
func (user *User) CanSee(board Board) bool {
	switch board := board.(type) {
	case *User:
		return !utils.InSlice(user.ID(), board.NumericBlacklist())

	case *Project:
		if board.Visible {
			return true
		}

		return user.ID() == board.NumericOwner() || utils.InSlice(user.ID(), board.NumericMembers())
	}
	return false
}
