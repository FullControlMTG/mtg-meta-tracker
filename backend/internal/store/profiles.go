package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// Public profiles and pins (PWS-140 D1, D6, D7). display_name, bio and avatar
// live on users; the rest of the profile lives in user_profiles, which has no row
// until the user first saves one.

// SocialLink is one labelled link on a profile. The handler enforces the host
// allowlist; the store keeps whatever it is given.
type SocialLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// UserProfile is the user_profiles row. A user who never saved a profile reads as
// the zero value with an empty, non-nil link list.
type UserProfile struct {
	Pronouns    *string      `json:"pronouns"`
	Location    *string      `json:"location"`
	SocialLinks []SocialLink `json:"social_links"`
}

// GetUserProfile reads a user's profile fields, defaulting when there is no row.
func (s *Store) GetUserProfile(ctx context.Context, userID uuid.UUID) (UserProfile, error) {
	p := UserProfile{SocialLinks: []SocialLink{}}
	var links []byte
	err := s.pool.QueryRow(ctx,
		`SELECT pronouns, location, social_links FROM user_profiles WHERE user_id=$1`, userID,
	).Scan(&p.Pronouns, &p.Location, &links)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(links, &p.SocialLinks); err != nil {
		return p, err
	}
	if p.SocialLinks == nil {
		p.SocialLinks = []SocialLink{}
	}
	return p, nil
}

