-- Mailings (website): the emails that bounced, or that the user reported as spam.
-- Run it once, as the owner of the schema (postgres), before deploying the website that uses it:
--   psql -U postgres -d nerdz < db/migrations/018_mailing_bounces.sql
--
-- SES takes an email ("status" is 'sent') and learns later that it can't be delivered:
-- tools/mailing.php of the website reads its suppression list and writes here, on the delivery,
-- - bounce: why SES suppressed the address, 'BOUNCE' or 'COMPLAINT'; null when it did not;
-- - bounced_at: when (UTC).
-- No later mailing goes to an address with a bounce.
-- The API doesn't use them.
BEGIN;

ALTER TABLE public.mailing_deliveries
    ADD COLUMN IF NOT EXISTS bounce text CHECK (bounce IN ('BOUNCE', 'COMPLAINT')),
    ADD COLUMN IF NOT EXISTS bounced_at timestamp without time zone;

COMMIT;
