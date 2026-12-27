-- Preset avatars (PWS-216). Users pick one of a fixed set of avatars instead of
-- linking any image URL, so avatar holds a key from domain.AvatarKeys; NULL is the
-- default avatar. There is deliberately no CHECK on the key: the allowlist lives in
-- Go, so a restore never rejects a user row and adding an avatar needs no
-- migration. An unknown stored key renders as the default.
ALTER TABLE users ADD COLUMN avatar text;

-- Custom URLs are retired and cleared. avatar_url stays, unused, for one release so
-- an old backend still running during a deploy keeps working; a later migration
-- drops it.
UPDATE users SET avatar_url = NULL;
