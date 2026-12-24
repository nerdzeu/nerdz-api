-- The notifications of the reactions and of the votes. Run it once, as the owner of the schema
-- (postgres), after 013_reactions.sql and before deploying the API and the website that read them:
--   psql -U postgres -d nerdz < db/migrations/014_reaction_notifications.sql
--
-- - Reactions to a post, a comment or a private message: its author is notified once for each
--   user, however many reactions they add. Taken back before it is read, it goes away.
-- - Votes of a post or a comment: its author is notified when their number, up and down together,
--   becomes a multiple of 5. The same number is not notified twice: votes come and go.
-- - Not notified: one's own reactions, and what is about a post whose notifications the author
--   of the message turned off (posts_no_notify, comments_no_notify and their groups_ sisters).
--
-- message_notify keeps one row for each (user, message) and for each message voted, unread or
-- read (to_notify); message_notifications is what the website and the API read: the type of the
-- notification in the API, its board, its post. The types: user_reaction, project_reaction,
-- pm_reaction, user_votes, project_votes; with hcid, about a comment of the post hpid.
BEGIN;

CREATE TABLE IF NOT EXISTS public.message_notify (
    counter bigserial PRIMARY KEY,
    -- the author of the message
    "to" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
    kind character varying(8) NOT NULL CHECK (kind IN ('reaction', 'votes')),
    -- who reacted
    "from" bigint REFERENCES public.users(counter) ON DELETE CASCADE,
    -- how many votes: the last multiple of 5 notified
    votes integer,
    -- the message: one of these
    u_hpid bigint REFERENCES public.posts(hpid) ON DELETE CASCADE,
    g_hpid bigint REFERENCES public.groups_posts(hpid) ON DELETE CASCADE,
    u_hcid bigint REFERENCES public.comments(hcid) ON DELETE CASCADE,
    g_hcid bigint REFERENCES public.groups_comments(hcid) ON DELETE CASCADE,
    pmid bigint REFERENCES public.pms(pmid) ON DELETE CASCADE,
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now()),
    to_notify boolean NOT NULL DEFAULT TRUE,
    CHECK (num_nonnulls(u_hpid, g_hpid, u_hcid, g_hcid, pmid) = 1),
    CHECK ((kind = 'reaction') = ("from" IS NOT NULL) AND (kind = 'votes') = (votes IS NOT NULL))
);
ALTER TABLE public.message_notify OWNER TO nerdz;
CREATE UNIQUE INDEX IF NOT EXISTS message_notify_unique
    ON public.message_notify (kind, "from", u_hpid, g_hpid, u_hcid, g_hcid, pmid) NULLS NOT DISTINCT;
CREATE INDEX IF NOT EXISTS message_notify_unread ON public.message_notify ("to") WHERE to_notify;
-- the deletions of the users and of the messages
CREATE INDEX IF NOT EXISTS message_notify_to ON public.message_notify ("to");
CREATE INDEX IF NOT EXISTS message_notify_from ON public.message_notify ("from") WHERE "from" IS NOT NULL;
CREATE INDEX IF NOT EXISTS message_notify_u_hpid ON public.message_notify (u_hpid) WHERE u_hpid IS NOT NULL;
CREATE INDEX IF NOT EXISTS message_notify_g_hpid ON public.message_notify (g_hpid) WHERE g_hpid IS NOT NULL;
CREATE INDEX IF NOT EXISTS message_notify_u_hcid ON public.message_notify (u_hcid) WHERE u_hcid IS NOT NULL;
CREATE INDEX IF NOT EXISTS message_notify_g_hcid ON public.message_notify (g_hcid) WHERE g_hcid IS NOT NULL;
CREATE INDEX IF NOT EXISTS message_notify_pmid ON public.message_notify (pmid) WHERE pmid IS NOT NULL;

-- board: the profile or the project of the post; who reacted, for a private message
CREATE OR REPLACE VIEW public.message_notifications AS
SELECT n.counter, n."to",
    CASE WHEN n.pmid IS NOT NULL THEN 'pm' WHEN gp.hpid IS NOT NULL THEN 'project' ELSE 'user' END AS place,
    CASE WHEN n.pmid IS NOT NULL THEN 'pm' WHEN gp.hpid IS NOT NULL THEN 'project' ELSE 'user' END || '_' || n.kind AS type,
    n."from", COALESCE(p."to", gp."to", n."from") AS board, COALESCE(p.pid, gp.pid) AS pid,
    COALESCE(p.hpid, gp.hpid) AS hpid, COALESCE(n.u_hcid, n.g_hcid) AS hcid, n.pmid, n.votes,
    n."time", n.to_notify
