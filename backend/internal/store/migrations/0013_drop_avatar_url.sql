-- Custom avatar URLs were retired by 0012, which cleared the column and kept it one
-- release so a backend still reading it kept working mid-deploy. No code reads it
-- now, so it goes.
ALTER TABLE users DROP COLUMN avatar_url;
