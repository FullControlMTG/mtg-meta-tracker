package store

import (
	"context"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// deckInCube filters decklists aliased d to the cube whose id is $1. A deck is filed
// under a cube by carrying its deck_tag (migration 0002), not by a column, so this
// is the one place that says how; the GIN index on tags serves it.
const deckInCube = `d.tags @> ARRAY[(SELECT deck_tag FROM cubes WHERE id=$1)]`

// decklistCols reads from decklists aliased d. cube_id is derived: the oldest cube
// whose tag the deck carries, which today is the only one.
const decklistCols = `d.id,
	(SELECT c.id FROM cubes c WHERE c.deck_tag = ANY(d.tags) ORDER BY c.created_at, c.id LIMIT 1),
	d.format, d.tags, d.user_id, name, description, color_identity, splash_colors, archetype,
	source_url, decklist_raw, card_count, status, d.is_public, d.featured_card_ids, played_at,
	games_played, wins, losses, event_name, record_updated_at,
	winrate, created_at, updated_at`

// decklistDest is the scan target list matching decklistCols.
func decklistDest(d *domain.Decklist) []any {
	return []any{&d.ID, &d.CubeID, &d.Format, &d.Tags, &d.UserID, &d.Name, &d.Description, &d.ColorIdentity,
		&d.SplashColors, &d.Archetype, &d.SourceURL, &d.DecklistRaw, &d.CardCount, &d.Status, &d.IsPublic,
		&d.FeaturedCardIDs, &d.PlayedAt, &d.GamesPlayed, &d.Wins, &d.Losses, &d.EventName,
		&d.RecordUpdatedAt, &d.Winrate, &d.CreatedAt, &d.UpdatedAt}
}

func scanDecklist(row pgx.Row) (*domain.Decklist, error) {
	var d domain.Decklist
	if err := row.Scan(decklistDest(&d)...); err != nil {
		return nil, normErr(err)
	}
	return &d, nil
}

// DecklistFilter narrows a decklist listing. Zero-value fields are ignored.
type DecklistFilter struct {
	CubeID *uuid.UUID
	UserID *uuid.UUID
	// ReadableBy keeps only the decks that viewer may read. It is applied in SQL, so
	// Limit counts readable decks rather than coming up short after filtering.
	ReadableBy *DeckViewer
	// Limit caps the rows returned; 0 means all.
	Limit int
	// Sort is SortCreated (the default), SortUpdated or SortPlayed.
	Sort string
}

// DeckViewer is a caller as the deck read rule takes it: a nil ID when anonymous.
type DeckViewer struct {
	ID      *uuid.UUID
	IsAdmin bool
}

const (
	// SortCreated lists the most recently created first. It is the default: every
	// deck has a created_at, while played_at is set only for limited or collection decks.
	SortCreated = "created"
	// SortUpdated lists the most recently edited first, for "latest decks".
	SortUpdated = "updated"
	// SortPlayed lists the most recently played first. played_at is optional, so
	// undated decks come after every dated one; created_at breaks ties within a day.
	SortPlayed = "played"
)

// ListCubeDecklistIDs returns the IDs of every decklist in a cube. Used to
// target on-demand revalidation of the affected deck detail pages.
func (s *Store) ListCubeDecklistIDs(ctx context.Context, cubeID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `SELECT d.id FROM decklists d WHERE `+deckInCube, cubeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CreateDecklist inserts the decklist, its cards and its resolved card references
// in one transaction.
func (s *Store) CreateDecklist(ctx context.Context, d *domain.Decklist, cards []domain.DecklistCard, refs []CardRef) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// A nil d.PlayedAt stores NULL: the deck has no played date.
	// d.CubeID files the deck under that cube: its deck_tag joins d.Tags. is_public is
	// always written: the column's default is the API's, not every caller's. A nil
	// d.Format is written as limited, the column's default since 0011: passed through,
	// it would be an explicit NULL, which the NOT NULL rejects.
	err = tx.QueryRow(ctx, `
		INSERT INTO decklists (tags, format, user_id, name, description, color_identity,
			splash_colors, archetype, source_url, decklist_raw, card_count, status, played_at, is_public,
			featured_card_ids, primer)
		VALUES ($2::text[] || coalesce((SELECT ARRAY[deck_tag] FROM cubes WHERE id=$1), '{}'),
			coalesce($3::text, 'limited'),$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		RETURNING id, tags, is_public, featured_card_ids, played_at, winrate, created_at, updated_at`,
		d.CubeID, tagsOrEmpty(d.Tags), d.Format, d.UserID, d.Name, d.Description, d.ColorIdentity, d.SplashColors,
		d.Archetype, d.SourceURL, d.DecklistRaw, d.CardCount, d.Status, d.PlayedAt, d.IsPublic,
		idsOrEmpty(d.FeaturedCardIDs), d.Primer,
	).Scan(&d.ID, &d.Tags, &d.IsPublic, &d.FeaturedCardIDs, &d.PlayedAt, &d.Winrate, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return err
	}
	if err := insertDecklistCards(ctx, tx, d.ID, cards); err != nil {
		return err
	}
	if err := insertCardRefs(ctx, tx, d.ID, refs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CardRef is a [[Card Name]] reference in a deck's description or primer that
// resolved to a card: a decklist_card_refs row, read joined to its card. Writes use
// Key and CardID alone.
type CardRef struct {
	Key             string    `json:"key"`
	CardID          uuid.UUID `json:"card_id"`
	Name            string    `json:"name"`
	SetCode         *string   `json:"set_code,omitempty"`
	CollectorNumber *string   `json:"collector_number,omitempty"`
}

func insertCardRefs(ctx context.Context, tx pgx.Tx, decklistID uuid.UUID, refs []CardRef) error {
	for _, r := range refs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO decklist_card_refs (decklist_id, ref_key, card_id) VALUES ($1,$2,$3)
			ON CONFLICT (decklist_id, ref_key) DO UPDATE SET card_id=EXCLUDED.card_id`,
			decklistID, r.Key, r.CardID); err != nil {
			return err
		}
	}
	return nil
}

// GetDecklistCardRefs reads a deck's resolved card references, by key. Always a
// list, never nil, so a response serves [] rather than null.
func (s *Store) GetDecklistCardRefs(ctx context.Context, decklistID uuid.UUID) ([]CardRef, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.ref_key, r.card_id, c.name, c.set_code, c.collector_number
		FROM decklist_card_refs r
		JOIN cards c ON c.scryfall_id = r.card_id
		WHERE r.decklist_id=$1 ORDER BY r.ref_key`, decklistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CardRef{}
	for rows.Next() {
		var r CardRef
		if err := rows.Scan(&r.Key, &r.CardID, &r.Name, &r.SetCode, &r.CollectorNumber); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// idsOrEmpty keeps a nil slice from writing NULL into the NOT NULL featured_card_ids.
func idsOrEmpty(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

// tagsOrEmpty keeps a nil slice from writing NULL into the NOT NULL tags column.
func tagsOrEmpty(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// insertDecklistCards writes cards in the order given, which is decklist.ParseList's
// (the resolver keeps it), so each row's position is its index: the order the list
// was written in, which the tile's fallback cover reads.
func insertDecklistCards(ctx context.Context, tx pgx.Tx, decklistID uuid.UUID, cards []domain.DecklistCard) error {
	for i, c := range cards {
		// A repeated (name, board) keeps its first position: that is where the list
		// first wrote it.
		if _, err := tx.Exec(ctx, `
			INSERT INTO decklist_cards (decklist_id, card_id, card_name, quantity, is_resolved, board, position)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (decklist_id, card_name, board)
			DO UPDATE SET card_id=EXCLUDED.card_id, quantity=EXCLUDED.quantity, is_resolved=EXCLUDED.is_resolved`,
			decklistID, c.CardID, c.CardName, c.Quantity, c.IsResolved, c.Board, i); err != nil {
			return err
		}
	}
	return nil
}

// GetDecklist reads one deck, primer included. Listings use decklistCols alone: a
// primer runs to 5000 characters and no tile shows it. The PATCH handler loads the
// deck here and writes it back whole, so the primer must be read on this path.
func (s *Store) GetDecklist(ctx context.Context, id uuid.UUID) (*domain.Decklist, error) {
	var d domain.Decklist
	err := s.pool.QueryRow(ctx, `SELECT `+decklistCols+`, d.primer FROM decklists d WHERE d.id=$1`, id).
		Scan(append(decklistDest(&d), &d.Primer)...)
	if err != nil {
		return nil, normErr(err)
	}
	return &d, nil
}

func (s *Store) ListDecklists(ctx context.Context, f DecklistFilter) ([]domain.Decklist, error) {
	// deckReadableBy reads the viewer from $2 and $3; no viewer passes it as an admin.
	viewer := DeckViewer{IsAdmin: true}
	if f.ReadableBy != nil {
		viewer = *f.ReadableBy
	}
	q := `SELECT ` + decklistCols + ` FROM decklists d WHERE ($1::uuid IS NULL OR ` + deckInCube + `)
		AND ` + deckReadableBy + ` AND ($4::uuid IS NULL OR d.user_id=$4)`
	args := []any{f.CubeID, viewer.ID, viewer.IsAdmin, f.UserID}
	switch f.Sort {
	case SortUpdated:
		q += ` ORDER BY d.updated_at DESC, d.created_at DESC, d.id`
	case SortPlayed:
		q += ` ORDER BY d.played_at DESC NULLS LAST, d.created_at DESC, d.id`
	default:
		q += ` ORDER BY d.created_at DESC, d.id`
	}
	if f.Limit > 0 {
		args = append(args, f.Limit)
		q += ` LIMIT $` + strconv.Itoa(len(args))
	}
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Decklist
	for rows.Next() {
		d, err := scanDecklist(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// DecklistCardView enriches a deck card with cached Scryfall fields for display.
// Slug is empty for an unresolved card (there is no `cards` row to link to).
type DecklistCardView struct {
	domain.DecklistCard
	Slug         *string  `json:"slug,omitempty"`
	ImageArtCrop *string  `json:"image_art_crop,omitempty"`
	ImageNormal  *string  `json:"image_normal,omitempty"`
	CMC          *float64 `json:"cmc,omitempty"`
	TypeLine     *string  `json:"type_line,omitempty"`
	// Nil for an unresolved card, like every other joined field here. The deck
	// page sorts on them (color → cmc → name), so they have to cross the wire.
	ColorIdentity *int `json:"color_identity,omitempty"`
	// The section the card displays under; see domain.GroupColors.
	GroupColors *int `json:"group_colors,omitempty"`
	// The exact printing, as resolved from the decklist. Together they address
	// the card on Scryfall (/card/{set}/{collector}).
	SetCode         *string `json:"set_code,omitempty"`
	CollectorNumber *string `json:"collector_number,omitempty"`
}

func (s *Store) GetDecklistCardsView(ctx context.Context, decklistID uuid.UUID) ([]DecklistCardView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT dc.decklist_id, dc.card_id, dc.card_name, dc.quantity, dc.is_resolved, dc.board,
			c.slug, c.image_art_crop, c.image_normal, c.cmc, c.type_line, c.color_identity,
			c.set_code, c.collector_number,`+groupColorCols+`
		FROM decklist_cards dc
		LEFT JOIN cards c ON c.scryfall_id = dc.card_id
		WHERE dc.decklist_id=$1 ORDER BY dc.board, dc.card_name`, decklistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DecklistCardView{}
	for rows.Next() {
		var v DecklistCardView
		var g groupColorInputs
		if err := rows.Scan(&v.DecklistID, &v.CardID, &v.CardName, &v.Quantity, &v.IsResolved, &v.Board,
			&v.Slug, &v.ImageArtCrop, &v.ImageNormal, &v.CMC, &v.TypeLine, &v.ColorIdentity,
			&v.SetCode, &v.CollectorNumber,
			&g.colors, &g.oracleText, &g.produced); err != nil {
			return nil, err
		}
		// An unresolved card has no `cards` row to derive from; leave it null.
		if v.ColorIdentity != nil {
			group := int(g.resolve(v.TypeLine, *v.ColorIdentity))
			v.GroupColors = &group
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) GetDecklistCards(ctx context.Context, decklistID uuid.UUID) ([]domain.DecklistCard, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT decklist_id, card_id, card_name, quantity, is_resolved, board
		FROM decklist_cards WHERE decklist_id=$1 ORDER BY board, card_name`, decklistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.DecklistCard
	for rows.Next() {
		var c domain.DecklistCard
		if err := rows.Scan(&c.DecklistID, &c.CardID, &c.CardName, &c.Quantity, &c.IsResolved, &c.Board); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateDecklist rewrites metadata, featured cards and tags (which file the deck
// under its cubes); when cards is non-nil the card rows are fully replaced (used
// when the raw list changed), and likewise the card references when refs is
// non-nil (used when the description or primer was set; empty clears them). The
// caller keeps d.FeaturedCardIDs inside the new list's resolved main board.
// is_public is deliberately not written: visibility has its own write path, and
// saving a stale copy here would undo a cube's cascade to private. A nil d.Format
// leaves the stored format alone.
func (s *Store) UpdateDecklist(ctx context.Context, d *domain.Decklist, cards []domain.DecklistCard, refs []CardRef) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ct, err := tx.Exec(ctx, `
		UPDATE decklists SET user_id=$2, name=$3, description=$4, color_identity=$5, splash_colors=$6,
			archetype=$7, source_url=$8, decklist_raw=$9, card_count=$10, status=$11, played_at=$12,
			tags=$13, featured_card_ids=$14, format=COALESCE($15, format), primer=$16,
			updated_at=now()
		WHERE id=$1`,
		d.ID, d.UserID, d.Name, d.Description, d.ColorIdentity, d.SplashColors, d.Archetype,
		d.SourceURL, d.DecklistRaw, d.CardCount, d.Status, d.PlayedAt, tagsOrEmpty(d.Tags),
		idsOrEmpty(d.FeaturedCardIDs), d.Format, d.Primer)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	if cards != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM decklist_cards WHERE decklist_id=$1`, d.ID); err != nil {
			return err
		}
		if err := insertDecklistCards(ctx, tx, d.ID, cards); err != nil {
			return err
		}
	}
	if refs != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM decklist_card_refs WHERE decklist_id=$1`, d.ID); err != nil {
			return err
		}
		if err := insertCardRefs(ctx, tx, d.ID, refs); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// RecomputeDeckColors re-derives color_identity and splash_colors for every deck in
// a cube from its resolved main-board cards, and reports how many rows changed.
//
// A deck's colors are only recomputed when its list is saved, so a deck saved under
// an older rule keeps whatever that rule inferred — including, before cast-cost
// inference, a blue identity earned by a Mox Sapphire. Everything the inference
// needs is already in `cards`, so this reruns it against the cache without going
// back to Scryfall. Idempotent; the analytics job calls it before aggregating.
func (s *Store) RecomputeDeckColors(ctx context.Context, cubeID uuid.UUID) (int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT dc.decklist_id, dc.quantity, c.type_line,`+printedColorsCol+`
		FROM decklist_cards dc
		JOIN decklists d ON d.id = dc.decklist_id
		JOIN cards c ON c.scryfall_id = dc.card_id
		WHERE `+deckInCube+` AND dc.is_resolved AND dc.board='main'`, cubeID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	perDeck := map[uuid.UUID][]domain.DeckColorCard{}
	for rows.Next() {
		var id uuid.UUID
		var qty int
		var typeLine *string
		var colors domain.PrintedColors
		if err := rows.Scan(&id, &qty, &typeLine, &colors); err != nil {
			return 0, err
		}
		perDeck[id] = append(perDeck[id], domain.DeckColorCard{
			Colors:   colors.CastColors(),
			IsLand:   typeLine != nil && domain.IsLandType(*typeLine),
			Quantity: qty,
		})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	changed := 0
	for id, cards := range perDeck {
		dc := domain.InferDeckColors(cards)
		ct, err := s.pool.Exec(ctx, `
			UPDATE decklists SET color_identity=$2, splash_colors=$3
			WHERE id=$1 AND (color_identity, splash_colors) IS DISTINCT FROM ($2, $3)`,
			id, int(dc.Main), int(dc.Splash))
		if err != nil {
			return changed, err
		}
		changed += int(ct.RowsAffected())
	}
	return changed, nil
}

// DecklistRecord is the win/loss record patch payload. The date the deck was played
// is deliberately not in here: it belongs to the deck (see domain.Decklist.PlayedAt)
// and is written by UpdateDecklist, so saving a record leaves it alone.
type DecklistRecord struct {
	GamesPlayed int
	Wins        int
	Losses      int
	EventName   *string
}

func (s *Store) UpdateDecklistRecord(ctx context.Context, id uuid.UUID, rec DecklistRecord) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE decklists SET games_played=$2, wins=$3, losses=$4,
			event_name=$5, record_updated_at=now(), updated_at=now()
		WHERE id=$1`,
		id, rec.GamesPlayed, rec.Wins, rec.Losses, rec.EventName)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteDecklist(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM decklists WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