FROM public.message_notify n
LEFT JOIN public.comments c ON c.hcid = n.u_hcid
LEFT JOIN public.groups_comments gc ON gc.hcid = n.g_hcid
LEFT JOIN public.posts p ON p.hpid = COALESCE(n.u_hpid, c.hpid)
LEFT JOIN public.groups_posts gp ON gp.hpid = COALESCE(n.g_hpid, gc.hpid);
ALTER VIEW public.message_notifications OWNER TO nerdz;

-- The message of a row of the reactions or of the votes, in the columns of message_notify, with
-- "to" and what decides whether to notify it. tab is the table, id the message.
CREATE OR REPLACE FUNCTION public.message_notify_target(tab text, id bigint) RETURNS public.message_notify
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
    t message_notify;
BEGIN
    CASE
    WHEN tab IN ('reactions', 'thumbs') THEN t.u_hpid := id;
    WHEN tab IN ('groups_reactions', 'groups_thumbs') THEN t.g_hpid := id;
    WHEN tab IN ('comment_reactions', 'comment_thumbs') THEN t.u_hcid := id;
    WHEN tab IN ('groups_comment_reactions', 'groups_comment_thumbs') THEN t.g_hcid := id;
    ELSE t.pmid := id;
    END CASE;
    RETURN t;
END $$;
ALTER FUNCTION public.message_notify_target(text, bigint) OWNER TO nerdz;

-- Whether recipient turned off the notifications of the post of t, or the ones of sender in it
CREATE OR REPLACE FUNCTION public.message_notify_silenced(t public.message_notify, recipient bigint, sender bigint) RETURNS boolean
    LANGUAGE plpgsql STABLE
    AS $$
DECLARE
    post bigint;
BEGIN
    IF t.pmid IS NOT NULL THEN
        RETURN FALSE;
    END IF;
    IF t.u_hpid IS NOT NULL OR t.u_hcid IS NOT NULL THEN
        post := COALESCE(t.u_hpid, (SELECT hpid FROM comments WHERE hcid = t.u_hcid));
        RETURN EXISTS (SELECT 1 FROM posts_no_notify WHERE "user" = recipient AND hpid = post)
            OR EXISTS (SELECT 1 FROM comments_no_notify WHERE "to" = recipient AND "from" = sender AND hpid = post);
    END IF;
    post := COALESCE(t.g_hpid, (SELECT hpid FROM groups_comments WHERE hcid = t.g_hcid));
    RETURN EXISTS (SELECT 1 FROM groups_posts_no_notify WHERE "user" = recipient AND hpid = post)
        OR EXISTS (SELECT 1 FROM groups_comments_no_notify WHERE "to" = recipient AND "from" = sender AND hpid = post);
END $$;
ALTER FUNCTION public.message_notify_silenced(public.message_notify, bigint, bigint) OWNER TO nerdz;

-- TG_ARGV[0]: the column of the message (hpid, hcid, pmid)
CREATE OR REPLACE FUNCTION public.after_insert_reaction() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    t message_notify := message_notify_target(TG_TABLE_NAME, (to_jsonb(NEW) ->> TG_ARGV[0])::bigint);
BEGIN
    IF NEW."from" = NEW."to" OR message_notify_silenced(t, NEW."to", NEW."from") THEN
        RETURN NULL;
    END IF;
    INSERT INTO message_notify (kind, "to", "from", u_hpid, g_hpid, u_hcid, g_hcid, pmid)
    VALUES ('reaction', NEW."to", NEW."from", t.u_hpid, t.g_hpid, t.u_hcid, t.g_hcid, t.pmid)
    ON CONFLICT DO NOTHING;
    RETURN NULL;
END $$;
ALTER FUNCTION public.after_insert_reaction() OWNER TO nerdz;

-- The last reaction of a user to a message was taken back: nothing to notify, if it is unread.
-- Read, the row stays: reacting again is not news.
CREATE OR REPLACE FUNCTION public.after_delete_reaction() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    id bigint := (to_jsonb(OLD) ->> TG_ARGV[0])::bigint;
    t message_notify := message_notify_target(TG_TABLE_NAME, id);
    others boolean;
