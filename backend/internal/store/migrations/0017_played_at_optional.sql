-- Optional played date (PWS-266). A deck is dated by created_at and updated_at;
-- played_at is set only for limited or collection decks. Every existing value stays:
-- it is that deck's played date. idx_decklists_played_at stays.
ALTER TABLE decklists ALTER COLUMN played_at DROP DEFAULT, ALTER COLUMN played_at DROP NOT NULL;
