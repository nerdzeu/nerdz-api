-- The OAuth2 tokens are stored hashed, and end when they should.
-- Run it once, as the owner of the schema (postgres), AFTER deploying nerdz-media 1.2.3,
-- nerdz-api 1.13.0 and the website 1.4.3, in this order: they read the tokens stored both ways, the
-- versions before them read only the plain ones.
--   psql -U postgres -d nerdz < db/migrations/017_oauth2.sql
-- It can run again: it changes only what is not done yet.
BEGIN;

-- Deleting tokens or a code does not fail when newer tokens refer to them: the used codes and
-- the renewed tokens stayed.
ALTER TABLE public.oauth2_access DROP CONSTRAINT IF EXISTS oauth2_access_oauth2_access_id_fkey;
ALTER TABLE public.oauth2_access DROP CONSTRAINT IF EXISTS oauth2_access_oauth2_authorize_id_fkey;
ALTER TABLE public.oauth2_access DROP CONSTRAINT IF EXISTS oauth2_access_refresh_token_id_fkey;
ALTER TABLE public.oauth2_access
    ADD CONSTRAINT oauth2_access_oauth2_access_id_fkey FOREIGN KEY (oauth2_access_id)
        REFERENCES public.oauth2_access(id) ON DELETE SET NULL,
    ADD CONSTRAINT oauth2_access_oauth2_authorize_id_fkey FOREIGN KEY (oauth2_authorize_id)
        REFERENCES public.oauth2_authorize(id) ON DELETE SET NULL,
    ADD CONSTRAINT oauth2_access_refresh_token_id_fkey FOREIGN KEY (refresh_token_id)
        REFERENCES public.oauth2_refresh(id) ON DELETE SET NULL;

-- the expired codes
DELETE FROM public.oauth2_authorize
WHERE created_at + expires_in * INTERVAL '1 second' < timezone('utc', now());

-- The tokens renewed by tokens that were renewed in turn: the client has the newer ones
-- (OAuth2Storage.SaveAccess does the same at every renewal).
WITH old AS (
    DELETE FROM public.oauth2_access a
    WHERE EXISTS (SELECT 1 FROM public.oauth2_access child
        JOIN public.oauth2_access grandchild ON grandchild.oauth2_access_id = child.id
        WHERE child.oauth2_access_id = a.id)
    RETURNING refresh_token_id
)
DELETE FROM public.oauth2_refresh WHERE id IN (SELECT refresh_token_id FROM old);

-- An application can no longer ask for a scope it was not registered with. The ones in use that
-- did it, as nothing refused it, keep the scopes their users approved in the last 90 days.
WITH used AS (
    SELECT DISTINCT a.client_id, split_part(s, ':', 1) AS name, permission
    FROM public.oauth2_access a, regexp_split_to_table(a.scope, '\s+') s,
        regexp_split_to_table(split_part(s, ':', 2), ',') permission
    WHERE a.created_at > timezone('utc', now()) - INTERVAL '90 days' AND permission IN ('read', 'write')
), registered AS (
    SELECT DISTINCT c.id, split_part(s, ':', 1) AS name, permission
    FROM public.oauth2_clients c, regexp_split_to_table(c.scope, '\s+') s,
        regexp_split_to_table(split_part(s, ':', 2), ',') permission
), missing AS (
    SELECT u.client_id, string_agg(u.name || ':' || u.permission, ' ' ORDER BY u.name, u.permission) AS scopes
    FROM used u
    WHERE NOT EXISTS (SELECT 1 FROM registered r
        WHERE r.id = u.client_id AND r.permission = u.permission
        AND (r.name IN (u.name, 'base')
            OR (r.name = 'messages' AND u.name IN ('profile_messages', 'project_messages', 'profile_comments', 'project_comments'))
            OR (r.name = 'profile_messages' AND u.name = 'profile_comments')
            OR (r.name = 'project_messages' AND u.name = 'project_comments')))
    GROUP BY u.client_id
)
UPDATE public.oauth2_clients c SET scope = btrim(c.scope || ' ' || m.scopes)
FROM missing m WHERE m.client_id = c.id;

-- the hashes, as HashToken of nerdz-api writes them: who reads the database can't use them
UPDATE public.oauth2_access SET access_token = 'sha256:' || encode(sha256(convert_to(access_token, 'UTF8')), 'hex')
WHERE access_token NOT LIKE 'sha256:%';
UPDATE public.oauth2_refresh SET token = 'sha256:' || encode(sha256(convert_to(token, 'UTF8')), 'hex')
WHERE token NOT LIKE 'sha256:%';
UPDATE public.oauth2_authorize SET code = 'sha256:' || encode(sha256(convert_to(code, 'UTF8')), 'hex')
WHERE code NOT LIKE 'sha256:%';

COMMIT;
