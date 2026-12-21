-- Search in posts and comments. Run it once, as the owner of the schema (postgres), before
-- deploying the API that uses it:
--   psql -U postgres -d nerdz < db/migrations/010_search.sql
--
-- A comment has the language of its post: the clients set it (or not: nerdz.eu leaves the
-- default, 'en') and the database now sets it, on insert and when the post changes language.
-- The existing comments take the language of their post.
--
-- Search matches a message (post or comment) when
--   - its words match the words of the query (full text search, in the language of the
--     message: search_vector), the query read in every language of the website (search_query);
--   - or it contains the query as written, case ignored (ILIKE, as before this migration).
-- Both use an index: GIN on search_vector(lang, message) and GIN trigram on message.
--
-- The indexes on the biggest tables take time: the tables are locked for writes while they are
-- built. To build them without the lock, run the CREATE INDEX statements alone, before this
-- file, with CONCURRENTLY (not in a transaction): IF NOT EXISTS skips them here.
BEGIN;

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

-- search_config is the text search configuration of a language of the website: the ones
-- without a stemmer in PostgreSQL (hr) use simple, the words as written.
CREATE OR REPLACE FUNCTION public.search_config(lang text) RETURNS regconfig
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$
SELECT CASE lang
    WHEN 'en' THEN 'pg_catalog.english'
    WHEN 'it' THEN 'pg_catalog.italian'
    WHEN 'de' THEN 'pg_catalog.german'
    WHEN 'pt' THEN 'pg_catalog.portuguese'
    WHEN 'ro' THEN 'pg_catalog.romanian'
    ELSE 'pg_catalog.simple'
END::regconfig
$$;

-- search_vector is the document of a message: the indexes are on it, the queries use it as is
CREATE OR REPLACE FUNCTION public.search_vector(lang text, message text) RETURNS tsvector
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$
SELECT to_tsvector(public.search_config(lang), message)
$$;

-- search_query is the query q (web search syntax: "a phrase", -excluded, or) read in every
-- language: the reader does not say in which language the messages are written
CREATE OR REPLACE FUNCTION public.search_query(q text) RETURNS tsquery
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$
SELECT websearch_to_tsquery('pg_catalog.english', q)
    || websearch_to_tsquery('pg_catalog.italian', q)
    || websearch_to_tsquery('pg_catalog.german', q)
    || websearch_to_tsquery('pg_catalog.portuguese', q)
    || websearch_to_tsquery('pg_catalog.romanian', q)
    || websearch_to_tsquery('pg_catalog.simple', q)
$$;

-- comments: the language of the post
CREATE OR REPLACE FUNCTION public.comment_lang() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_TABLE_NAME = 'comments' THEN
        SELECT lang INTO NEW.lang FROM posts WHERE hpid = NEW.hpid;
    ELSE
        SELECT lang INTO NEW.lang FROM groups_posts WHERE hpid = NEW.hpid;
    END IF;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS before_insert_comment_lang ON public.comments;
CREATE TRIGGER before_insert_comment_lang BEFORE INSERT ON public.comments
    FOR EACH ROW EXECUTE FUNCTION public.comment_lang();
DROP TRIGGER IF EXISTS before_insert_groups_comment_lang ON public.groups_comments;
CREATE TRIGGER before_insert_groups_comment_lang BEFORE INSERT ON public.groups_comments
    FOR EACH ROW EXECUTE FUNCTION public.comment_lang();

CREATE OR REPLACE FUNCTION public.post_lang() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_TABLE_NAME = 'posts' THEN
        UPDATE comments SET lang = NEW.lang WHERE hpid = NEW.hpid AND lang <> NEW.lang;
    ELSE
        UPDATE groups_comments SET lang = NEW.lang WHERE hpid = NEW.hpid AND lang <> NEW.lang;
    END IF;
    RETURN NULL;
END $$;

DROP TRIGGER IF EXISTS after_update_post_lang ON public.posts;
CREATE TRIGGER after_update_post_lang AFTER UPDATE OF lang ON public.posts
    FOR EACH ROW WHEN (NEW.lang <> OLD.lang) EXECUTE FUNCTION public.post_lang();
DROP TRIGGER IF EXISTS after_update_groups_post_lang ON public.groups_posts;
CREATE TRIGGER after_update_groups_post_lang AFTER UPDATE OF lang ON public.groups_posts
    FOR EACH ROW WHEN (NEW.lang <> OLD.lang) EXECUTE FUNCTION public.post_lang();

-- the existing comments (the update triggers of comments run only when the message changes)
UPDATE public.comments c SET lang = p.lang FROM public.posts p
    WHERE p.hpid = c.hpid AND c.lang <> p.lang;
