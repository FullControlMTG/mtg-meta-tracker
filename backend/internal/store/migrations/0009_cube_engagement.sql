-- 0009 cube engagement — unique signed-in views and stars per cube (PWS-199/PWS-203),
-- the same shape and rules as 0008's deck tables. The counts live in their own tables,
-- not as columns on cubes: any UPDATE of a cubes row fires cubes_touch_updated_at
-- (0003), and recording a view must never bump a cube's updated_at. One row per
-- (cube, user) makes both idempotent through the primary key. Additive only.
CREATE TABLE cube_views (
    cube_id         uuid NOT NULL REFERENCES cubes(id) ON DELETE CASCADE,
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    first_viewed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (cube_id, user_id)
);
CREATE TABLE cube_stars (
    cube_id    uuid NOT NULL REFERENCES cubes(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (cube_id, user_id)
);
CREATE INDEX idx_cube_stars_user ON cube_stars(user_id);
