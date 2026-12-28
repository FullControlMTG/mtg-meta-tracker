-- The generic Eldrazi avatar is retired (PWS-227). Its art lives on as Emrakul, so
-- users who picked it keep the same character under the new key.
UPDATE users SET avatar = 'emrakul' WHERE avatar = 'eldrazi';