// SaveProfile writes the user's own profile fields — users.display_name, bio and
// avatar, and the user_profiles row — in one transaction, so a save never lands
// half. Role is deliberately not written: this is the self-service path.
func (s *Store) SaveProfile(ctx context.Context, u *domain.User, p UserProfile) error {
	links := p.SocialLinks
	if links == nil {
		links = []SocialLink{}
	}
	linksJSON, err := json.Marshal(links)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx, `
		UPDATE users SET display_name=$2, bio=$3, avatar=$4, updated_at=now()
		WHERE id=$1 RETURNING updated_at`, u.ID, u.DisplayName, u.Bio, u.Avatar,
	).Scan(&u.UpdatedAt); err != nil {
		return normErr(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_profiles (user_id, pronouns, location, social_links)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (user_id) DO UPDATE SET pronouns=EXCLUDED.pronouns,
			location=EXCLUDED.location, social_links=EXCLUDED.social_links, updated_at=now()`,
		u.ID, p.Pronouns, p.Location, linksJSON); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Pin rejection reasons (PWS-140 §C3 pin_invalid).
const (
	PinNotFound  = "not_found"
	PinNotOwner  = "not_owner"
	PinNotMember = "not_member"
	PinPrivate   = "private"
)

// PinInvalidError names the first pin ReplacePins refused, and why.
type PinInvalidError struct {
	ID     uuid.UUID
	Kind   string // "deck" or "cube"
	Reason string
}

func (e *PinInvalidError) Error() string {
	return fmt.Sprintf("cannot pin %s %s: %s", e.Kind, e.ID, e.Reason)
}

// ReplacePins swaps the user's pins for the given ordered lists in one transaction,
// after checking every one against invariant I2: a pinned deck is the user's own and
// public; a pinned cube is public and has the user as a member. The checks lock the
// rows they read (FOR SHARE), so a deck or cube going private concurrently either
// waits for this save or is seen as private by it — a pin that breaks I2 never lands.
//
// An ID the caller can't read is reported not_found, as a read of it would 404: a
// private cube the user isn't in, or someone else's deck that is closed to them.
// The caller enforces the count limits and passes de-duplicated lists.
func (s *Store) ReplacePins(ctx context.Context, userID uuid.UUID, isAdmin bool, deckIDs, cubeIDs []uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, id := range deckIDs {
		if reason, err := deckPinReason(ctx, tx, userID, isAdmin, id); err != nil {
			return err
		} else if reason != "" {
			return &PinInvalidError{ID: id, Kind: "deck", Reason: reason}
		}
	}
	for _, id := range cubeIDs {
		if reason, err := cubePinReason(ctx, tx, userID, isAdmin, id); err != nil {
			return err
		} else if reason != "" {
			return &PinInvalidError{ID: id, Kind: "cube", Reason: reason}
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM profile_pinned_decks WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM profile_pinned_cubes WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO profile_pinned_decks (user_id, decklist_id, position)
		SELECT $1, id, pos - 1 FROM unnest($2::uuid[]) WITH ORDINALITY AS t(id, pos)`,
		userID, deckIDs); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO profile_pinned_cubes (user_id, cube_id, position)
		SELECT $1, id, pos - 1 FROM unnest($2::uuid[]) WITH ORDINALITY AS t(id, pos)`,
		userID, cubeIDs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// deckPinReason returns why the user may not pin the deck, or "" if they may.
func deckPinReason(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isAdmin bool, id uuid.UUID) (string, error) {
	var readable, own, public bool
	err := tx.QueryRow(ctx, `
		SELECT `+deckReadableBy+`, d.user_id = $2::uuid, d.is_public
		FROM decklists d WHERE d.id = $1 FOR SHARE OF d`, id, userID, isAdmin,
	).Scan(&readable, &own, &public)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return PinNotFound, nil
	case err != nil:
		return "", err
	case !readable:
		return PinNotFound, nil
	case !own:
		return PinNotOwner, nil
	case !public:
		return PinPrivate, nil
	}
	return "", nil
}

// cubePinReason returns why the user may not pin the cube, or "" if they may.
func cubePinReason(ctx context.Context, tx pgx.Tx, userID uuid.UUID, isAdmin bool, id uuid.UUID) (string, error) {
	var public, member bool
	err := tx.QueryRow(ctx, `
		SELECT c.is_public, EXISTS (
			SELECT 1 FROM cube_members m WHERE m.cube_id = c.id AND m.user_id = $2)
		FROM cubes c WHERE c.id = $1 FOR SHARE OF c`, id, userID,
	).Scan(&public, &member)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return PinNotFound, nil
	case err != nil:
		return "", err
	case !public && !member && !isAdmin:
		return PinNotFound, nil
	case !public:
		return PinPrivate, nil
	case !member:
		return PinNotMember, nil
	}
	return "", nil
}

// PinnedDecklists returns the user's pinned decks in pin order. The caller still
// filters them by the viewer's read rule.
func (s *Store) PinnedDecklists(ctx context.Context, userID uuid.UUID) ([]domain.Decklist, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+decklistCols+`
		FROM profile_pinned_decks p JOIN decklists d ON d.id = p.decklist_id
		WHERE p.user_id = $1 ORDER BY p.position`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Decklist{}
	for rows.Next() {
		d, err := scanDecklist(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// UserCube is a cube in a user's listing: the cube, the user's role in it, and its
// deck count, and its tile's cover art.
type UserCube struct {
	Cube      domain.Cube `json:"cube"`
	Role      string      `json:"role"` // "owner", "admin" or "member"
	DeckCount int         `json:"deck_count"`
	// CoverCardIDs is filled by the API layer from CubeCovers, one query per listing.
	CoverCardIDs []uuid.UUID `json:"cover_card_ids"`
}

// userCubeCols selects a UserCube from cubes aliased c, for the profile user in $1.
// deck_count follows I4: every active or archived deck filed under the cube, private
// ones included, whoever is looking — it names no deck, and the cube itself is
// already readable to the viewer.
const userCubeCols = `c.id, c.name, c.owner_id, c.moxfield_public_id, c.description,
	c.card_list, c.deck_tag, c.content_hash, c.last_synced_at, c.is_public,
	c.featured_card_ids, c.created_at, c.updated_at,
	CASE WHEN c.owner_id = $1 THEN 'owner'
	     ELSE coalesce((SELECT m.role FROM cube_members m
	                    WHERE m.cube_id = c.id AND m.user_id = $1), 'member') END,
	(SELECT count(*) FROM decklists d
	 WHERE d.tags @> ARRAY[c.deck_tag] AND d.status IN ('active','archived'))`

// cubeReadableBy is the cube read rule over cubes aliased c, for the caller in $2
// (nil when anonymous) with admin flag $3.
const cubeReadableBy = `($3::boolean OR c.is_public OR EXISTS (
	SELECT 1 FROM cube_members m WHERE m.cube_id = c.id AND m.user_id = $2::uuid))`

func scanUserCubes(rows pgx.Rows) ([]UserCube, error) {
	defer rows.Close()
	out := []UserCube{}
	for rows.Next() {
		var uc UserCube
		c := &uc.Cube
		if err := rows.Scan(append(cubeDest(c), &uc.Role, &uc.DeckCount)...); err != nil {
			return nil, err
		}
		out = append(out, uc)
	}
	return out, rows.Err()
}

// ListUserCubes returns the cubes userID owns or is a member of that the caller may
// read, most recently updated first. limit <= 0 means all of them.
func (s *Store) ListUserCubes(ctx context.Context, userID uuid.UUID, callerID *uuid.UUID, isAdmin bool, limit int) ([]UserCube, error) {
	var lim *int
	if limit > 0 {
		lim = &limit
	}
	rows, err := s.pool.Query(ctx, `SELECT `+userCubeCols+` FROM cubes c
		WHERE (c.owner_id = $1 OR EXISTS (
			SELECT 1 FROM cube_members m WHERE m.cube_id = c.id AND m.user_id = $1))
		  AND `+cubeReadableBy+`
		ORDER BY c.updated_at DESC, c.id
		LIMIT $4`, userID, callerID, isAdmin, lim)
	if err != nil {
		return nil, err
	}
	return scanUserCubes(rows)
}

// PinnedCubes returns userID's pinned cubes that the caller may read, in pin order.
func (s *Store) PinnedCubes(ctx context.Context, userID uuid.UUID, callerID *uuid.UUID, isAdmin bool) ([]UserCube, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+userCubeCols+`
		FROM profile_pinned_cubes p JOIN cubes c ON c.id = p.cube_id
		WHERE p.user_id = $1 AND `+cubeReadableBy+`
		ORDER BY p.position`, userID, callerID, isAdmin)
	if err != nil {
		return nil, err
	}
	return scanUserCubes(rows)
}
