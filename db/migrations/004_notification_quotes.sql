-- The text of comments, posts and mentions in the notification payload without the quoted
-- comments. Run it once, as the owner of the schema (postgres):
--   psql -U postgres -d nerdz < db/migrations/004_notification_quotes.sql
--
-- A quoted comment is expanded on save into
--   [commentquote=[user]bob[/user] [small][url="…#c34"]→ c34[/url][/small]]…[/commentquote]
-- and the previews of push and live notifications drop it. The payload carried the first 300
-- characters of the message, often cut inside the first quote: the closing tag was lost and
-- the preview showed the header and the quoted text instead of the reply. The quoted comments
-- are now dropped before the text is cut, as the previews of the notification list do
-- (Notification::preview of nerdz.eu, utils.Preview).
BEGIN;

-- notification_text returns message without its quoted comments, innermost first, cut to 300
-- characters: pg_notify payloads must stay under 8000 bytes.
CREATE OR REPLACE FUNCTION public.notification_text(message text) RETURNS text
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
quoted constant text := '\[commentquote=(?:(?!\[commentquote=).)*?\[/commentquote\]';
i int := 0;
BEGIN
    WHILE i < 10 AND message ~* quoted LOOP
        message := regexp_replace(message, quoted, ' ', 'i');
        i := i + 1;
    END LOOP;
    RETURN left(message, 300);
END $$;

ALTER FUNCTION public.notification_text(text) OWNER TO postgres;
GRANT ALL ON FUNCTION public.notification_text(text) TO nerdz;

-- the function of 001_mobile_app.sql, with notification_text in place of left(…, 300)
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
        vals[5] := notification_text(NEW.message);
    ELSIF what = 'user_comment' THEN
        keys[5] := 'message';
        SELECT notification_text(message) INTO tmp FROM comments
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
        SELECT notification_text(message) INTO tmp FROM posts WHERE hpid = NEW.hpid;
        vals[7] := tmp;
    ELSIF what = 'project_comment' THEN
        keys[5] := 'message';
        SELECT notification_text(message) INTO tmp FROM groups_comments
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
        SELECT notification_text(message) INTO tmp FROM groups_posts WHERE hpid = NEW.hpid;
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
        SELECT notification_text(m.message) INTO tmp FROM (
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
        SELECT notification_text(m.message) INTO tmp FROM (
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
