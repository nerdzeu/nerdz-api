-- Reactions to posts, comments and private messages, and votes of the private messages. Run it once, as the owner of the schema (postgres), before
-- deploying nerdz-media 1.2.0 (that adds the custom reactions), and the API and the website
-- that read them:
--   psql -U postgres -d nerdz < db/migrations/013_reactions.sql
--
-- - reaction_images: the reactions everyone can use. The basic set (without a "from") is below;
--   the custom ones are uploaded by the users through nerdz-media, the only one that writes
--   them. The files are on the media host: <MediaURL>/<media>.webp, animated, and
--   <MediaURL>/<media>.thumb.webp, its first frame.
-- - reactions, groups_reactions, comment_reactions, groups_comment_reactions: who ("from")
--   reacted, with what, to a message of whom ("to", set by the trigger), as in thumbs and its
--   sisters. A user can add more than one reaction to a message, each once.
-- - pm_reactions, pm_thumbs: the same, and the votes, of the private messages. Only the two users
--   of the conversation can add them.
--
-- To remove a custom reaction as an administrator, delete its row of reaction_images: it leaves
-- the messages too, and nerdz-media deletes its files within an hour.
BEGIN;

CREATE TABLE IF NOT EXISTS public.reaction_images (
    id bigserial PRIMARY KEY,
    name character varying(32) NOT NULL UNIQUE CHECK (name ~ '^[a-z0-9_]{2,32}$'),
    -- the name of its files: the id of a row of media, or reaction-<name> for the basic set
    media character varying(48) NOT NULL UNIQUE,
    -- who uploaded it, NULL for the basic set. It goes with them, as their other files do
    "from" bigint REFERENCES public.users(counter) ON DELETE CASCADE,
    width integer NOT NULL,
    height integer NOT NULL,
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now())
);
ALTER TABLE public.reaction_images OWNER TO nerdz;
CREATE INDEX IF NOT EXISTS reaction_images_from ON public.reaction_images ("from");

-- the basic set: the files are in nerdz-media (reactions/), that puts them in the bucket
INSERT INTO public.reaction_images (name, media, width, height)
SELECT name, 'reaction-' || name, 96, 96 FROM unnest(ARRAY[
    'thumbsup', 'thumbsdown', 'heart', 'joy', 'wow', 'cry', 'rage', 'fire', 'party', 'clap',
    'thinking', 'eyes', 'skull', 'clown', 'poop', 'rocket', 'mindblown', 'salute', 'hundred', 'pray'
]) WITH ORDINALITY AS s(name, i) ORDER BY i
ON CONFLICT DO NOTHING;

-- How many comments a user still has to write before uploading custom reactions, 0 when they
-- can: they need the first rank after the initial one (1000 comments: Rank::THRESHOLDS of
-- nerdz.eu). The website and nerdz-media both ask here.
CREATE OR REPLACE FUNCTION public.reaction_upload_missing(me bigint) RETURNS bigint
    LANGUAGE sql STABLE
    AS $$
SELECT greatest(0, 1000
    - (SELECT count(*) FROM comments WHERE "from" = me)
    - (SELECT count(*) FROM groups_comments WHERE "from" = me))
$$;
ALTER FUNCTION public.reaction_upload_missing(bigint) OWNER TO nerdz;

-- Sets "to", the author of the message, and refuses the reaction of a user in a blacklist (the
-- rules of the votes) or who is not in the conversation of a private message, the ones that come too fast, and the 21st different one to a message.
-- Deleting a reaction is always allowed.
CREATE OR REPLACE FUNCTION public.before_insert_reaction() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    author bigint;
    post bigint;
    board bigint;
    recent bigint;
    others bigint;
    known boolean;
