-- The feed events tell of the posts and comments that are edited and deleted too, and on which board
-- they are: the profiles and the projects follow as the home does. Run it once, as the owner of the
-- schema (postgres), after 019 and before deploying nerdz-api 1.15.0 (1.14.0 works with it, and its
-- clients ignore what they don't know):
--   psql -U postgres -d nerdz < db/migrations/020_feed_changes.sql
--
-- What is published on nerdz_feed, never with the text:
-- {"what": "post" | "post_edit" | "post_delete" | "comment" | "comment_delete",
--  "kind": "user" | "project", "hpid": 1, "hcid": 2, "board": 3, "from": 4}
-- (hcid: only a comment; board: the user or the project; from: the author). nerdz-api needs board
-- and from to find who can see a message that is no longer there. "comment" is a new comment, or
-- one whose text changed. The comments deleted with their post are not published: post_delete says it.
BEGIN;

-- TG_ARGV: what, and kind
CREATE OR REPLACE FUNCTION public.trigger_feed_event() RETURNS trigger
    LANGUAGE plpgsql AS $$
DECLARE
    message jsonb;
    payload jsonb;
    found_post boolean;
BEGIN
    message := to_jsonb(CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END);
    payload := jsonb_build_object('what', TG_ARGV[0], 'kind', TG_ARGV[1], 'hpid', message->'hpid',
        'board', message->'to', 'from', message->'from');
    IF TG_ARGV[0] LIKE 'comment%' THEN
        payload := payload || jsonb_build_object('hcid', message->'hcid');
    END IF;
    IF TG_ARGV[0] = 'comment_delete' THEN
        IF TG_ARGV[1] = 'user' THEN
            SELECT EXISTS (SELECT 1 FROM public.posts WHERE hpid = OLD.hpid) INTO found_post;
        ELSE
            SELECT EXISTS (SELECT 1 FROM public.groups_posts WHERE hpid = OLD.hpid) INTO found_post;
        END IF;
        IF NOT found_post THEN
            RETURN NULL;
        END IF;
    END IF;
    PERFORM pg_notify('nerdz_feed', payload::text);
    RETURN NULL;
END $$;

CREATE OR REPLACE TRIGGER posts_feed_update AFTER UPDATE OF message ON public.posts
    FOR EACH ROW WHEN (OLD.message IS DISTINCT FROM NEW.message)
    EXECUTE FUNCTION public.trigger_feed_event('post_edit', 'user');
CREATE OR REPLACE TRIGGER posts_feed_delete AFTER DELETE ON public.posts
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('post_delete', 'user');
CREATE OR REPLACE TRIGGER groups_posts_feed_update AFTER UPDATE OF message ON public.groups_posts
    FOR EACH ROW WHEN (OLD.message IS DISTINCT FROM NEW.message)
    EXECUTE FUNCTION public.trigger_feed_event('post_edit', 'project');
CREATE OR REPLACE TRIGGER groups_posts_feed_delete AFTER DELETE ON public.groups_posts
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('post_delete', 'project');
CREATE OR REPLACE TRIGGER comments_feed_delete AFTER DELETE ON public.comments
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('comment_delete', 'user');
CREATE OR REPLACE TRIGGER groups_comments_feed_delete AFTER DELETE ON public.groups_comments
    FOR EACH ROW EXECUTE FUNCTION public.trigger_feed_event('comment_delete', 'project');

COMMIT;
