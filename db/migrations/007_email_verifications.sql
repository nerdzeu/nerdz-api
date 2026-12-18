-- Email verification (website): a new account exists only once its address is confirmed, and
-- a new address replaces the old one only once it is confirmed. Run it once, as the owner of
-- the schema (postgres), before deploying the website that uses it:
--   psql -U postgres -d nerdz < db/migrations/007_email_verifications.sql
--
-- A row is a link sent by email, /verify.php?tok=<token>&id=<id>, that works for 24 hours:
-- - kind 'register': a sign-up waiting for its address. "data" holds the account to create
--   (username, the bcrypt hash of the password, name, surname, birth_date, lang, timezone,
--   remote_addr, http_user_agent); "user" is NULL. Its username stays reserved meanwhile.
-- - kind 'change': "user" asked to use "email" instead of its address.
-- "token" is 128 bits of the SHA-256 of the token in the link, never the token itself.
-- The API doesn't use the table.
BEGIN;

CREATE TABLE IF NOT EXISTS public.email_verifications (
    id bigserial PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('register', 'change')),
    token character varying(32) NOT NULL,
    email character varying(350) NOT NULL,
    "user" bigint REFERENCES public.users(counter) ON DELETE CASCADE,
    data jsonb NOT NULL DEFAULT '{}'::jsonb,
    remote_addr inet NOT NULL,
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now()),
    CHECK ((kind = 'change') = ("user" IS NOT NULL))
);

ALTER TABLE public.email_verifications OWNER TO nerdz;

-- the pending sign-ups of an address or of a username, and the changes of a user
CREATE INDEX IF NOT EXISTS email_verifications_email ON public.email_verifications (lower((email)::text));
CREATE INDEX IF NOT EXISTS email_verifications_username ON public.email_verifications (lower(data->>'username')) WHERE kind = 'register';
CREATE INDEX IF NOT EXISTS email_verifications_user ON public.email_verifications ("user");

COMMIT;
