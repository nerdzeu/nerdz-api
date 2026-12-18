-- Reports: what a user flags for the administrators (child safety, illegal content, harassment,
-- spam...) through POST /me/reports. Run it once, as the owner of the schema (postgres), before
-- deploying the API that uses it:
--   psql -U postgres -d nerdz < db/migrations/008_reports.sql
--
-- A row keeps who reported (NULL once the account is deleted), what ("kind" and "target": the
-- hpid of a post, the hcid of a comment, the counter of a user or project, the pmid of a private
-- message; "project" for posts and comments of a project), its author and a copy of its text at
-- the time of the report: the evidence stays even if the content is deleted afterwards.
-- "handled" is for the administrators.
BEGIN;

CREATE TABLE IF NOT EXISTS public.reports (
    id bigserial PRIMARY KEY,
    "from" bigint REFERENCES public.users(counter) ON DELETE SET NULL,
    kind text NOT NULL CHECK (kind IN ('post', 'comment', 'user', 'project', 'pm')),
    project boolean NOT NULL DEFAULT false,
    target bigint NOT NULL,
    author bigint,
    reason text NOT NULL CHECK (reason IN ('child_safety', 'illegal', 'harassment', 'spam', 'other')),
    note text NOT NULL DEFAULT '',
    content text NOT NULL DEFAULT '',
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now()),
    handled boolean NOT NULL DEFAULT false
);

ALTER TABLE public.reports OWNER TO nerdz;

-- the rate limit counts the recent reports of a user
CREATE INDEX IF NOT EXISTS reports_from_time ON public.reports ("from", "time");

COMMIT;
