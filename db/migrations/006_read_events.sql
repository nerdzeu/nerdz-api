-- Read events: the stream says when notifications or private messages are read, so that the
-- counters of the other tabs and devices of the user follow at once. Run it once, as the owner
-- of the schema (postgres):
--   psql -U postgres -d nerdz < db/migrations/006_read_events.sql
--
-- A statement trigger on every table of unread notifications (and on pms) publishes
-- {"to": <user>, "data": {"type": "read", "what": "notification" | "pm"}} on nerdz_notifications
-- for each user whose unread rows decreased: marked read (by the website, the API or the
-- notifications_read_* functions) or deleted (a post deleted, a follower gone). PostgreSQL
-- delivers the same payload once per transaction: reading everything is one event.
--
-- The stream sends the read events only to the clients that ask for them (the subprotocol
-- nerdz.read): the app versions that don't know them would show them as notifications. The
-- push notifications skip them.
BEGIN;

-- TG_ARGV: the recipient ('to', 'from', or 'owners': the owners of the project "to"),
-- the column of the unread flag, and what was read ('notification' or 'pm').
CREATE OR REPLACE FUNCTION public.trigger_read_event() RETURNS trigger
    LANGUAGE plpgsql AS $$
DECLARE
    who text := TG_ARGV[0];
    flag text := quote_ident(TG_ARGV[1]);
    what text := TG_ARGV[2];
    key text;
    keys bigint[];
    recipient bigint;
BEGIN
    key := CASE WHEN who = 'from' THEN '"from"' ELSE '"to"' END;
    IF TG_OP = 'DELETE' THEN
        EXECUTE format('SELECT array_agg(DISTINCT %s) FROM old_rows WHERE %s', key, flag) INTO keys;
    ELSE
        -- the users with fewer unread rows after the statement than before it
        EXECUTE format(
            'WITH b AS (SELECT %1$s AS k, count(*) FILTER (WHERE %2$s) AS c FROM old_rows GROUP BY 1),
                  a AS (SELECT %1$s AS k, count(*) FILTER (WHERE %2$s) AS c FROM new_rows GROUP BY 1)
             SELECT array_agg(b.k) FROM b LEFT JOIN a USING (k) WHERE b.c > coalesce(a.c, 0)',
            key, flag) INTO keys;
    END IF;
    IF keys IS NULL THEN
        RETURN NULL;
    END IF;
    IF who = 'owners' THEN
        SELECT array_agg(DISTINCT o."from") INTO keys FROM groups_owners o WHERE o."to" = ANY (keys);
    END IF;
    FOREACH recipient IN ARRAY coalesce(keys, '{}') LOOP
        PERFORM pg_notify('nerdz_notifications', jsonb_build_object(
            'to', recipient, 'data', jsonb_build_object('type', 'read', 'what', what))::text);
    END LOOP;
    RETURN NULL;
END $$;

ALTER FUNCTION public.trigger_read_event() OWNER TO postgres;
GRANT ALL ON FUNCTION public.trigger_read_event() TO nerdz;

DO $$
DECLARE
    t record;
BEGIN
    FOR t IN SELECT * FROM (VALUES
        ('comments_notify', 'to', 'to_notify', 'notification'),
        ('groups_comments_notify', 'to', 'to_notify', 'notification'),
        ('posts_notify', 'to', 'to_notify', 'notification'),
        ('groups_notify', 'to', 'to_notify', 'notification'),
        ('mentions', 'to', 'to_notify', 'notification'),
        ('followers', 'to', 'to_notify', 'notification'),
        ('groups_followers', 'owners', 'to_notify', 'notification'),
        ('groups_members', 'from', 'to_notify', 'notification'),
        ('groups_owners', 'from', 'to_notify', 'notification'),
        ('pms', 'to', 'to_read', 'pm')
    ) AS v(tab, who, flag, what) LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON public.%I', t.tab || '_read_update', t.tab);
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON public.%I', t.tab || '_read_delete', t.tab);
        EXECUTE format('CREATE TRIGGER %I AFTER UPDATE ON public.%I REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows
            FOR EACH STATEMENT EXECUTE FUNCTION public.trigger_read_event(%L, %L, %L)',
            t.tab || '_read_update', t.tab, t.who, t.flag, t.what);
        EXECUTE format('CREATE TRIGGER %I AFTER DELETE ON public.%I REFERENCING OLD TABLE AS old_rows
            FOR EACH STATEMENT EXECUTE FUNCTION public.trigger_read_event(%L, %L, %L)',
            t.tab || '_read_delete', t.tab, t.who, t.flag, t.what);
    END LOOP;
END $$;

COMMIT;
