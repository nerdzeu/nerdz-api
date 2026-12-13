-- Migration for the NERDZ mobile app. Run it once, as the owner of the schema (postgres):
--   psql -U postgres -d nerdz < db/migrations/001_mobile_app.sql
BEGIN;

-- 1. PKCE (RFC 7636) for the authorization code flow: public clients (mobile apps) cannot
--    keep a secret, so the code is bound to a verifier only the requesting app knows.
ALTER TABLE public.oauth2_authorize
    ADD COLUMN IF NOT EXISTS code_challenge text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS code_challenge_method varchar(10) NOT NULL DEFAULT '';

-- 2. Devices that receive push notifications (Firebase Cloud Messaging tokens).
CREATE TABLE IF NOT EXISTS public.push_devices (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
    client_id bigint REFERENCES public.oauth2_clients(id) ON DELETE CASCADE,
    token text NOT NULL UNIQUE,
    platform varchar(16) NOT NULL DEFAULT 'android',
    created_at timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now()),
    last_seen timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now())
);
CREATE INDEX IF NOT EXISTS push_devices_user_id_idx ON public.push_devices(user_id);
ALTER TABLE public.push_devices OWNER TO nerdz;

-- 3. Real time notifications.
--    The old function sent every event to 'u' || NEW."to", which for the project_* events is
--    a project id, not a user. Now the event goes to the right users:
--      project_follower        -> the owners of the project
--      project_member/_owner   -> the user that became member/owner ("from")
--    Each event is also published on the 'nerdz_notifications' channel as
--      {"to": <user id>, "data": {...}}
--    so a single listener (the API) can serve websockets and push notifications for everybody.
--    The text of comments, posts, news and mentions travels with the event (as in the schema of
--    nerdzeu/docker), so clients can show a preview of it.
--    Messages are cut to 300 characters: pg_notify payloads must stay under 8000 bytes, and an
--    oversized payload would make the INSERT that fired the trigger fail.
CREATE OR REPLACE FUNCTION public.trigger_json_notification() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
keys text[];
vals text[];
other_info record;
what text;
tmp text;
payload jsonb;
recipient bigint;
BEGIN
    what = TG_ARGV[0];

    keys[0] := 'type';
    vals[0] := what;

    IF what <> 'project_post' THEN
        keys[1] := 'username';
        keys[2] := 'name';
        keys[3] := 'surname';
        keys[4] := 'timestamp';
        SELECT username,name,surname from users where counter = NEW."from" INTO other_info;

        vals[1] := other_info.username;
        vals[2] := other_info.name;
        vals[3] := other_info.surname;
        vals[4] := EXTRACT(EPOCH FROM NEW.time);
    END IF;

    IF what = 'pm' THEN
        keys[5] := 'message';
        vals[5] := left(NEW.message, 300);
    ELSIF what = 'user_comment' THEN
        keys[5] := 'message';
        SELECT left(message, 300) INTO tmp FROM comments
        WHERE hpid = NEW.hpid AND "from" = NEW."from"
        ORDER BY hcid DESC LIMIT 1;
        vals[5] := tmp;

        keys[6] := 'profile';
        keys[7] := 'pid';

        SELECT u.username INTO tmp FROM users u WHERE u.counter = (
            SELECT "to" FROM posts WHERE hpid = NEW.hpid);
        vals[6] := tmp;

        SELECT pid INTO tmp FROM posts WHERE hpid = NEW.hpid;
        vals[7] := tmp;
    ELSIF what = 'user_post' THEN
        keys[5] := 'profile';
        keys[6] := 'pid';
        SELECT username INTO tmp FROM users WHERE counter = NEW."to";
        vals[5] := tmp;

        SELECT pid INTO tmp FROM posts WHERE hpid = NEW.hpid;
        vals[6] := tmp;

        keys[7] := 'message';
        SELECT left(message, 300) INTO tmp FROM posts WHERE hpid = NEW.hpid;
        vals[7] := tmp;
    ELSIF what = 'project_comment' THEN
        keys[5] := 'message';
        SELECT left(message, 300) INTO tmp FROM groups_comments
        WHERE hpid = NEW.hpid AND "from" = NEW."from"
        ORDER BY hcid DESC LIMIT 1;
        vals[5] := tmp;

        keys[6] := 'project';
        keys[7] := 'pid';

        SELECT g.name INTO tmp FROM groups g WHERE g.counter = (
            SELECT "to" FROM groups_posts WHERE hpid = NEW.hpid);
        vals[6] := tmp;

        SELECT pid INTO tmp FROM groups_posts WHERE hpid = NEW.hpid;
        vals[7] := tmp;
    ELSIF what = 'project_post' THEN
        keys[1] := 'project';
        SELECT name INTO tmp FROM groups WHERE counter = NEW."from";
        vals[1] := tmp;

        keys[2] := 'pid';
        SELECT pid INTO tmp FROM groups_posts WHERE hpid = NEW.hpid;
        vals[2] := tmp;

        keys[3] := 'username';
        SELECT u.username INTO tmp FROM users u WHERE u.counter = (
            SELECT "from" FROM groups_posts WHERE hpid = NEW.hpid);
        vals[3] := tmp;

        keys[4] := 'timestamp';
        vals[4] := EXTRACT(EPOCH FROM NEW.time);

        keys[5] := 'message';
        SELECT left(message, 300) INTO tmp FROM groups_posts WHERE hpid = NEW.hpid;
        vals[5] := tmp;
    ELSIF what = 'follower' THEN
        -- nothing to do, keys[0...4] are enough
        NULL;
    ELSIF what IN ('project_follower', 'project_member', 'project_owner') THEN
        keys[5] := 'project';
        SELECT name INTO tmp FROM groups WHERE counter = NEW."to";
        vals[5] := tmp;
    ELSIF what = 'user_mention' THEN
        keys[5] := 'profile';
        keys[6] := 'pid';
        SELECT username INTO tmp FROM users WHERE counter = (
            SELECT "to" FROM posts WHERE hpid = NEW.u_hpid);
        vals[5] := tmp;

        SELECT pid INTO tmp FROM posts WHERE hpid = NEW.u_hpid;
        vals[6] := tmp;

        -- the mention is in the post or in a comment: the newest message of its author there
        keys[7] := 'message';
        SELECT left(m.message, 300) INTO tmp FROM (
            SELECT message, "time" FROM posts WHERE hpid = NEW.u_hpid AND "from" = NEW."from"
            UNION ALL
            SELECT message, "time" FROM comments WHERE hpid = NEW.u_hpid AND "from" = NEW."from"
        ) m ORDER BY m."time" DESC LIMIT 1;
        vals[7] := tmp;
    ELSIF what = 'project_mention' THEN
        keys[5] := 'project';
        keys[6] := 'pid';
        SELECT name INTO tmp FROM groups WHERE counter = (
            SELECT "to" FROM groups_posts WHERE hpid = NEW.g_hpid);
        vals[5] := tmp;

        SELECT pid INTO tmp FROM groups_posts WHERE hpid = NEW.g_hpid;
        vals[6] := tmp;

        keys[7] := 'message';
        SELECT left(m.message, 300) INTO tmp FROM (
            SELECT message, "time" FROM groups_posts WHERE hpid = NEW.g_hpid AND "from" = NEW."from"
            UNION ALL
            SELECT message, "time" FROM groups_comments WHERE hpid = NEW.g_hpid AND "from" = NEW."from"
        ) m ORDER BY m."time" DESC LIMIT 1;
        vals[7] := tmp;
    ELSE
        RETURN NULL;
    END IF;

    payload := jsonb_object(keys, vals);

    IF what = 'project_follower' THEN
        FOR recipient IN SELECT "from" FROM groups_owners WHERE "to" = NEW."to" LOOP
            PERFORM pg_notify('u' || recipient, '{"data": ' || payload::text || '}');
            PERFORM pg_notify('nerdz_notifications', jsonb_build_object('to', recipient, 'data', payload)::text);
        END LOOP;
        RETURN NULL;
    END IF;

    IF what IN ('project_member', 'project_owner') THEN
        recipient := NEW."from";
    ELSE
        recipient := NEW."to";
    END IF;

    PERFORM pg_notify('u' || recipient, '{"data": ' || payload::text || '}');
    PERFORM pg_notify('nerdz_notifications', jsonb_build_object('to', recipient, 'data', payload)::text);
    RETURN NULL;
END $$;

ALTER FUNCTION public.trigger_json_notification() OWNER TO postgres;
GRANT ALL ON FUNCTION public.trigger_json_notification() TO nerdz;

COMMIT;
