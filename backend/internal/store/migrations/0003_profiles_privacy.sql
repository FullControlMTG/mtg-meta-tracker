-- 0003 profiles & privacy — public/private cubes and decks, a cube last-updated
-- time, user profiles, profile pins, and an inbox of system notifications.

-- Privacy. Every cube and deck that exists today was made when the whole site was
-- members-only, so it lands private: nothing becomes visible on the deploy that
-- ships this. Rows created afterwards default to public, as the requester asked.
-- ADD COLUMN ... DEFAULT false writes false into the existing rows; the second
-- statement only changes what later INSERTs get.
ALTER TABLE cubes     ADD COLUMN is_public boolean NOT NULL DEFAULT false;
ALTER TABLE cubes     ALTER COLUMN is_public SET DEFAULT true;
ALTER TABLE decklists ADD COLUMN is_public boolean NOT NULL DEFAULT false;
ALTER TABLE decklists ALTER COLUMN is_public SET DEFAULT true;

-- When a cube last changed, for "latest cubes" lists. Kept by the triggers below,
-- so no Go code has to remember to bump it.
ALTER TABLE cubes ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();

-- Backfill from the history we have: the cube's own timestamps, the newest deck
-- filed under it, and its newest combo. GREATEST skips NULLs, so a cube with no
-- decks, combos or sync falls back to created_at. Runs before the triggers exist.
UPDATE cubes c SET updated_at = GREATEST(
    c.created_at,
    c.last_synced_at,
    (SELECT max(d.updated_at) FROM decklists d WHERE d.tags @> ARRAY[c.deck_tag]),
    (SELECT max(k.updated_at) FROM combos k WHERE k.cube_id = c.id));

-- Profile fields that are not on users. display_name, bio and avatar_url already
-- live on users and stay there. social_links is an array of {label, url}; the API
-- enforces the count, lengths and host allowlist, the table only its shape.
CREATE TABLE user_profiles (
    user_id      uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    pronouns     text CHECK (char_length(pronouns) <= 40),
    location     text CHECK (char_length(location) <= 80),
    social_links jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(social_links) = 'array'),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Pins are user-ordered slots: positions 0-14 for decks, 0-2 for cubes, which caps