BEGIN
    EXECUTE format('SELECT count(*) FROM %I WHERE "from" = $1 AND "time" > $2', TG_TABLE_NAME)
        INTO recent USING NEW."from", timezone('utc', now()) - INTERVAL '10 seconds';
    IF recent >= 10 THEN
        RAISE EXCEPTION 'FLOOD ~00:00:10~';
    END IF;

    CASE TG_TABLE_NAME
    WHEN 'reactions' THEN
        SELECT "from", "to" INTO author, board FROM posts WHERE hpid = NEW.hpid;
        NEW."to" := author;
    WHEN 'groups_reactions' THEN
        SELECT "from" INTO author FROM groups_posts WHERE hpid = NEW.hpid;
        NEW."to" := author;
    WHEN 'pm_reactions' THEN
        SELECT "from", "to" INTO NEW."to", board FROM pms WHERE pmid = NEW.pmid;
        IF NEW."from" NOT IN (NEW."to", board) THEN
            RAISE EXCEPTION 'ERROR';
        END IF;
        author := NEW."to";
    WHEN 'comment_reactions' THEN
        SELECT "from", hpid INTO NEW."to", post FROM comments WHERE hcid = NEW.hcid;
        SELECT "from", "to" INTO author, board FROM posts WHERE hpid = post;
    ELSE
        SELECT "from", hpid INTO NEW."to", post FROM groups_comments WHERE hcid = NEW.hcid;
        SELECT "from" INTO author FROM groups_posts WHERE hpid = post;
    END CASE;

    PERFORM blacklist_control(NEW."from", NEW."to"); -- the author of the message
    PERFORM blacklist_control(NEW."from", author);   -- the author of the post
    IF board IS NOT NULL THEN
        PERFORM blacklist_control(NEW."from", board); -- the user whose board it is on
    END IF;

    IF TG_TABLE_NAME IN ('reactions', 'groups_reactions') THEN
        EXECUTE format('SELECT count(DISTINCT reaction), coalesce(bool_or(reaction = $2), false)
            FROM %I WHERE hpid = $1', TG_TABLE_NAME) INTO others, known USING NEW.hpid, NEW.reaction;
    ELSIF TG_TABLE_NAME = 'pm_reactions' THEN
        SELECT count(DISTINCT reaction), coalesce(bool_or(reaction = NEW.reaction), false)
            INTO others, known FROM pm_reactions WHERE pmid = NEW.pmid;
    ELSE
        EXECUTE format('SELECT count(DISTINCT reaction), coalesce(bool_or(reaction = $2), false)
            FROM %I WHERE hcid = $1', TG_TABLE_NAME) INTO others, known USING NEW.hcid, NEW.reaction;
    END IF;
    IF others >= 20 AND NOT known THEN
        RAISE EXCEPTION 'TOO_MANY_REACTIONS';
    END IF;

    RETURN NEW;
END $$;
ALTER FUNCTION public.before_insert_reaction() OWNER TO nerdz;

DO $$
DECLARE
    t record;
BEGIN
    FOR t IN SELECT * FROM (VALUES
        ('reactions', 'hpid', 'posts'),
        ('groups_reactions', 'hpid', 'groups_posts'),
        ('comment_reactions', 'hcid', 'comments'),
        ('groups_comment_reactions', 'hcid', 'groups_comments'),
        ('pm_reactions', 'pmid', 'pms')
    ) AS v(tab, key, message) LOOP
        EXECUTE format('CREATE TABLE IF NOT EXISTS public.%1$I (
            counter bigserial PRIMARY KEY,
            %2$I bigint NOT NULL REFERENCES public.%3$I(%2$I) ON DELETE CASCADE,
            "from" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
            "to" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
            reaction bigint NOT NULL REFERENCES public.reaction_images(id) ON DELETE CASCADE,
            "time" timestamp without time zone NOT NULL DEFAULT timezone(''utc''::text, now()),
            UNIQUE (%2$I, "from", reaction))', t.tab, t.key, t.message);
        EXECUTE format('ALTER TABLE public.%I OWNER TO nerdz', t.tab);
        -- the flood control, and the deletions of a user or of a reaction
        EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON public.%I ("from", "time")', t.tab || '_from_time', t.tab);
        EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON public.%I ("to")', t.tab || '_to', t.tab);
        EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON public.%I (reaction)', t.tab || '_reaction', t.tab);
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON public.%I', 'before_insert_' || t.tab, t.tab);
        EXECUTE format('CREATE TRIGGER %I BEFORE INSERT ON public.%I
            FOR EACH ROW EXECUTE FUNCTION public.before_insert_reaction()', 'before_insert_' || t.tab, t.tab);
    END LOOP;
END $$;

-- The votes of the private messages, as comment_thumbs
CREATE TABLE IF NOT EXISTS public.pm_thumbs (
    counter bigserial PRIMARY KEY,
    pmid bigint NOT NULL REFERENCES public.pms(pmid) ON DELETE CASCADE,
    "from" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
    "to" bigint NOT NULL REFERENCES public.users(counter) ON DELETE CASCADE,
    vote smallint NOT NULL CHECK (vote IN (-1, 1)),
    "time" timestamp without time zone NOT NULL DEFAULT timezone('utc'::text, now()),
    UNIQUE (pmid, "from")
);
ALTER TABLE public.pm_thumbs OWNER TO nerdz;
CREATE INDEX IF NOT EXISTS pm_thumbs_from_time ON public.pm_thumbs ("from", "time");
CREATE INDEX IF NOT EXISTS pm_thumbs_to ON public.pm_thumbs ("to");

-- the same flood limit as the votes of the posts, where there is one
INSERT INTO public.flood_limits (table_name, "time")
SELECT 'public.pm_thumbs'::regclass, "time" FROM public.flood_limits WHERE table_name = 'public.thumbs'::regclass
ON CONFLICT DO NOTHING;

-- As the triggers of the other votes: sets "to", a second vote changes the first, 0 removes it
CREATE OR REPLACE FUNCTION public.before_insert_pm_thumb() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    recipient bigint;
BEGIN
    SELECT "from", "to" INTO NEW."to", recipient FROM pms WHERE pmid = NEW.pmid;
    IF NEW."to" IS NULL OR NEW."from" NOT IN (NEW."to", recipient) THEN
        RAISE EXCEPTION 'ERROR';
    END IF;
    PERFORM flood_control('"pm_thumbs"', NEW."from");
    IF NEW.vote = 0 THEN
        DELETE FROM pm_thumbs WHERE pmid = NEW.pmid AND "from" = NEW."from";
        RETURN NULL;
    END IF;
    PERFORM blacklist_control(NEW."from", NEW."to");
    PERFORM blacklist_control(NEW."from", recipient);
    UPDATE pm_thumbs SET vote = NEW.vote WHERE pmid = NEW.pmid AND "from" = NEW."from";
    IF FOUND THEN
        RETURN NULL;
    END IF;
    RETURN NEW;
END $$;
ALTER FUNCTION public.before_insert_pm_thumb() OWNER TO nerdz;
DROP TRIGGER IF EXISTS before_insert_pm_thumb ON public.pm_thumbs;
CREATE TRIGGER before_insert_pm_thumb BEFORE INSERT ON public.pm_thumbs
    FOR EACH ROW EXECUTE FUNCTION public.before_insert_pm_thumb();

COMMIT;
