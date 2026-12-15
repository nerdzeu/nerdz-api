-- The history of the notifications that were read, shared by the website and the API.
-- Run it once, as the owner of the schema (postgres):
--   psql -U postgres -d nerdz < db/migrations/003_notification_history.sql
--
-- Before, the website kept its own history in users.notify_story, a JSON snapshot of the last
-- notifications it had shown, written only when they were read on the website. The API marked
-- notifications read without writing it, and comment notifications are deleted when read, so
-- what was read in the app was lost.
--
-- Now notifications are marked read only through the functions below, which copy them into
-- notification_history first. The website and the API both call them and both show the history.
BEGIN;

CREATE TABLE IF NOT EXISTS public.notification_history (
    id bigserial PRIMARY KEY,
    -- who received the notification
    "to" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
    -- the API's names: user_comment, project_comment, user_post, project_post, follower,
    -- project_follower, project_member, project_owner, user_mention, project_mention
    type varchar(20) NOT NULL,
    -- who caused it: the commenter, the author of the post or of the mention, the follower,
    -- the owner of the project for project_member, the user for project_owner
    "from" bigint REFERENCES public.users(counter) ON DELETE CASCADE,
    -- the profile or the project of the post; the user followed; the project
    board bigint NOT NULL,
    -- the post (posts or groups_posts, after the type), for the notifications about a post
    hpid bigint,
    -- when it happened, and when it was read
    "time" timestamp without time zone NOT NULL,
    read_at timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now())
);
ALTER TABLE public.notification_history OWNER TO nerdz;
CREATE UNIQUE INDEX IF NOT EXISTS notification_history_unique
    ON public.notification_history ("to", type, COALESCE("from", 0), board, COALESCE(hpid, 0), "time");
CREATE INDEX IF NOT EXISTS notification_history_to_time ON public.notification_history ("to", "time" DESC);

-- Only the newest 200 notifications of a user are kept.
CREATE OR REPLACE FUNCTION public.notification_history_prune(me bigint) RETURNS void
    LANGUAGE sql AS $$
    DELETE FROM notification_history WHERE "to" = me AND id IN (
        SELECT id FROM notification_history WHERE "to" = me ORDER BY "time" DESC, id DESC OFFSET 200);
$$;

-- The comment notifications of a post (all posts when post is NULL) are read. They are deleted,
-- not flagged: the comment triggers don't notify a user who still has a row for the post.
CREATE OR REPLACE FUNCTION public.notifications_read_comments(me bigint, post bigint, project boolean) RETURNS void
    LANGUAGE plpgsql AS $$
BEGIN
    IF project THEN
        INSERT INTO notification_history ("to", type, "from", board, hpid, "time")
        SELECT me, 'project_comment', n."from", p."to", n.hpid, n."time"
        FROM groups_comments_notify n JOIN groups_posts p ON p.hpid = n.hpid
        WHERE n."to" = me AND (post IS NULL OR n.hpid = post) AND n.to_notify
        ON CONFLICT DO NOTHING;
        DELETE FROM groups_comments_notify WHERE "to" = me AND (post IS NULL OR hpid = post);
    ELSE
        INSERT INTO notification_history ("to", type, "from", board, hpid, "time")
        SELECT me, 'user_comment', n."from", p."to", n.hpid, n."time"
        FROM comments_notify n JOIN posts p ON p.hpid = n.hpid
        WHERE n."to" = me AND (post IS NULL OR n.hpid = post) AND n.to_notify
        ON CONFLICT DO NOTHING;
        DELETE FROM comments_notify WHERE "to" = me AND (post IS NULL OR hpid = post);
    END IF;
    PERFORM notification_history_prune(me);
END $$;

-- Everything about a post is read together (comments, the new post, the mentions): it all
-- leads to the same page. All posts when post is NULL.
CREATE OR REPLACE FUNCTION public.notifications_read_post(me bigint, post bigint, project boolean) RETURNS void
    LANGUAGE plpgsql AS $$