-- the count too. The position uniqueness is deferred so a reorder can swap two
-- slots inside one transaction without a temporary third position.
CREATE TABLE profile_pinned_decks (
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    decklist_id uuid NOT NULL REFERENCES decklists(id) ON DELETE CASCADE,
    position    smallint NOT NULL CHECK (position BETWEEN 0 AND 14),
    PRIMARY KEY (user_id, decklist_id),
    UNIQUE (user_id, position) DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE profile_pinned_cubes (
    user_id  uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    cube_id  uuid NOT NULL REFERENCES cubes(id) ON DELETE CASCADE,
    position smallint NOT NULL CHECK (position BETWEEN 0 AND 2),
    PRIMARY KEY (user_id, cube_id),
    UNIQUE (user_id, position) DEFERRABLE INITIALLY DEFERRED
);

-- The inbox's system messages. Cube invites stay in cube_invites; the inbox reads
-- both.
CREATE TABLE notifications (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('pin_removed','deck_made_private','system')),
    title      text NOT NULL,
    body       text,
    link       text,                       -- app-relative path, e.g. /decks/<id>
    payload    jsonb NOT NULL DEFAULT '{}',
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_notifications_user   ON notifications (user_id, created_at DESC);
CREATE INDEX idx_notifications_unread ON notifications (user_id) WHERE read_at IS NULL;

-- cubes.updated_at triggers.
--
-- A cube's own edit stamps the row before it is written. content_hash is left out
-- on purpose: a re-sync that finds the list unchanged rewrites only the hash, and
-- that is not a change anyone sees. A plain `SET updated_at = ...` (what the bump
-- below issues) passes through untouched.
CREATE FUNCTION cubes_touch_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (NEW.name, NEW.description, NEW.card_list, NEW.is_public, NEW.last_synced_at,
        NEW.owner_id, NEW.moxfield_public_id)
       IS DISTINCT FROM
       (OLD.name, OLD.description, OLD.card_list, OLD.is_public, OLD.last_synced_at,
        OLD.owner_id, OLD.moxfield_public_id) THEN
        NEW.updated_at := now();
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER cubes_touch_updated_at BEFORE UPDATE ON cubes
    FOR EACH ROW EXECUTE FUNCTION cubes_touch_updated_at();

-- Everything else that counts as a cube change happens in another table and bumps
-- the cube from there. `updated_at < now()` skips a cube already bumped in this
-- transaction, so a bulk statement rewrites each cube once, not once per row.
-- A cube deleted in the same statement (a cascade) simply matches no row.
CREATE FUNCTION cubes_bump_by_id() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- OLD is NULL on INSERT and NEW on DELETE, so this covers both ends of a move.
    UPDATE cubes SET updated_at = now()
     WHERE id IN (OLD.cube_id, NEW.cube_id) AND updated_at < now();
    RETURN NULL;
END $$;
CREATE TRIGGER combos_bump_cube AFTER INSERT OR UPDATE OR DELETE ON combos
    FOR EACH ROW EXECUTE FUNCTION cubes_bump_by_id();
CREATE TRIGGER cube_members_bump_cube AFTER INSERT OR DELETE ON cube_members
    FOR EACH ROW EXECUTE FUNCTION cubes_bump_by_id();

-- combo_cards has no cube_id; go through the combo. When the combo itself is being
-- deleted it is already gone here, and the combos trigger has bumped the cube.
CREATE FUNCTION combo_cards_bump_cube() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE cubes SET updated_at = now()
     WHERE updated_at < now()
       AND id IN (SELECT k.cube_id FROM combos k WHERE k.id IN (OLD.combo_id, NEW.combo_id));
    RETURN NULL;
END $$;
CREATE TRIGGER combo_cards_bump_cube AFTER INSERT OR UPDATE OR DELETE ON combo_cards
    FOR EACH ROW EXECUTE FUNCTION combo_cards_bump_cube();

-- A deck bumps every cube it is filed under, before and after the change, so the
-- cube a deck leaves moves as well as the one it joins. An update counts only when
-- it sets updated_at (every owner edit and record does) or moves tags: the
-- analytics recompute rewrites color_identity/splash_colors alone and must not
-- make every cube look freshly edited.
CREATE FUNCTION decklists_bump_cubes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- OLD.tags is NULL on INSERT and NEW.tags on DELETE; || drops a NULL array.
    UPDATE cubes SET updated_at = now()
     WHERE deck_tag = ANY(OLD.tags || NEW.tags) AND updated_at < now();
    RETURN NULL;
END $$;
CREATE TRIGGER decklists_bump_cubes AFTER INSERT OR DELETE ON decklists
    FOR EACH ROW EXECUTE FUNCTION decklists_bump_cubes();
CREATE TRIGGER decklists_update_bump_cubes AFTER UPDATE ON decklists
    FOR EACH ROW
    WHEN (OLD.updated_at IS DISTINCT FROM NEW.updated_at OR OLD.tags IS DISTINCT FROM NEW.tags)
    EXECUTE FUNCTION decklists_bump_cubes();

-- Reserved usernames. Profiles move to /<username>, so a user named after a route
-- would shadow it. The list is mirrored in Go as domain.ReservedUsernames; keep the
-- two in step. Logins match usernames case-insensitively, so the reserved check and
-- the "already taken" check do too. A clash becomes <username>-user, then
-- <username>-user-2, -3, ... until one is free. Sessions are keyed by user id, so
-- a renamed user stays signed in.
DO $$
DECLARE
    reserved text[] := ARRAY['admin', 'api', 'cube', 'cubes', 'deck', 'decks', 'decklists',
        'inbox', 'invites', 'login', 'logout', 'settings', 'users', 'profile', '_next',
        'static', 'public', 'favicon.ico', 'icon.png', 'logo.png', 'robots.txt'];
    u record;
    candidate text;
    n int;
BEGIN
    FOR u IN SELECT id, username FROM users
              WHERE lower(username) = ANY(reserved) ORDER BY created_at, id LOOP
        candidate := u.username || '-user';
        n := 1;
        WHILE EXISTS (SELECT 1 FROM users WHERE lower(username) = lower(candidate)) LOOP
            n := n + 1;
            candidate := u.username || '-user-' || n;
        END LOOP;
        UPDATE users SET username = candidate, updated_at = now() WHERE id = u.id;
    END LOOP;
END $$;