BEGIN
    EXECUTE format('SELECT EXISTS (SELECT 1 FROM %I WHERE %I = $1 AND "from" = $2)', TG_TABLE_NAME, TG_ARGV[0])
        INTO others USING id, OLD."from";
    IF NOT others THEN
        DELETE FROM message_notify n WHERE n.kind = 'reaction' AND n."from" = OLD."from" AND n.to_notify
            AND (n.u_hpid = t.u_hpid OR n.g_hpid = t.g_hpid OR n.u_hcid = t.u_hcid OR n.g_hcid = t.g_hcid OR n.pmid = t.pmid);
    END IF;
    RETURN NULL;
END $$;
ALTER FUNCTION public.after_delete_reaction() OWNER TO nerdz;

-- A vote changed (up to down) is an update: the votes are as many as before.
CREATE OR REPLACE FUNCTION public.after_insert_vote() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    id bigint := (to_jsonb(NEW) ->> TG_ARGV[0])::bigint;
    t message_notify := message_notify_target(TG_TABLE_NAME, id);
    n bigint;
BEGIN
    -- two votes at once would not count each other, and a multiple of 5 could be missed
    PERFORM pg_advisory_xact_lock(hashtextextended(TG_TABLE_NAME || ':' || id, 0));
    EXECUTE format('SELECT count(*) FROM %I WHERE %I = $1 AND vote <> 0', TG_TABLE_NAME, TG_ARGV[0]) INTO n USING id;
    IF n = 0 OR n % 5 <> 0 OR message_notify_silenced(t, NEW."to", NULL) THEN
        RETURN NULL;
    END IF;
    INSERT INTO message_notify AS m (kind, "to", votes, u_hpid, g_hpid, u_hcid, g_hcid, pmid)
    VALUES ('votes', NEW."to", n, t.u_hpid, t.g_hpid, t.u_hcid, t.g_hcid, t.pmid)
    ON CONFLICT (kind, "from", u_hpid, g_hpid, u_hcid, g_hcid, pmid) DO UPDATE
        SET votes = EXCLUDED.votes, "time" = EXCLUDED."time", to_notify = TRUE
        WHERE m.votes < EXCLUDED.votes;
    RETURN NULL;
END $$;
ALTER FUNCTION public.after_insert_vote() OWNER TO nerdz;

DO $$
DECLARE
    t record;
