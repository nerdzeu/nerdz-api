-- The secrets of the applications are stored hashed: who reads the database can't use them.
-- Run it once, as the owner of the schema (postgres), AFTER deploying nerdz-api 1.15.0 and the
-- website 1.6.0: they read the secrets stored both ways, the versions before them only the plain
-- ones, and the website before showed them.
--   psql -U postgres -d nerdz < db/migrations/021_client_secrets.sql
-- The applications keep the secret they have. Who lost it makes a new one in the preferences of the
-- website. It can run again: it changes only what is not done yet.
BEGIN;

-- the hashes, as HashToken of nerdz-api and OAuth2::hashToken of the website write them; a public
-- client has no secret
UPDATE public.oauth2_clients SET secret = 'sha256:' || encode(sha256(convert_to(secret, 'UTF8')), 'hex')
WHERE secret <> '' AND secret NOT LIKE 'sha256:%';

COMMIT;
