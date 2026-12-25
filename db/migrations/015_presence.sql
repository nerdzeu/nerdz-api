-- The devices the users are online with: when each was last seen on a phone or a tablet, and on a
-- computer. Run it once, as the owner of the schema (postgres), before deploying the API and the
-- website that write them:
--   psql -U postgres -d nerdz < db/migrations/015_presence.sql
--
-- A user is online for 2 minutes after users.last (unless they chose to appear offline,
-- users.viewonline), on the devices seen in the same 2 minutes: both, or none when the client did
-- not say what it is. Like users.last, the times are in UTC, the timezone of the database.
BEGIN;

-- a constant default: the table is not rewritten
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS last_mobile timestamp without time zone NOT NULL DEFAULT 'epoch';
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS last_desktop timestamp without time zone NOT NULL DEFAULT 'epoch';

COMMIT;