UPDATE public.groups_comments c SET lang = p.lang FROM public.groups_posts p
    WHERE p.hpid = c.hpid AND c.lang <> p.lang;

-- the indexes
CREATE INDEX IF NOT EXISTS posts_search_idx ON public.posts USING gin (public.search_vector(lang, message));
CREATE INDEX IF NOT EXISTS groups_posts_search_idx ON public.groups_posts USING gin (public.search_vector(lang, message));
CREATE INDEX IF NOT EXISTS comments_search_idx ON public.comments USING gin (public.search_vector(lang, message));
CREATE INDEX IF NOT EXISTS groups_comments_search_idx ON public.groups_comments USING gin (public.search_vector(lang, message));

CREATE INDEX IF NOT EXISTS posts_message_trgm_idx ON public.posts USING gin (message public.gin_trgm_ops);
CREATE INDEX IF NOT EXISTS groups_posts_message_trgm_idx ON public.groups_posts USING gin (message public.gin_trgm_ops);
CREATE INDEX IF NOT EXISTS comments_message_trgm_idx ON public.comments USING gin (message public.gin_trgm_ops);
CREATE INDEX IF NOT EXISTS groups_comments_message_trgm_idx ON public.groups_comments USING gin (message public.gin_trgm_ops);

-- search_pattern is the ILIKE pattern of the messages that contain q
CREATE OR REPLACE FUNCTION public.search_pattern(q text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$
SELECT '%' || replace(replace(replace(q, '\', '\\'), '%', '\%'), '_', '\_') || '%'
$$;

-- search_matches returns the messages (posts, and posts through their comments) that match q.
-- type is 1 for the posts of users, 0 for those of projects (as in the messages view); hcid is
-- the comment that matched (NULL when it is the post). A message can be returned twice, when
-- it matches both ways: group them. rank is the rank of the words that match (ts_rank), when
-- ranked: computing it reads the words of every message that matches. A message that only
-- contains q (ILIKE) has rank 0. The comments written by the users in the blacklist of
-- viewer are not read. Who can see the posts is the business of the caller.
--
-- Each way of matching has its own query, on its own index: in one query (OR) the rows found by
-- an index are checked by the other condition too, and to check the words of a message they
-- have to be read again (to_tsvector).
CREATE OR REPLACE FUNCTION public.search_matches(q text, viewer bigint, ranked boolean DEFAULT false)
    RETURNS TABLE(type integer, hpid bigint, hcid bigint, rank real)
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$
SELECT 1, m.hpid, NULL::bigint, CASE WHEN ranked THEN ts_rank(public.search_vector(m.lang, m.message), public.search_query(q)) ELSE 0 END
    FROM public.posts m WHERE public.search_vector(m.lang, m.message) @@ public.search_query(q)
UNION ALL
SELECT 1, m.hpid, NULL::bigint, 0
    FROM public.posts m WHERE m.message ILIKE public.search_pattern(q)
UNION ALL
SELECT 0, m.hpid, NULL::bigint, CASE WHEN ranked THEN ts_rank(public.search_vector(m.lang, m.message), public.search_query(q)) ELSE 0 END
    FROM public.groups_posts m WHERE public.search_vector(m.lang, m.message) @@ public.search_query(q)
UNION ALL
SELECT 0, m.hpid, NULL::bigint, 0
    FROM public.groups_posts m WHERE m.message ILIKE public.search_pattern(q)
UNION ALL
SELECT 1, m.hpid, m.hcid, CASE WHEN ranked THEN ts_rank(public.search_vector(m.lang, m.message), public.search_query(q)) ELSE 0 END
    FROM public.comments m WHERE public.search_vector(m.lang, m.message) @@ public.search_query(q)
    AND m."from" NOT IN (SELECT "to" FROM public.blacklist WHERE "from" = viewer)
UNION ALL
SELECT 1, m.hpid, m.hcid, 0
    FROM public.comments m WHERE m.message ILIKE public.search_pattern(q)
    AND m."from" NOT IN (SELECT "to" FROM public.blacklist WHERE "from" = viewer)
UNION ALL
SELECT 0, m.hpid, m.hcid, CASE WHEN ranked THEN ts_rank(public.search_vector(m.lang, m.message), public.search_query(q)) ELSE 0 END
    FROM public.groups_comments m WHERE public.search_vector(m.lang, m.message) @@ public.search_query(q)
    AND m."from" NOT IN (SELECT "to" FROM public.blacklist WHERE "from" = viewer)
UNION ALL
SELECT 0, m.hpid, m.hcid, 0
    FROM public.groups_comments m WHERE m.message ILIKE public.search_pattern(q)
    AND m."from" NOT IN (SELECT "to" FROM public.blacklist WHERE "from" = viewer)
$$;

COMMIT;
