-- Public OAuth2 clients. Run it once, as the owner of the schema (postgres):
--   psql -U postgres -d nerdz < db/migrations/002_public_oauth2_clients.sql
--
-- A client registered with an empty secret is a public client (a mobile, desktop or browser
-- app, which can't keep a secret): it may only use the authorization code flow with PKCE
-- (oauth2/oauth2.go). The secret was UNIQUE, so only one public client could exist: now
-- only the secrets that are not empty must be unique.
BEGIN;

ALTER TABLE public.oauth2_clients DROP CONSTRAINT IF EXISTS oauth2_clients_secret_key;

CREATE UNIQUE INDEX IF NOT EXISTS oauth2_clients_secret_key
    ON public.oauth2_clients (secret) WHERE secret <> '';

COMMIT;
