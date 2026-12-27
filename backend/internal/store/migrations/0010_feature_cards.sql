-- Feature-card art (PWS-199, "Scope addition"). A deck or cube tile shows the art of
-- up to three cards its owner picks; with none picked it falls back to the first
-- non-basic card of the pasted list. That fallback needs the list's order, which
-- the card tables never kept: they were read back alphabetically.
--
-- position is 0-based order within the pasted list: for decklist_cards, the entry
-- order decklist.ParseList returns (all boards); for cube_cards, the order of the
-- pool's printings in cubes.card_list. It stays NULL here: positions come from
-- re-parsing the stored list text, which SQL can't do, so store.BackfillCardPositions
-- fills them at boot. A row nothing matches stays NULL and sorts last.
ALTER TABLE decklist_cards ADD COLUMN position int;
ALTER TABLE cube_cards     ADD COLUMN position int;

-- Picks are Scryfall ids in render order. The arrays are not foreign keys (Postgres
-- has none for array elements); the write paths keep them inside the deck's list or
-- the cube's pool.
ALTER TABLE decklists ADD COLUMN featured_card_ids uuid[] NOT NULL DEFAULT '{}'
    CONSTRAINT decklists_featured_max CHECK (cardinality(featured_card_ids) <= 3);
ALTER TABLE cubes     ADD COLUMN featured_card_ids uuid[] NOT NULL DEFAULT '{}'
    CONSTRAINT cubes_featured_max CHECK (cardinality(featured_card_ids) <= 3);

-- Changing a cube's feature cards is an edit anyone sees, so it bumps updated_at
-- like the other owner-visible columns (0003). content_hash stays out, as before.
CREATE OR REPLACE FUNCTION cubes_touch_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (NEW.name, NEW.description, NEW.card_list, NEW.is_public, NEW.last_synced_at,
        NEW.owner_id, NEW.moxfield_public_id, NEW.featured_card_ids)
       IS DISTINCT FROM
       (OLD.name, OLD.description, OLD.card_list, OLD.is_public, OLD.last_synced_at,
        OLD.owner_id, OLD.moxfield_public_id, OLD.featured_card_ids) THEN
        NEW.updated_at := now();
    END IF;
    RETURN NEW;
END $$;
