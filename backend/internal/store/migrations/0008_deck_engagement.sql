-- 0008 deck engagement — unique signed-in views and stars per deck (PWS-199/PWS-202).
-- The counts live in their own tables, not as columns on decklists: any UPDATE of a
-- decklists row fires decklists_update_bump_cubes (0003), and recording a view must
-- never bump a deck's or its cubes' updated_at. One row per (deck, user) makes both
-- idempotent through the primary key. Additive only: new tables, no data touched.
CREATE TABLE decklist_views (
    decklist_id     uuid NOT NULL REFERENCES decklists(id) ON DELETE CASCADE,
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    first_viewed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (decklist_id, user_id)
);
CREATE TABLE decklist_stars (
    decklist_id uuid NOT NULL REFERENCES decklists(id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (decklist_id, user_id)
);
CREATE INDEX idx_decklist_stars_user ON decklist_stars(user_id);
