-- Who has read a mention in a post is told of the next ones. A mention was added only if the user had
-- none in that post, not even one already read: from the second on they were lost.
-- The function mention of 023_lost_mentions.sql, with two changes:
-- - only an unread mention stands for the new one;
-- - it takes the text before the edit (NULL for a new message), so that editing a message doesn't
--   notify again who it already mentioned. The website adds a comment to the last one, if it is of
--   the same user, with an edit: what is added can mention.
-- The functions post_update, groups_post_update, user_comment and group_comment (this one of
-- 024_hidden_projects_notifications.sql) pass it. Nothing else changes in them.
-- Run it once, as the owner of the schema (postgres), after 023 and 024, before or after any version
-- of nerdz-api and of the website: it changes no data.
--   psql -U postgres -d nerdz < db/migrations/025_mentions_after_read.sql
-- It can run again. If 023 or 024 run again, run this again after them.
BEGIN;

CREATE OR REPLACE FUNCTION public.mention(me bigint, message text, hpid bigint, grp boolean, old_message text)
 RETURNS void
 LANGUAGE plpgsql
AS $$
DECLARE field text;
posts_notify_tbl text;
comments_notify_tbl text;
posts_no_notify_tbl text;
comments_no_notify_tbl text;
project record;
owner int8;
other int8;
matches text[];
username text;
escaped text;
found boolean;
BEGIN
    -- prepare tables
    IF grp THEN
        EXECUTE 'SELECT closed FROM groups_posts WHERE hpid = ' || hpid INTO found;
        IF found THEN
            RETURN;
END IF;
posts_notify_tbl = 'groups_notify';
posts_no_notify_tbl = 'groups_posts_no_notify';

comments_notify_tbl = 'groups_comments_notify';
comments_no_notify_tbl = 'groups_comments_no_notify';
    ELSE
        EXECUTE 'SELECT closed FROM posts WHERE hpid = ' || hpid INTO found;
        IF found THEN
            RETURN;
END IF;
posts_notify_tbl = 'posts_notify';
posts_no_notify_tbl = 'posts_no_notify';

comments_notify_tbl = 'comments_notify';
comments_no_notify_tbl = 'comments_no_notify';
END IF;