BEGIN
    PERFORM notifications_read_comments(me, post, project);
    IF project THEN
        INSERT INTO notification_history ("to", type, "from", board, hpid, "time")
        SELECT me, 'project_post', p."from", n."from", n.hpid, n."time"
        FROM groups_notify n JOIN groups_posts p ON p.hpid = n.hpid
        WHERE n."to" = me AND (post IS NULL OR n.hpid = post) AND n.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE groups_notify SET to_notify = FALSE WHERE "to" = me AND (post IS NULL OR hpid = post) AND to_notify;

        INSERT INTO notification_history ("to", type, "from", board, hpid, "time")
        SELECT me, 'project_mention', m."from", p."to", m.g_hpid, m."time"
        FROM mentions m JOIN groups_posts p ON p.hpid = m.g_hpid
        WHERE m."to" = me AND (post IS NULL OR m.g_hpid = post) AND m.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE mentions SET to_notify = FALSE WHERE "to" = me AND g_hpid IS NOT NULL AND (post IS NULL OR g_hpid = post) AND to_notify;
    ELSE
        INSERT INTO notification_history ("to", type, "from", board, hpid, "time")
        SELECT me, 'user_post', n."from", p."to", n.hpid, n."time"
        FROM posts_notify n JOIN posts p ON p.hpid = n.hpid
        WHERE n."to" = me AND (post IS NULL OR n.hpid = post) AND n.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE posts_notify SET to_notify = FALSE WHERE "to" = me AND (post IS NULL OR hpid = post) AND to_notify;

        INSERT INTO notification_history ("to", type, "from", board, hpid, "time")
        SELECT me, 'user_mention', m."from", p."to", m.u_hpid, m."time"
        FROM mentions m JOIN posts p ON p.hpid = m.u_hpid
        WHERE m."to" = me AND (post IS NULL OR m.u_hpid = post) AND m.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE mentions SET to_notify = FALSE WHERE "to" = me AND u_hpid IS NOT NULL AND (post IS NULL OR u_hpid = post) AND to_notify;
    END IF;
    PERFORM notification_history_prune(me);
END $$;

-- One notification that is not about a post: a follower (sender), a follower (sender) of a
-- project the user owns (board), the membership or the ownership of a project (board).
-- NULL matches everything. Returns false for an unknown type.
CREATE OR REPLACE FUNCTION public.notifications_read_one(me bigint, kind text, sender bigint, board bigint) RETURNS boolean
    LANGUAGE plpgsql AS $$
BEGIN
    CASE kind
    WHEN 'follower' THEN
        INSERT INTO notification_history ("to", type, "from", board, "time")
        SELECT me, kind, f."from", f."to", f."time" FROM followers f
        WHERE f."to" = me AND (sender IS NULL OR f."from" = sender) AND f.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE followers SET to_notify = FALSE WHERE "to" = me AND (sender IS NULL OR "from" = sender) AND to_notify;
    WHEN 'project_follower' THEN
        INSERT INTO notification_history ("to", type, "from", board, "time")
        SELECT me, kind, f."from", f."to", f."time" FROM groups_followers f
        WHERE f."to" IN (SELECT "to" FROM groups_owners WHERE "from" = me)
            AND (sender IS NULL OR f."from" = sender) AND (board IS NULL OR f."to" = board) AND f.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE groups_followers SET to_notify = FALSE
        WHERE "to" IN (SELECT "to" FROM groups_owners WHERE "from" = me)
            AND (sender IS NULL OR "from" = sender) AND (board IS NULL OR "to" = board) AND to_notify;
    WHEN 'project_member' THEN
        INSERT INTO notification_history ("to", type, "from", board, "time")
        SELECT me, kind, (SELECT o."from" FROM groups_owners o WHERE o."to" = m."to" LIMIT 1), m."to", m."time"
        FROM groups_members m WHERE m."from" = me AND (board IS NULL OR m."to" = board) AND m.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE groups_members SET to_notify = FALSE WHERE "from" = me AND (board IS NULL OR "to" = board) AND to_notify;
    WHEN 'project_owner' THEN
        INSERT INTO notification_history ("to", type, "from", board, "time")
        SELECT me, kind, o."from", o."to", o."time"
        FROM groups_owners o WHERE o."from" = me AND (board IS NULL OR o."to" = board) AND o.to_notify
        ON CONFLICT DO NOTHING;
        UPDATE groups_owners SET to_notify = FALSE WHERE "from" = me AND (board IS NULL OR "to" = board) AND to_notify;
    ELSE
        RETURN FALSE;
    END CASE;
    PERFORM notification_history_prune(me);
    RETURN TRUE;
END $$;

CREATE OR REPLACE FUNCTION public.notifications_read_all(me bigint) RETURNS void
    LANGUAGE plpgsql AS $$
BEGIN
    PERFORM notifications_read_post(me, NULL, FALSE);
    PERFORM notifications_read_post(me, NULL, TRUE);
    PERFORM notifications_read_one(me, 'follower', NULL, NULL);
    PERFORM notifications_read_one(me, 'project_follower', NULL, NULL);
    PERFORM notifications_read_one(me, 'project_member', NULL, NULL);
    PERFORM notifications_read_one(me, 'project_owner', NULL, NULL);
END $$;

