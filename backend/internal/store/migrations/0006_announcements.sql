-- 0006 announcements — admin-managed banners shown on / (PWS-184). They replace the
-- hard-coded "No account? Ask an admin" line, so they are data an admin edits, not
-- copy in the frontend. position is the display order and is kept dense (0..n-1) by
-- the store on every write. revision keys browser dismissals: a content edit bumps
-- it, which re-shows a dismissed banner to everyone; toggling and reordering don't.
-- Colors are stored lower-case so the CHECK has one spelling to accept. Additive
-- only: a new table, no existing data touched.
CREATE TABLE announcements (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    markdown   text NOT NULL CHECK (char_length(btrim(markdown)) BETWEEN 1 AND 2000),
    color      text NOT NULL CHECK (color ~ '^#[0-9a-f]{6}$'),   -- stored lower-case
    audience   text NOT NULL CHECK (audience IN ('everyone','signed_in','admins','users')),
    enabled    boolean NOT NULL DEFAULT false,
    position   integer NOT NULL,          -- 0-based display order, ascending; dense after every write
    revision   integer NOT NULL DEFAULT 1, -- bumped on content edits; keys browser dismissals
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX announcements_position_idx ON announcements (position);
