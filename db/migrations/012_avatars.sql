-- Profile pictures: users.avatar, the picture of the user on the media host (nerdzeu/nerdz-media).
-- Run it once, as the owner of the schema (postgres), before deploying nerdz-media 1.1.0 (that
-- writes it), and the API and the website that read it:
--   psql -U postgres -d nerdz < db/migrations/012_avatars.sql
--
-- - '' (every user, at first): never set there, the picture is the one of Gravatar;
-- - an id: <MediaURL>/<id>.<side>.webp, a square of side 64, 128 or 256 pixels;
-- - 'avatar': the user removed theirs, the picture is the default one, <MediaURL>/avatar.<side>.webp.
BEGIN;

-- a constant default: the table is not rewritten
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS avatar character varying(16) NOT NULL DEFAULT '';

COMMIT;