-- the [user]username[/user] outside code, formulas and addresses
FOR matches IN
    SELECT regexp_matches(strip_tags(message), '\[user\](.+?)\[/user\]', 'gi') LOOP

    -- the message is stored as written, the usernames escaped (htmlspecialchars, ENT_QUOTES)
    username = trim(matches[1]);
    escaped = replace(replace(replace(replace(replace(username,
        '&', '&amp;'), '<', '&lt;'), '>', '&gt;'), '"', '&quot;'), '''', '&#039;');
    SELECT counter INTO other FROM users u WHERE LOWER(u.username) = LOWER(escaped);
    IF other IS NULL OR other = me THEN
        CONTINUE;
END IF;

-- check if 'other' is in notfy list.
-- if it is, continue, since he will receive notification about this post anyway
EXECUTE 'SELECT ' || other || ' IN (
    (SELECT "to" FROM "' || posts_notify_tbl || '" WHERE hpid = ' || hpid || ' AND to_notify)
    UNION
    (SELECT "to" FROM "' || comments_notify_tbl || '" WHERE hpid = ' || hpid || ')
)' INTO found;

IF found THEN
    CONTINUE;
END IF;

-- check if 'ohter' disabled notification from post hpid, if yes -> skip
EXECUTE 'SELECT ' || other || ' IN (SELECT "user" FROM "' || posts_no_notify_tbl || '" WHERE hpid = ' || hpid || ')' INTO found;
IF found THEN
    CONTINUE;
END IF;

--check if 'other' disabled notification from 'me' in post hpid, if yes -> skip
EXECUTE 'SELECT ' || other || ' IN (SELECT "to" FROM "' || comments_no_notify_tbl || '" WHERE hpid = ' || hpid || ' AND "from" = ' || me || ')' INTO found;

IF found THEN
    CONTINUE;
END IF;

-- blacklist control
BEGIN
    PERFORM blacklist_control(me, other);

    IF grp THEN
        EXECUTE 'SELECT counter, visible
        FROM groups WHERE "counter" = (
            SELECT "to" FROM groups_posts p WHERE p.hpid = ' || hpid || ');'
        INTO project;

        select "from" INTO owner FROM groups_owners WHERE "to" = project.counter;
        -- other can't access groups if the owner blacklisted him
        PERFORM blacklist_control(owner, other);

        -- if the project is NOT visible and other is not the owner or a member
        IF project.visible IS FALSE AND other NOT IN (
            SELECT "from" FROM groups_members WHERE "to" = project.counter
            UNION
            SELECT owner
            ) THEN
            CONTINUE;
END IF;
END IF;

EXCEPTION
            WHEN OTHERS THEN
                CONTINUE;
END;

IF grp THEN
    field := 'g_hpid';
ELSE
    field := 'u_hpid';
END IF;

-- in a message that is edited, only a mention that it did not have is new
IF old_message IS NOT NULL AND (
    SELECT count(*) FROM regexp_matches(strip_tags(message), '\[user\](.+?)\[/user\]', 'gi') m WHERE LOWER(trim(m[1])) = LOWER(username)
) <= (
    SELECT count(*) FROM regexp_matches(strip_tags(old_message), '\[user\](.+?)\[/user\]', 'gi') m WHERE LOWER(trim(m[1])) = LOWER(username)
) THEN
    CONTINUE;
END IF;

-- if here and there is no unread mention, insert: one already read tells nothing of this one
EXECUTE 'INSERT INTO mentions(' || field || ' , "from", "to")
SELECT ' || hpid || ', ' || me || ', '|| other ||'
WHERE NOT EXISTS (
    SELECT 1 FROM mentions
    WHERE "' || field || '" = ' || hpid || ' AND "to" = ' || other || ' AND to_notify
)';

END LOOP;

END $$;

ALTER FUNCTION public.mention(bigint, text, bigint, boolean, text) OWNER TO postgres;
GRANT ALL ON FUNCTION public.mention(bigint, text, bigint, boolean, text) TO nerdz;

-- for a new message
CREATE OR REPLACE FUNCTION public.mention(me bigint, message text, hpid bigint, grp boolean)
 RETURNS void
 LANGUAGE sql
AS $$
    SELECT public.mention(me, message, hpid, grp, NULL);
$$;

CREATE OR REPLACE FUNCTION public.post_update()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO posts_revisions(hpid, time, message, rev_no) VALUES(OLD.hpid, OLD.time, OLD.message,
        (SELECT COUNT(hpid) +1 FROM posts_revisions WHERE hpid = OLD.hpid));

    PERFORM hashtag(NEW.message, NEW.hpid, false, NEW.from, NEW.time);
    PERFORM mention(NEW."from", NEW.message, NEW.hpid, false, OLD.message);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION public.groups_post_update()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
BEGIN
    INSERT INTO groups_posts_revisions(hpid, time, message, rev_no) VALUES(OLD.hpid, OLD.time, OLD.message,
        (SELECT COUNT(hpid) +1 FROM groups_posts_revisions WHERE hpid = OLD.hpid));

    PERFORM hashtag(NEW.message, NEW.hpid, true, NEW.from, NEW.time);
    PERFORM mention(NEW."from", NEW.message, NEW.hpid, true, OLD.message);
    RETURN NULL;
 END $$;

CREATE OR REPLACE FUNCTION public.user_comment()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM hashtag(NEW.message, NEW.hpid, false, NEW.from, NEW.time);
    PERFORM mention(NEW."from", NEW.message, NEW.hpid, false, OLD.message);
    -- edit support
    IF TG_OP = 'UPDATE' THEN
        INSERT INTO comments_revisions(hcid, time, message, rev_no)
        VALUES(OLD.hcid, OLD.time, OLD.message, (
                SELECT COUNT(hcid) + 1 FROM comments_revisions WHERE hcid = OLD.hcid
        ));

    --notify only if it's the last comment in the post
    IF OLD.hcid <> (SELECT MAX(hcid) FROM comments WHERE hpid = NEW.hpid) THEN
        RETURN NULL;
END IF;
END IF;

-- if I commented the post, I stop lurking
DELETE FROM "lurkers" WHERE "hpid" = NEW."hpid" AND "from" = NEW."from";

WITH no_notify("user") AS (
    -- blacklist
    (
        SELECT "from" FROM "blacklist" WHERE "to" = NEW."from"
        UNION
        SELECT "to" FROM "blacklist" WHERE "from" = NEW."from"
    )
    UNION -- users that locked the notifications for all the thread
    SELECT "user" FROM "posts_no_notify" WHERE "hpid" = NEW."hpid"
    UNION -- users that locked notifications from me in this thread
    SELECT "to" FROM "comments_no_notify" WHERE "from" = NEW."from" AND "hpid" = NEW."hpid"
    UNION -- users mentioned in this post (already notified, with the mention)
    SELECT "to" FROM "mentions" WHERE "u_hpid" = NEW.hpid AND to_notify IS TRUE
    UNION
    SELECT NEW."from"
),
to_notify("user") AS (
    SELECT DISTINCT "from" FROM "comments" WHERE "hpid" = NEW."hpid"
    UNION
    SELECT "from" FROM "lurkers" WHERE "hpid" = NEW."hpid"
    UNION
    SELECT "from" FROM "posts" WHERE "hpid" = NEW."hpid"
    UNION
    SELECT "to" FROM "posts" WHERE "hpid" = NEW."hpid"
),
real_notify("user") AS (
    -- avoid to add rows with the same primary key
    SELECT "user" FROM (
        SELECT "user" FROM to_notify
        EXCEPT
        (
            SELECT "user" FROM no_notify
            UNION
            SELECT "to" AS "user" FROM "comments_notify" WHERE "hpid" = NEW."hpid"
        )
    ) AS T1
)

INSERT INTO "comments_notify"("from","to","hpid","time") (
    SELECT NEW."from", "user", NEW."hpid", NEW."time" FROM real_notify
);

RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION public.group_comment()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM hashtag(NEW.message, NEW.hpid, true, NEW.from, NEW.time);
    PERFORM mention(NEW."from", NEW.message, NEW.hpid, true, OLD.message);
    -- edit support
    IF TG_OP = 'UPDATE' THEN
        INSERT INTO groups_comments_revisions(hcid, time, message, rev_no)
        VALUES(OLD.hcid, OLD.time, OLD.message, (
                SELECT COUNT(hcid) + 1 FROM groups_comments_revisions WHERE hcid = OLD.hcid
        ));

    --notify only if it's the last comment in the post
    IF OLD.hcid <> (SELECT MAX(hcid) FROM groups_comments WHERE hpid = NEW.hpid) THEN
        RETURN NULL;
END IF;
END IF;


-- if I commented the post, I stop lurking
DELETE FROM "groups_lurkers" WHERE "hpid" = NEW."hpid" AND "from" = NEW."from";

WITH no_notify("user") AS (
    -- blacklist
    (
        SELECT "from" FROM "blacklist" WHERE "to" = NEW."from"
        UNION
        SELECT "to" FROM "blacklist" WHERE "from" = NEW."from"
    )
    UNION -- users that locked the notifications for all the thread
    SELECT "user" FROM "groups_posts_no_notify" WHERE "hpid" = NEW."hpid"
    UNION -- users that locked notifications from me in this thread
    SELECT "to" FROM "groups_comments_no_notify" WHERE "from" = NEW."from" AND "hpid" = NEW."hpid"
    UNION -- users mentioned in this post (already notified, with the mention)
    SELECT "to" FROM "mentions" WHERE "g_hpid" = NEW.hpid AND to_notify IS TRUE
    UNION
    SELECT NEW."from"
    UNION -- who can't see the project: hidden, and they are not members
    SELECT u."user" FROM (
        SELECT "from" AS "user" FROM "groups_comments" WHERE "hpid" = NEW."hpid"
        UNION
        SELECT "from" FROM "groups_lurkers" WHERE "hpid" = NEW."hpid"
        UNION
        SELECT "from" FROM "groups_posts" WHERE "hpid" = NEW."hpid"
    ) u JOIN "groups" g ON g.counter = NEW."to"
    WHERE NOT g.visible
        AND u."user" NOT IN (SELECT "from" FROM "groups_members" WHERE "to" = NEW."to")
        AND u."user" NOT IN (SELECT "from" FROM "groups_owners" WHERE "to" = NEW."to")
),
to_notify("user") AS (
    SELECT DISTINCT "from" FROM "groups_comments" WHERE "hpid" = NEW."hpid"
    UNION
    SELECT "from" FROM "groups_lurkers" WHERE "hpid" = NEW."hpid"
    UNION
    SELECT "from" FROM "groups_posts" WHERE "hpid" = NEW."hpid"
),
real_notify("user") AS (
    -- avoid to add rows with the same primary key
    SELECT "user" FROM (
        SELECT "user" FROM to_notify
        EXCEPT
        (
            SELECT "user" FROM no_notify
            UNION
            SELECT "to" FROM "groups_comments_notify" WHERE "hpid" = NEW."hpid"
        )
    ) AS T1
)

INSERT INTO "groups_comments_notify"("from","to","hpid","time") (
    SELECT NEW."from", "user", NEW."hpid", NEW."time" FROM real_notify
);

RETURN NULL;
 END $$;

COMMIT;
