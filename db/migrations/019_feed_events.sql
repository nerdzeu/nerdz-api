-- Feed events: the stream says when there is a new post, or a new comment, so that the home and the
-- comments on screen follow without asking for them every minute. Run it once, as the owner of the
-- schema (postgres), before deploying nerdz-api 1.14.0 (the versions before it ignore the events):
--   psql -U postgres -d nerdz < db/migrations/019_feed_events.sql
--
-- A trigger publishes on nerdz_feed, a channel of its own, only what identifies the message, never
-- its text: {"what": "post" | "comment", "kind": "user" | "project", "hpid": 1, "hcid": 2}
-- (hcid: only a comment). The comments whose text changes are published too: the next comment of
-- the author of the last one is appended to it. nerdz-api finds who can see the message, and tells
-- the clients that ask for the feed (the subprotocol nerdz.feed).
BEGIN;

-- TG_ARGV: what, and kind
CREATE OR REPLACE FUNCTION public.trigger_feed_event() RETURNS trigger
    LANGUAGE plpgsql AS $$
DECLARE
    payload jsonb := jsonb_build_object('what', TG_ARGV[0], 'kind', TG_ARGV[1], 'hpid', NEW.hpid);
BEGIN
    IF TG_ARGV[0] = 'comment' THEN
        payload := payload || jsonb_build_object('hcid', NEW.hcid);
    END IF;
    PERFORM pg_notify('nerdz_feed', payload::text);
    RETURN NULL;
END $$;

ALTER FUNCTION public.trigger_feed_event() OWNER TO postgres;
GRANT ALL ON FUNCTION public.trigger_feed_event() TO nerdz;

CREATE OR REPLACE TRIGGER posts_feed_insert AFTER INSERT ON public.posts
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('post', 'user');
CREATE OR REPLACE TRIGGER groups_posts_feed_insert AFTER INSERT ON public.groups_posts
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('post', 'project');
CREATE OR REPLACE TRIGGER comments_feed_insert AFTER INSERT ON public.comments
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('comment', 'user');
CREATE OR REPLACE TRIGGER groups_comments_feed_insert AFTER INSERT ON public.groups_comments
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('comment', 'project');
CREATE OR REPLACE TRIGGER comments_feed_update AFTER UPDATE OF message ON public.comments
    FOR EACH ROW WHEN (OLD.message IS DISTINCT FROM NEW.message)
    EXECUTE FUNCTION public.trigger_feed_event('comment', 'user');
CREATE OR REPLACE TRIGGER groups_comments_feed_update AFTER UPDATE OF message ON public.groups_comments
    FOR EACH ROW WHEN (OLD.message IS DISTINCT FROM NEW.message)
    EXECUTE FUNCTION public.trigger_feed_event('comment', 'project');

COMMIT;
