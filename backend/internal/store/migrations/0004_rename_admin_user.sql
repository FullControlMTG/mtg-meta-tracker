-- 0004 rename admin-user — the requester's account was named admin, which 0003
-- renamed to admin-user (admin is a reserved route). They want it called
-- administrator. Nothing in the app can change a username, so this does it once.
--
-- Only an admin-role account is touched, and only when exactly one matches. If
-- the name administrator is already held (case-insensitively, as logins match),
-- both rows are left alone: a failed migration would stop the server starting,
-- so the clash is reported with a NOTICE instead. A database without the account
-- (fresh installs, tests) is unchanged. Sessions are keyed by user id, so the
-- renamed user stays signed in; display_name is theirs to edit and is kept.
DO $$
DECLARE
    target uuid;
    matches int;
BEGIN
    SELECT count(*), min(id::text)::uuid INTO matches, target
      FROM users WHERE lower(username) = 'admin-user' AND role = 'admin';
    IF matches = 0 THEN
        RETURN;
    END IF;
    IF matches > 1 THEN
        RAISE NOTICE '0004: % admin accounts named admin-user; none renamed', matches;
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM users WHERE lower(username) = 'administrator') THEN
        RAISE NOTICE '0004: username administrator is taken; admin-user not renamed';
        RETURN;
    END IF;
    UPDATE users SET username = 'administrator', updated_at = now() WHERE id = target;
END $$;
