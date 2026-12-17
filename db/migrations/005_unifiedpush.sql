-- Push notifications through UnifiedPush, for the builds without Firebase (F-Droid). Run it
-- once, as the owner of the schema (postgres):
--   psql -U postgres -d nerdz < db/migrations/005_unifiedpush.sql
--
-- A UnifiedPush device (platform 'unifiedpush') is a Web Push subscription: the token is the
-- endpoint URL that the distributor of the device (ntfy, NextPush, ...) gave to the app, and
-- the messages are encrypted for the app (RFC 8291) with its public key and authentication
-- secret. FCM devices (android, ios) keep them empty.
BEGIN;

ALTER TABLE public.push_devices
    ADD COLUMN IF NOT EXISTS p256dh text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS auth text NOT NULL DEFAULT '';

COMMIT;
