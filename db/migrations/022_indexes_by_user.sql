-- Indexes for what was read with a scan of the whole table: the votes of a post, the votes a user
-- got, the comments and the posts of a user, the private messages of a user.
-- Run it once, as the owner of the schema (postgres), before or after any version of nerdz-api and
-- of the website: it changes no data. It takes less than a second a table, and the writes wait.
--   psql -U postgres -d nerdz < db/migrations/022_indexes_by_user.sql
-- It can run again.
BEGIN;

CREATE INDEX IF NOT EXISTS thumbs_hpid_idx ON public.thumbs (hpid) INCLUDE (vote);
CREATE INDEX IF NOT EXISTS thumbs_to_idx ON public.thumbs ("to") INCLUDE (vote);
CREATE INDEX IF NOT EXISTS comment_thumbs_to_idx ON public.comment_thumbs ("to") INCLUDE (vote);

CREATE INDEX IF NOT EXISTS posts_from_idx ON public.posts ("from");
CREATE INDEX IF NOT EXISTS comments_from_idx ON public.comments ("from");
CREATE INDEX IF NOT EXISTS groups_comments_from_idx ON public.groups_comments ("from");

CREATE INDEX IF NOT EXISTS pms_from_to_idx ON public.pms ("from", "to");
CREATE INDEX IF NOT EXISTS pms_to_from_idx ON public.pms ("to", "from");

COMMIT;

ANALYZE public.thumbs, public.comment_thumbs, public.posts, public.comments, public.groups_comments, public.pms;
