-- A hidden project notifies only who can see it, its owner and its members: not who followed it,
-- commented or lurked there before it was hidden. The functions after_insert_group_post and
-- group_comment, with that condition.
-- Run it once, as the owner of the schema (postgres), after 022_indexes_by_user.sql, before or
-- after any version of nerdz-api and of the website: it changes no data.
--   psql -U postgres -d nerdz < db/migrations/024_hidden_projects_notifications.sql
-- It can run again.
BEGIN;

CREATE OR REPLACE FUNCTION public.after_insert_group_post()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
BEGIN
    WITH to_notify("user") AS (
        (
            -- members
            SELECT "from" FROM "groups_members" WHERE "to" = NEW."to"
            UNION DISTINCT
            --followers
            SELECT "from" FROM "groups_followers" WHERE "to" = NEW."to"
            UNION DISTINCT
            SELECT "from"  FROM "groups_owners" WHERE "to" = NEW."to"
        )
        EXCEPT
        (
            -- blacklist
            SELECT "from" AS "user" FROM "blacklist" WHERE "to" = NEW."from"
            UNION DISTINCT
            SELECT "to" AS "user" FROM "blacklist" WHERE "from" = NEW."from"
            UNION DISTINCT
            SELECT NEW."from" -- I shouldn't be notified about my new post
            UNION DISTINCT
            -- followers that can't see the project: hidden, and they are not members
            SELECT f."from" FROM "groups_followers" f JOIN "groups" g ON g.counter = f."to"
            WHERE f."to" = NEW."to" AND NOT g.visible
                AND f."from" NOT IN (SELECT "from" FROM "groups_members" WHERE "to" = NEW."to")
                AND f."from" NOT IN (SELECT "from" FROM "groups_owners" WHERE "to" = NEW."to")
        )
    )

    INSERT INTO "groups_notify"("from", "to", "time", "hpid") (
        SELECT NEW."to", "user", NEW."time", NEW."hpid" FROM to_notify
    );

    PERFORM hashtag(NEW.message, NEW.hpid, true, NEW.from, NEW.time);
    PERFORM mention(NEW."from", NEW.message, NEW.hpid, true);
    RETURN NULL;
 END $$;

CREATE OR REPLACE FUNCTION public.group_comment()
 RETURNS trigger
 LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM hashtag(NEW.message, NEW.hpid, true, NEW.from, NEW.time);
    PERFORM mention(NEW."from", NEW.message, NEW.hpid, true);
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
