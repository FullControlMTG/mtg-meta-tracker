-- Cube admins (PWS-255). A member's role in a cube: 'admin' may edit it, 'member'
-- may only file decks into it. The owner is cubes.owner_id, not a role here; the
-- owner's own row stays 'member' and is never read for a role. Every existing
-- member, and every row a pre-change dump restores, gets the default 'member'.
ALTER TABLE cube_members ADD COLUMN role text NOT NULL DEFAULT 'member'
    CHECK (role IN ('member','admin'));

-- Two inbox kinds: promotion to admin and receiving a cube's ownership. 0003 wrote
-- the CHECK inline, so Postgres named it notifications_kind_check.
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK (kind IN (
    'pin_removed','deck_made_private','system','cube_admin_granted','cube_ownership_received'));
