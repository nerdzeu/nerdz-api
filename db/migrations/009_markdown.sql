-- Messages in Markdown (nerdz.eu tools/markdown/PLAN.md). Run it once, as the owner of the
-- schema (postgres), in the transaction that converts the stored messages:
--   psql -U postgres -d nerdz < db/migrations/009_markdown.sql
--
-- Messages are stored as written, no longer HTML-escaped, and in Markdown: the functions that
-- read them for hashtags and mentions follow. What they read is the same as before: a
-- hashtag or a mention in code, in the address of a link or in a formula is neither; the
-- language of a block of code (```lang) and the label of a spoiler ([spoiler=label], kept
-- from BBCode) are hashtags of the post. [user]name[/user] and [project]name[/project] are
-- kept from BBCode, as [commentquote=…] (notification_text, unchanged).
--
-- hashtag and mention built their queries by pasting the quoted message in them: they take it
-- as a parameter now.
BEGIN;

-- strip_tags returns message without what holds no hashtag nor mention: its blocks of code,
-- code spans, formulas, the addresses of its links and its bare addresses.
CREATE OR REPLACE FUNCTION public.strip_tags(message text) RETURNS text
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
line text;
fence text := NULL;
opening text[];
lines text[] := '{}';
ret text;
BEGIN
    -- blocks of code, fenced by ``` or ~~~ (CommonMark): a line at a time, the fence open or not
    FOREACH line IN ARRAY string_to_array(coalesce(message, ''), E'\n') LOOP
        IF fence IS NULL THEN
            opening := regexp_match(line, '^ {0,3}(`{3,}|~{3,})');
            IF opening IS NOT NULL THEN
                fence := opening[1];
                line := '';
            END IF;
        ELSE
            IF line ~ ('^ {0,3}' || left(fence, 1) || '{' || length(fence) || ',}[ \t]*$') THEN
                fence := NULL;
            END IF;
            line := '';
        END IF;
        lines := lines || line;
    END LOOP;
    ret := array_to_string(lines, E'\n');
    -- code spans, formulas
    ret := regexp_replace(ret, '`+[^`]*`+', ' ', 'g');
    ret := regexp_replace(ret, '\[m\].*?\[/m\]', ' ', 'gi');
    ret := regexp_replace(ret, '\[math\].*?\[/math\]', ' ', 'gi');
    -- the address of a link or an image (its text stays), autolinks, bare addresses
    ret := regexp_replace(ret, '\]\([^)]*\)', '] ', 'g');
    ret := regexp_replace(ret, '<[a-z][a-z0-9+.-]*:[^ <>]*>', ' ', 'gi');
    ret := regexp_replace(ret, '(?:https?://|www\.)[^[:space:]<>]*', ' ', 'gi');
    RETURN ret;
END $$;

ALTER FUNCTION public.strip_tags(text) OWNER TO postgres;
GRANT ALL ON FUNCTION public.strip_tags(text) TO nerdz;

-- hashtag classifies the post hpid with the hashtags of message: #tag outside code, the
-- languages of its blocks of code and the labels of its spoilers.
CREATE OR REPLACE FUNCTION public.hashtag(message text, hpid bigint, grp boolean, from_u bigint, m_time timestamp without time zone) RETURNS void
    LANGUAGE plpgsql
    AS $$
DECLARE
field text := CASE WHEN grp THEN 'g_hpid' ELSE 'u_hpid' END;
tag constant text := '((?![\d]+[[^\w]+|])[\w]{1,44})';
BEGIN
    EXECUTE format('
        INSERT INTO posts_classification(%1$I, "from", time, tag)
        SELECT DISTINCT $1, $2, $3::timestamptz, ''#'' || t.m[1] FROM (
            SELECT regexp_matches(strip_tags($4), ''(?:\s|^|\W)#'' || $5, ''gi'') AS m
            UNION ALL
            SELECT regexp_matches($4, ''\[spoiler='' || $5 || ''\]'', ''gi'')
            UNION ALL
            SELECT regexp_matches($4, ''(?:^|\n) {0,3}(?:`{3,}|~{3,})[ \t]*'' || $5, ''gi'')
        ) t
        WHERE NOT EXISTS (
            SELECT 1 FROM posts_classification p
            WHERE p.%1$I = $1 AND p.tag = ''#'' || t.m[1] AND p."from" = $2 -- the user of the tag, even if the tag exists
        )', field)
    USING hpid, from_u, m_time, message, tag;
END $$;

ALTER FUNCTION public.hashtag(text, bigint, boolean, bigint, timestamp without time zone) OWNER TO postgres;
GRANT ALL ON FUNCTION public.hashtag(text, bigint, boolean, bigint, timestamp without time zone) TO nerdz;

-- mention notifies the users mentioned in message, as before
CREATE OR REPLACE FUNCTION public.mention(me bigint, message text, hpid bigint, grp boolean)
 RETURNS void
 LANGUAGE plpgsql
AS $function$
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
    (SELECT "to" FROM "' || posts_notify_tbl || '" WHERE hpid = ' || hpid || ')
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
            RETURN;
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

-- if here and mentions does not exists, insert
EXECUTE 'INSERT INTO mentions(' || field || ' , "from", "to")
SELECT ' || hpid || ', ' || me || ', '|| other ||'
WHERE NOT EXISTS (
    SELECT 1 FROM mentions
    WHERE "' || field || '" = ' || hpid || ' AND "to" = ' || other || '
)';

END LOOP;

END $function$;

ALTER FUNCTION public.mention(bigint, text, bigint, boolean) OWNER TO postgres;
GRANT ALL ON FUNCTION public.mention(bigint, text, bigint, boolean) TO nerdz;

COMMIT;
