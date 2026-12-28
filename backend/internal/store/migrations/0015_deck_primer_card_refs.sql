-- A deck's primer: a markdown block about the deck, longer than its description.
-- Unlike the description (whose 256 limit is the app's alone, so older long values
-- still read back), the primer is new and has no legacy rows, so its limit is also
-- held here. The API trims and stores a blank as NULL, hence the lower bound. The
-- limit is mirrored as domain.DeckPrimerMaxLen.
--
-- No trigger needs it: decklists_update_bump_cubes (0003) fires on updated_at or
-- tags, which every owner edit sets, rather than listing columns.
ALTER TABLE decklists ADD COLUMN primer text
    CHECK (primer IS NULL OR char_length(primer) BETWEEN 1 AND 5000);

-- The [[Card Name]] references in a deck's description and primer that resolved to
-- a card, keyed by the normalised name (trimmed, lower-cased, inner whitespace
-- collapsed). An unresolved name gets no row. A deck save that sets either field
-- replaces the deck's rows in the same transaction.
CREATE TABLE decklist_card_refs (
    decklist_id uuid NOT NULL REFERENCES decklists(id) ON DELETE CASCADE,
    ref_key     text NOT NULL,
    card_id     uuid NOT NULL REFERENCES cards(scryfall_id),
    PRIMARY KEY (decklist_id, ref_key)
);