-- What can be recovered of the history kept so far.
-- 1. The notifications already read that are still in the tables (comment notifications were
--    deleted when read). The ownership rows are left out: they are read by default, also for
--    the projects the user created.
INSERT INTO public.notification_history ("to", type, "from", board, hpid, "time", read_at)
SELECT n."to", 'user_post', n."from", p."to", n.hpid, n."time", n."time"
FROM public.posts_notify n JOIN public.posts p ON p.hpid = n.hpid WHERE NOT n.to_notify
UNION ALL
SELECT n."to", 'project_post', p."from", n."from", n.hpid, n."time", n."time"
FROM public.groups_notify n JOIN public.groups_posts p ON p.hpid = n.hpid WHERE NOT n.to_notify
UNION ALL
SELECT m."to", 'user_mention', m."from", p."to", m.u_hpid, m."time", m."time"
FROM public.mentions m JOIN public.posts p ON p.hpid = m.u_hpid WHERE NOT m.to_notify
UNION ALL
SELECT m."to", 'project_mention', m."from", p."to", m.g_hpid, m."time", m."time"
FROM public.mentions m JOIN public.groups_posts p ON p.hpid = m.g_hpid WHERE NOT m.to_notify
UNION ALL
SELECT f."to", 'follower', f."from", f."to", NULL, f."time", f."time"
FROM public.followers f WHERE NOT f.to_notify
UNION ALL
SELECT o."from", 'project_follower', f."from", f."to", NULL, f."time", f."time"
FROM public.groups_followers f JOIN public.groups_owners o ON o."to" = f."to" WHERE NOT f.to_notify
UNION ALL
SELECT m."from", 'project_member', (SELECT o."from" FROM public.groups_owners o WHERE o."to" = m."to" LIMIT 1), m."to", NULL, m."time", m."time"
FROM public.groups_members m WHERE NOT m.to_notify
ON CONFLICT DO NOTHING;

-- 2. The website's history (users.notify_story): it also has the comments read on the website.
WITH story AS (
    SELECT u.counter AS me, v->>'type_n' AS php_type,
        CASE WHEN v->>'fromid_n' ~ '^[0-9]+$' THEN (v->>'fromid_n')::bigint END AS from_id,
        CASE WHEN v->>'hpid_n' ~ '^[0-9]+$' THEN (v->>'hpid_n')::bigint END AS hpid,
        CASE WHEN v->>'toid_n' ~ '^[0-9]+$' THEN (v->>'toid_n')::bigint END AS to_id,
        CASE WHEN v->>'timestamp_n' ~ '^[0-9]+(\.[0-9]+)?$'
            THEN to_timestamp((v->>'timestamp_n')::double precision) AT TIME ZONE 'UTC' END AS "time"
    FROM public.users u,
        jsonb_each(CASE WHEN jsonb_typeof(u.notify_story) = 'object' THEN u.notify_story ELSE '{}'::jsonb END) e(k, v)
    WHERE jsonb_typeof(v) = 'object'
), types(php_type, type) AS (VALUES
    ('profile_comments', 'user_comment'),
    ('new_post_on_profile', 'user_post'),
    ('new_follower', 'follower'),
    ('new_mention_on_profile_post', 'user_mention'),
    ('project_comments', 'project_comment'),
    ('news_project', 'project_post'),
    ('new_project_follower', 'project_follower'),
    ('new_project_member', 'project_member'),
    ('you_are_the_new_project_owner', 'project_owner'),
    ('new_mention_on_project_post', 'project_mention')
), rows AS (
    SELECT s.me, t.type, s."time",
        CASE t.type
            WHEN 'project_post' THEN gp."from"
            WHEN 'project_member' THEN (SELECT o."from" FROM public.groups_owners o WHERE o."to" = s.to_id LIMIT 1)
            ELSE s.from_id
        END AS from_id,
        CASE
            WHEN t.type IN ('user_comment', 'user_post', 'user_mention') THEN p."to"
            WHEN t.type IN ('project_comment', 'project_post', 'project_mention') THEN gp."to"
            ELSE s.to_id
        END AS board,
        CASE WHEN t.type IN ('user_comment', 'user_post', 'user_mention', 'project_comment', 'project_post', 'project_mention')
            THEN s.hpid END AS hpid
    FROM story s
    JOIN types t USING (php_type)
    LEFT JOIN public.posts p ON t.type IN ('user_comment', 'user_post', 'user_mention') AND p.hpid = s.hpid
    LEFT JOIN public.groups_posts gp ON t.type IN ('project_comment', 'project_post', 'project_mention') AND gp.hpid = s.hpid
    WHERE s."time" IS NOT NULL
)
INSERT INTO public.notification_history ("to", type, "from", board, hpid, "time", read_at)
SELECT r.me, r.type, r.from_id, r.board, r.hpid, r."time", r."time"
FROM rows r
WHERE r.board IS NOT NULL
    AND (r.from_id IS NULL OR EXISTS (SELECT 1 FROM public.users x WHERE x.counter = r.from_id))
ON CONFLICT DO NOTHING;

SELECT public.notification_history_prune(me) FROM (SELECT DISTINCT "to" AS me FROM public.notification_history) h;

COMMIT;
