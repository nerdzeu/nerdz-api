-- Mailings (website): the announcements emailed to every user, by tools/mailing.php of the
-- website, and the users who don't want them. Run it once, as the owner of the schema
-- (postgres), before deploying the website that uses it:
--   psql -U postgres -d nerdz < db/migrations/011_mailings.sql
--
-- - mailings: an announcement, its subject and its Markdown body in Italian and in English
--   (the users whose language is not Italian get the English one).
-- - mailing_deliveries: one row for each user a mailing went to, written before sending, so
--   that a send that stops and runs again never emails anyone twice. "status" is 'sending'
--   (written, not sent yet: if a run stopped there, the email may have gone), 'sent' (SES took
--   it: "message_id") or 'failed' ("error"). "token" is 128 bits of the SHA-256 of the token
--   of its unsubscribe link, /unsubscribe.php?tok=<token>&id=<id>, never the token itself.
-- - mailing_optouts: the users who unsubscribed; the mailings skip them.
-- The API doesn't use the tables.
BEGIN;

CREATE TABLE IF NOT EXISTS public.mailings (
    id bigserial PRIMARY KEY,
    subject_it text NOT NULL CHECK (subject_it <> ''),
    subject_en text NOT NULL CHECK (subject_en <> ''),
    body_it text NOT NULL CHECK (body_it <> ''),
    body_en text NOT NULL CHECK (body_en <> ''),
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now())
);

ALTER TABLE public.mailings OWNER TO nerdz;

CREATE TABLE IF NOT EXISTS public.mailing_deliveries (
    id bigserial PRIMARY KEY,
    mailing bigint NOT NULL REFERENCES public.mailings(id) ON DELETE CASCADE,
    "user" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
    email character varying(350) NOT NULL,
    token character varying(32) NOT NULL,
    status text NOT NULL DEFAULT 'sending' CHECK (status IN ('sending', 'sent', 'failed')),
    message_id text,
    error text,
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now()),
    UNIQUE (mailing, "user")
);

ALTER TABLE public.mailing_deliveries OWNER TO nerdz;

CREATE INDEX IF NOT EXISTS mailing_deliveries_user ON public.mailing_deliveries ("user");

CREATE TABLE IF NOT EXISTS public.mailing_optouts (
    "user" bigint PRIMARY KEY REFERENCES public.users(counter) ON DELETE CASCADE,
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now())
);

ALTER TABLE public.mailing_optouts OWNER TO nerdz;

COMMIT;
