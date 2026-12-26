package store

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// PoolViolation is one card that keeps a deck out of a cube (PWS-140 §C4).
type PoolViolation struct {
	Name string `json:"name"`
	// "missing": no active pool row for the card; "quantity": the deck runs more
	// copies than the pool holds; "unresolved": the name matched no card at all.
	Reason    string `json:"reason"`
	Requested int    `json:"requested"`
	Available int    `json:"available"`
}

const (
	PoolMissing    = "missing"
	PoolQuantity   = "quantity"
	PoolUnresolved = "unresolved"
)

// poolExemptNames are the basic lands, which every cube assumes are on the table
// rather than in the pool.
var poolExemptNames = map[string]bool{}

func init() {
	for _, n := range []string{"Plains", "Island", "Swamp", "Mountain", "Forest", "Wastes"} {
		poolExemptNames[strings.ToLower(n)] = true
		poolExemptNames["snow-covered "+strings.ToLower(n)] = true
	}
}

func poolExempt(name string) bool {
	return poolExemptNames[strings.ToLower(strings.TrimSpace(name))]
}

// cardKey is what a deck card and a pool row are matched on: the oracle id, so any
// printing counts, falling back to the printing itself for a card cached without one.
const cardKey = `coalesce(c.oracle_id, c.scryfall_id)`

// CheckPoolSubset reports every main- and sideboard card the cube's active pool
// can't supply, in deck order, or none when the deck is a subset of it. The
// maybeboard and basic lands are exempt. Copies are summed across main and side and
// across printings, since they all come out of the same pool slot.
func (s *Store) CheckPoolSubset(ctx context.Context, cubeID uuid.UUID, cards []domain.DecklistCard) ([]PoolViolation, error) {
	var ids []uuid.UUID
	for _, c := range cards {
		if c.Board != domain.BoardMaybe && c.IsResolved && c.CardID != nil {
			ids = append(ids, *c.CardID)
		}
	}
	keys, names, err := s.cardKeys(ctx, ids)
	if err != nil {
		return nil, err
	}

	// One entry per distinct card, in the order the deck first names it.
	type need struct {
		name       string
		key        uuid.UUID
		unresolved bool
		qty        int
	}
	var order []*need
	byKey := map[uuid.UUID]*need{}
	byName := map[string]*need{} // unresolved entries, by name as written
	for _, c := range cards {
		if c.Board == domain.BoardMaybe || poolExempt(c.CardName) {
			continue
		}
		key, ok := uuid.Nil, false
		if c.IsResolved && c.CardID != nil {
			key, ok = keys[*c.CardID]
		}
		if ok && poolExempt(names[*c.CardID]) {
			continue
		}
		var n *need
		if ok {
			if n = byKey[key]; n == nil {
				n = &need{name: c.CardName, key: key}
				byKey[key] = n
				order = append(order, n)
			}
		} else {
			lower := strings.ToLower(c.CardName)
			if n = byName[lower]; n == nil {
				n = &need{name: c.CardName, unresolved: true}
				byName[lower] = n
				order = append(order, n)
			}
		}
		n.qty += c.Quantity
	}

	wanted := make([]uuid.UUID, 0, len(byKey))
	for k := range byKey {
		wanted = append(wanted, k)
	}
	available, err := s.poolQuantities(ctx, cubeID, wanted)
	if err != nil {
		return nil, err
	}

	var out []PoolViolation
	for _, n := range order {
		switch have := available[n.key]; {
		case n.unresolved:
			out = append(out, PoolViolation{Name: n.name, Reason: PoolUnresolved, Requested: n.qty})
		case have == 0:
			out = append(out, PoolViolation{Name: n.name, Reason: PoolMissing, Requested: n.qty})
		case n.qty > have:
			out = append(out, PoolViolation{Name: n.name, Reason: PoolQuantity, Requested: n.qty, Available: have})
		}
	}
	return out, nil
}

// cardKeys maps cached printings to their match key and canonical name. A printing
// missing from the cache is absent, and its deck card counts as unresolved.
func (s *Store) cardKeys(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, map[uuid.UUID]string, error) {
	keys, names := map[uuid.UUID]uuid.UUID{}, map[uuid.UUID]string{}
	if len(ids) == 0 {
		return keys, names, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT c.scryfall_id, `+cardKey+`, c.name FROM cards c WHERE c.scryfall_id = ANY($1)`, ids)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, key uuid.UUID
		var name string
		if err := rows.Scan(&id, &key, &name); err != nil {
			return nil, nil, err
		}
		keys[id], names[id] = key, name
	}
	return keys, names, rows.Err()
}

// poolQuantities sums the cube's active pool copies per match key.
func (s *Store) poolQuantities(ctx context.Context, cubeID uuid.UUID, keys []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(keys) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+cardKey+`, sum(cc.quantity)::int
		FROM cube_cards cc JOIN cards c ON c.scryfall_id = cc.card_id
		WHERE cc.cube_id = $1 AND cc.is_active AND `+cardKey+` = ANY($2)
		GROUP BY 1`, cubeID, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key uuid.UUID
		var qty int
		if err := rows.Scan(&key, &qty); err != nil {
			return nil, err
		}
		out[key] = qty
	}
	return out, rows.Err()
}