BEGIN
    FOR t IN SELECT * FROM (VALUES
        ('reactions', 'hpid'), ('groups_reactions', 'hpid'), ('comment_reactions', 'hcid'),
        ('groups_comment_reactions', 'hcid'), ('pm_reactions', 'pmid')
    ) AS v(tab, key) LOOP
        EXECUTE format('CREATE OR REPLACE TRIGGER %I AFTER INSERT ON public.%I
            FOR EACH ROW EXECUTE FUNCTION public.after_insert_reaction(%L)', 'after_insert_' || t.tab, t.tab, t.key);
        EXECUTE format('CREATE OR REPLACE TRIGGER %I AFTER DELETE ON public.%I
            FOR EACH ROW EXECUTE FUNCTION public.after_delete_reaction(%L)', 'after_delete_' || t.tab, t.tab, t.key);
    END LOOP;
    -- not pm_thumbs: only two users can vote a private message
    FOR t IN SELECT * FROM (VALUES
        ('thumbs', 'hpid'), ('groups_thumbs', 'hpid'), ('comment_thumbs', 'hcid'), ('groups_comment_thumbs', 'hcid')
    ) AS v(tab, key) LOOP
        EXECUTE format('CREATE OR REPLACE TRIGGER %I AFTER INSERT ON public.%I
            FOR EACH ROW EXECUTE FUNCTION public.after_insert_vote(%L)', 'after_insert_' || t.tab, t.tab, t.key);
    END LOOP;
END $$;

-- The live and push notifications, as trigger_json_notification (004) does for the others. Every
-- value is a string. message is the text of the message reacted to, or voted.
CREATE OR REPLACE FUNCTION public.trigger_message_notification() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    v message_notifications;
    payload jsonb;
BEGIN
    SELECT * INTO v FROM message_notifications WHERE counter = NEW.counter;
    payload := jsonb_strip_nulls(jsonb_build_object(
        'type', v.type,
        'timestamp', EXTRACT(EPOCH FROM v."time")::text,
        'profile', CASE WHEN v.place = 'user' THEN (SELECT username FROM users WHERE counter = v.board) END,
        'project', CASE WHEN v.place = 'project' THEN (SELECT name FROM groups WHERE counter = v.board) END,
        'pid', v.pid::text,
        'hcid', v.hcid::text,
        'pmid', v.pmid::text,
        'votes', v.votes::text,
        'message', notification_text(COALESCE(
            (SELECT message FROM posts WHERE hpid = NEW.u_hpid),
            (SELECT message FROM groups_posts WHERE hpid = NEW.g_hpid),
            (SELECT message FROM comments WHERE hcid = NEW.u_hcid),
            (SELECT message FROM groups_comments WHERE hcid = NEW.g_hcid),
            (SELECT message FROM pms WHERE pmid = NEW.pmid)))
    )) || COALESCE((SELECT jsonb_build_object('username', username, 'name', name, 'surname', surname)
        FROM users WHERE counter = v."from"), '{}');
    PERFORM pg_notify('u' || NEW."to", '{"data": ' || payload::text || '}');
    PERFORM pg_notify('nerdz_notifications', jsonb_build_object('to', NEW."to", 'data', payload)::text);
    RETURN NULL;
END $$;
ALTER FUNCTION public.trigger_message_notification() OWNER TO nerdz;

CREATE OR REPLACE TRIGGER after_insert_message_notify AFTER INSERT ON public.message_notify
    FOR EACH ROW EXECUTE FUNCTION public.trigger_message_notification();
CREATE OR REPLACE TRIGGER after_update_message_notify AFTER UPDATE ON public.message_notify
    FOR EACH ROW WHEN (NEW.to_notify AND NEW.votes > OLD.votes) EXECUTE FUNCTION public.trigger_message_notification();

-- the read events (006)
CREATE OR REPLACE TRIGGER message_notify_read_update AFTER UPDATE ON public.message_notify
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows
    FOR EACH STATEMENT EXECUTE FUNCTION public.trigger_read_event('to', 'to_notify', 'notification');
CREATE OR REPLACE TRIGGER message_notify_read_delete AFTER DELETE ON public.message_notify
    REFERENCING OLD TABLE AS old_rows
    FOR EACH STATEMENT EXECUTE FUNCTION public.trigger_read_event('to', 'to_notify', 'notification');

-- The history (003): the comment, the private message and the number of votes of the new types
ALTER TABLE public.notification_history
    ADD COLUMN IF NOT EXISTS hcid bigint,
    ADD COLUMN IF NOT EXISTS pmid bigint,
    ADD COLUMN IF NOT EXISTS votes integer;
DROP INDEX IF EXISTS public.notification_history_unique;
CREATE UNIQUE INDEX notification_history_unique ON public.notification_history
    ("to", type, COALESCE("from", 0), board, COALESCE(hpid, 0), "time", COALESCE(hcid, 0), COALESCE(pmid, 0));

-- The reactions and the votes at place (user, project, pm) are read: the ones of a post and its
-- comments, or of a sender. NULL matches everything.
CREATE OR REPLACE FUNCTION public.notifications_read_messages(me bigint, at_place text, post bigint, sender bigint) RETURNS void
    LANGUAGE sql AS $$
    WITH read AS (
        UPDATE message_notify n SET to_notify = FALSE FROM message_notifications v
        WHERE v.counter = n.counter AND n."to" = me AND n.to_notify AND v.place = at_place
            AND (post IS NULL OR v.hpid = post) AND (sender IS NULL OR n."from" = sender)
        RETURNING v.*
    )
    INSERT INTO notification_history ("to", type, "from", board, hpid, hcid, pmid, votes, "time")
    SELECT me, type, "from", board, hpid, hcid, pmid, votes, "time" FROM read
    ON CONFLICT DO NOTHING;
$$;
ALTER FUNCTION public.notifications_read_messages(bigint, text, bigint, bigint) OWNER TO nerdz;

-- The functions of 003, with the reactions and the votes.
CREATE OR REPLACE FUNCTION public.notifications_read_post(me bigint, post bigint, project boolean) RETURNS void
    LANGUAGE plpgsql AS $$
BEGIN
    PERFORM notifications_read_comments(me, post, project);
    PERFORM notifications_read_messages(me, CASE WHEN project THEN 'project' ELSE 'user' END, post, NULL);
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
    WHEN 'pm_reaction' THEN
        PERFORM notifications_read_messages(me, 'pm', NULL, sender);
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
    PERFORM notifications_read_one(me, 'pm_reaction', NULL, NULL);
END $$;

COMMIT;
