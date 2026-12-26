-- 0005 reserve collections — /collections/new is a new top-level route, so a user
-- named collections would be shadowed by it. domain.ReservedUsernames now holds
-- the name; this renames any account that already does, by 0003's scheme:
-- <username>-user, then <username>-user-2, -3, ... until one is free. Both the
-- match and the "taken" check ignore case, as logins do. Sessions are keyed by user
-- id, so a renamed user stays signed in. A database without such a user is
-- unchanged. 0003's array is shipped and stays as it is; the Go list is the one to
-- keep current, with a migration like this one per newly reserved name.
DO $$
DECLARE
    u record;
    candidate text;
    n int;
BEGIN
    FOR u IN SELECT id, username FROM users
              WHERE lower(username) = 'collections' ORDER BY created_at, id LOOP
        candidate := u.username || '-user';
        n := 1;
        WHILE EXISTS (SELECT 1 FROM users WHERE lower(username) = lower(candidate)) LOOP
            n := n + 1;
            candidate := u.username || '-user-' || n;
        END LOOP;
        UPDATE users SET username = candidate, updated_at = now() WHERE id = u.id;
    END LOOP;
END $$;
