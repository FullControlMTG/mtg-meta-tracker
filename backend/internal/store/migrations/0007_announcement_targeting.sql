-- 0007 announcement targeting — banners move off / alone to any of nine page
-- locations, and the single audience becomes a multi-select of three groups
-- (PWS-184, extension v2). A banner shows where the viewer's group is in audiences
-- and the page is in locations. Existing rows keep whom they reached: each old
-- audience maps to its groups, and every row gets {home,dashboard}, the two views of
-- / it used to show on. The defaults exist only to fill those rows and are dropped,
-- so the server always says both. The server stores each array de-duplicated and in
-- enum order, so the revision rule can compare them exactly. Drops the audience
-- column; no banners exist in prod.
ALTER TABLE announcements
    ADD COLUMN audiences text[] NOT NULL DEFAULT ARRAY['logged_out','users','admins'],
    ADD COLUMN locations text[] NOT NULL DEFAULT ARRAY['home','dashboard'];
UPDATE announcements SET audiences = CASE audience
    WHEN 'everyone'  THEN ARRAY['logged_out','users','admins']
    WHEN 'signed_in' THEN ARRAY['users','admins']
    WHEN 'admins'    THEN ARRAY['admins']
    WHEN 'users'     THEN ARRAY['users'] END;
ALTER TABLE announcements
    DROP COLUMN audience,
    ALTER COLUMN audiences DROP DEFAULT,
    ALTER COLUMN locations DROP DEFAULT,
    ADD CONSTRAINT announcements_audiences_check CHECK (
        cardinality(audiences) >= 1 AND audiences <@ ARRAY['logged_out','users','admins']),
    ADD CONSTRAINT announcements_locations_check CHECK (
        cardinality(locations) >= 1 AND locations <@ ARRAY['login','home','dashboard','deck_pages',
        'cube_pages','own_profile','all_profiles','inbox','settings']);
