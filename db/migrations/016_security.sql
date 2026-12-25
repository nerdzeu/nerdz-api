-- Tokens that end with the password and with a ban, and the memberships of a project's new owner.
-- Run it once, as the owner of the schema (postgres), before deploying the API and the website:
--   psql -U postgres -d nerdz < db/migrations/016_security.sql
--
-- - A new password, or a ban, revokes every OAuth2 token of the user and forgets the devices that
--   receive their notifications: who had the old password keeps nothing. The app asks to log in
--   again; a browser registers again for the push notifications at the next page.
-- - When the owner of a project deletes the account, the member who becomes the owner leaves the
--   members of that project only: it left the members of every project.
-- - The quotes in the names of the projects and in the interests are escaped as the website does.
BEGIN;

CREATE OR REPLACE FUNCTION public.revoke_tokens(_user bigint) RETURNS void
    LANGUAGE sql
    AS $$
    WITH revoked AS (
        DELETE FROM oauth2_access WHERE user_id = _user RETURNING refresh_token_id
    )
    DELETE FROM oauth2_refresh WHERE id IN (SELECT refresh_token_id FROM revoked);
    DELETE FROM oauth2_authorize WHERE user_id = _user;
    DELETE FROM push_devices WHERE user_id = _user;
$$;
ALTER FUNCTION public.revoke_tokens(bigint) OWNER TO nerdz;

CREATE OR REPLACE FUNCTION public.after_password_update() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM revoke_tokens(NEW.counter);
    RETURN NULL;
END $$;
ALTER FUNCTION public.after_password_update() OWNER TO nerdz;

DROP TRIGGER IF EXISTS after_password_update ON public.users;
CREATE TRIGGER after_password_update AFTER UPDATE OF password ON public.users
    FOR EACH ROW WHEN (OLD.password IS DISTINCT FROM NEW.password)
    EXECUTE FUNCTION public.after_password_update();

CREATE OR REPLACE FUNCTION public.after_ban_insert() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM revoke_tokens(NEW."user");
    RETURN NULL;
END $$;
ALTER FUNCTION public.after_ban_insert() OWNER TO nerdz;

DROP TRIGGER IF EXISTS after_ban_insert ON public.ban;
CREATE TRIGGER after_ban_insert AFTER INSERT ON public.ban
    FOR EACH ROW EXECUTE FUNCTION public.after_ban_insert();

-- the users already banned
SELECT count(public.revoke_tokens("user")) AS banned FROM public.ban;

CREATE OR REPLACE FUNCTION public.handle_groups_on_user_delete(usercounter bigint) RETURNS void
    LANGUAGE plpgsql
    AS $$
declare r RECORD;
newOwner int8;
begin
    FOR r IN SELECT "to" FROM "groups_owners" WHERE "from" = userCounter LOOP
        SELECT gm."from" INTO newOwner FROM groups_members gm
        WHERE gm."to" = r."to" AND gm."from" <> userCounter
        ORDER BY gm."time", gm."from" LIMIT 1;

        IF FOUND THEN
            UPDATE "groups_owners" SET "from" = newOwner, to_notify = TRUE WHERE "to" = r."to";
            DELETE FROM groups_members WHERE "from" = newOwner AND "to" = r."to";
        END IF;
        -- else, the foreign key remains and the group will be dropped
    END LOOP;
END $$;

-- The quotes the API escaped as &#39; and &#34;, as the website escapes them: the website did not
-- find those projects and interests.
UPDATE public.groups SET name = replace(replace(name, '&#39;', '&#039;'), '&#34;', '&quot;') WHERE name ~ '&#3[49];';
UPDATE public.interests i SET value = replace(replace(value, '&#39;', '&#039;'), '&#34;', '&quot;')
WHERE value ~ '&#3[49];' AND NOT EXISTS (
    SELECT 1 FROM public.interests o
    WHERE o."from" = i."from" AND lower(o.value) = lower(replace(replace(i.value, '&#39;', '&#039;'), '&#34;', '&quot;'))
);
-- the ones saved in both ways
DELETE FROM public.interests WHERE value ~ '&#3[49];';

COMMIT;
