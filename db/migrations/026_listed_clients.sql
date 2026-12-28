-- The applications whose owners want them in the public list of the website (/applications.php).
-- None is there until its owner asks for it.
-- Run it once, as the owner of the schema (postgres), BEFORE deploying the website 1.8.0. The
-- versions before it, and any version of nerdz-api, work with it too.
--   psql -U postgres -d nerdz < db/migrations/026_listed_clients.sql
-- It can run again.
BEGIN;

ALTER TABLE public.oauth2_clients ADD COLUMN IF NOT EXISTS listed boolean NOT NULL DEFAULT false;

COMMIT;
