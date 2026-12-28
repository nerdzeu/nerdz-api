-- The official applications: the website shows a badge next to them, in the public list
-- (/applications.php) and where a user authorizes them. Only who runs NERDZ sets it, here in the
-- database: no page and no route of the API does. For example:
--   UPDATE oauth2_clients SET official = TRUE WHERE id = 12;
-- Run it once, as the owner of the schema (postgres), BEFORE deploying the website 1.9.0. The
-- versions before it, and any version of nerdz-api, work with it too.
--   psql -U postgres -d nerdz < db/migrations/027_official_clients.sql
-- It can run again.
BEGIN;

ALTER TABLE public.oauth2_clients ADD COLUMN IF NOT EXISTS official boolean NOT NULL DEFAULT false;

COMMIT;
