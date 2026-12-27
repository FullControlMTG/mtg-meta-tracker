-- Deck format is required, and cube is not one (PWS-217). A cube deck is limited or
-- its sub-format (e.g. vintage), whichever the owner prefers; filing a deck under a
-- cube says nothing about its format. Every deck still marked 'cube' (0002 gave that
-- to all decks that predate it) or with no format becomes 'limited', the default.
--
-- The list of valid formats lives in the app (domain.Formats), not here: other
-- non-null values are left as they are, and decklists_format_check (lower-case,
-- trimmed, non-empty) stays the only constraint on the column.
UPDATE decklists SET format = 'limited' WHERE format IS NULL OR format = 'cube';

ALTER TABLE decklists
    ALTER COLUMN format SET DEFAULT 'limited',
    ALTER COLUMN format SET NOT NULL;
