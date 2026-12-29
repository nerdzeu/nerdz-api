-- trends(): the hashtags people talk about now, for GET /search/trends and for the website.
-- user_hashtags(): the hashtags a user uses the most, for GET /users/:id/hashtags and their profile.
-- Run it once, as the owner of the schema (postgres), BEFORE deploying nerdz-api 1.18.0 and the
-- website that calls it. The versions before them work with it too.
--   psql -U postgres -d nerdz < db/migrations/028_trends.sql
-- It can run again.
BEGIN;

-- trends reads the comments of the last year only
CREATE INDEX IF NOT EXISTS comments_time_idx ON public.comments ("time");

-- The score of a hashtag is the sum, for each person, of ln(1 + the value of what they did):
--   * using it in a post or in a comment is worth 1, once for each post;
--   * a comment to a post, after the post got the hashtag, is worth 0.3;
--   * both halve every 30 days, and are multiplied by (up + 2) / (up + down + 2), the votes of the
--     post: the negative ones lower the score, and never cancel it.
-- The logarithm is for each person: many people are worth more than one who writes a lot.
-- The hashtags of the hidden projects don't count. Under 0.1 (a hashtag used once by one person,
-- after about 100 days) it is not a trend: there can be less than max_tags, or none.
CREATE OR REPLACE FUNCTION public.trends(max_tags integer DEFAULT 10)
RETURNS TABLE(tag text, people bigint, score double precision)
    LANGUAGE sql STABLE
    AS $$
WITH tags AS (
    SELECT c.u_hpid, c.g_hpid, lower(c.tag) AS tag, c."from" AS usr, min(c."time") AS at
    FROM posts_classification c
    WHERE c.g_hpid IS NULL OR EXISTS (
        SELECT 1 FROM groups_posts p JOIN groups g ON g.counter = p."to"
        WHERE p.hpid = c.g_hpid AND g.visible
    )
    GROUP BY 1, 2, 3, 4
), tagged AS (
    SELECT t.u_hpid, t.g_hpid, t.tag, min(t.at) AS at FROM tags t GROUP BY 1, 2, 3
), actions AS (
    SELECT t.u_hpid, t.g_hpid, t.tag, t.usr, t.at, 1.0 AS weight FROM tags t WHERE t.usr IS NOT NULL
    UNION ALL
    SELECT t.u_hpid, t.g_hpid, t.tag, c."from", c."time", 0.3
    FROM tagged t JOIN comments c ON c.hpid = t.u_hpid AND c."time" > t.at
    UNION ALL
    SELECT t.u_hpid, t.g_hpid, t.tag, c."from", c."time", 0.3
    FROM tagged t JOIN groups_comments c ON c.hpid = t.g_hpid AND c."time" > t.at
), recent AS (
    SELECT a.*, extract(epoch FROM (now() AT TIME ZONE 'utc') - a.at)::float8 / 86400 AS days
    FROM actions a
    WHERE a.at > (now() AT TIME ZONE 'utc') - interval '1 year'
), votes AS (
    SELECT p.u_hpid, p.g_hpid, count(*) FILTER (WHERE v.vote > 0) AS up, count(*) FILTER (WHERE v.vote < 0) AS down
    FROM (SELECT DISTINCT r.u_hpid, r.g_hpid FROM recent r) p
    JOIN LATERAL (
        SELECT vote FROM thumbs WHERE hpid = p.u_hpid
        UNION ALL
        SELECT vote FROM groups_thumbs WHERE hpid = p.g_hpid
    ) v ON true
    GROUP BY 1, 2
), people AS (
    SELECT r.tag, r.usr, sum(
        r.weight
        * (coalesce(v.up, 0) + 2.0) / (coalesce(v.up, 0) + coalesce(v.down, 0) + 2.0)
        * power(0.5::float8, greatest(r.days, 0) / 30)
    ) AS value
    FROM recent r LEFT JOIN votes v
        ON v.u_hpid IS NOT DISTINCT FROM r.u_hpid AND v.g_hpid IS NOT DISTINCT FROM r.g_hpid
    GROUP BY 1, 2
)
SELECT p.tag, count(*), sum(ln(1 + p.value))::float8 AS score
FROM people p
GROUP BY p.tag
HAVING sum(ln(1 + p.value)) > 0.1
ORDER BY score DESC, p.tag
LIMIT max_tags
$$;

ALTER FUNCTION public.trends(integer) OWNER TO postgres;
GRANT ALL ON FUNCTION public.trends(integer) TO nerdz;

-- The hashtags usr used in the most posts (theirs, or with a comment of theirs), and when last.
-- Never the ones of the hidden projects; a guest doesn't see the ones of the private boards and
-- projects either, as in the search.
CREATE OR REPLACE FUNCTION public.user_hashtags(usr bigint, guest boolean, max_tags integer DEFAULT 10)
RETURNS TABLE(tag text, posts bigint, last timestamp without time zone)
    LANGUAGE sql STABLE
    AS $$
SELECT lower(c.tag), count(DISTINCT (c.u_hpid, c.g_hpid)) AS posts, max(c."time") AS last
FROM posts_classification c
LEFT JOIN posts p ON p.hpid = c.u_hpid
LEFT JOIN users board ON board.counter = p."to"
LEFT JOIN groups_posts gp ON gp.hpid = c.g_hpid
LEFT JOIN groups project ON project.counter = gp."to"
WHERE c."from" = usr
    AND (c.g_hpid IS NULL OR project.visible)
    AND NOT (guest AND (coalesce(board.private, false) OR coalesce(project.private, false)))
GROUP BY lower(c.tag)
ORDER BY posts DESC, last DESC, lower(c.tag)
LIMIT max_tags
$$;

ALTER FUNCTION public.user_hashtags(bigint, boolean, integer) OWNER TO postgres;
GRANT ALL ON FUNCTION public.user_hashtags(bigint, boolean, integer) TO nerdz;

COMMIT;
