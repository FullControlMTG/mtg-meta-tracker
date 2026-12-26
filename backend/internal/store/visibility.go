package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Privacy writes (PWS-140 D2/D2a, invariants I1–I3). A deck change that would break
// an invariant is refused with the conflicts that block it; a cube going private is
// the one change that cascades instead, once its owner has seen the impact.

// ErrPrivacyConflict means a deck visibility change was refused; the conflicts say why.
var ErrPrivacyConflict = errors.New("privacy conflict")

// ErrConfirmRequired means a cube can't go private without its owner confirming the
// returned impact. Nothing was written.
var ErrConfirmRequired = errors.New("confirmation required")

// PrivacyConflict is one reason a deck can't change visibility: it is filed under a
// private cube (going public, I1), or it is pinned (going private, I2).
type PrivacyConflict struct {
	Kind     string     `json:"kind"`
	CubeID   *uuid.UUID `json:"cube_id,omitempty"`
	CubeName string     `json:"cube_name,omitempty"`
}

// ImpactDeck is a deck a cube going private makes private.
type ImpactDeck struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	OwnerUsername string    `json:"owner_username"`
	ownerID       uuid.UUID
}

// CubePrivacyImpact is what a cube going private changes beyond the cube itself.
type CubePrivacyImpact struct {
	Decks           []ImpactDeck `json:"decks"`
	DeckPinsRemoved int          `json:"deck_pins_removed"`
	CubePinsRemoved int          `json:"cube_pins_removed"`
	UsersNotified   int          `json:"users_notified"`
	// AffectedUsers are the users notified, for revalidating their profiles.
	AffectedUsers []uuid.UUID `json:"-"`
	notices       map[uuid.UUID]*userImpact
}

// Empty reports whether the change touches nothing but the cube.
func (i *CubePrivacyImpact) Empty() bool {
	return len(i.Decks) == 0 && i.DeckPinsRemoved == 0 && i.CubePinsRemoved == 0
}

// userImpact is what the cascade does to one user, the material of their notification.
type userImpact struct {
	decks    []ImpactDeck
	deckPins int
	cubePin  bool
}

// SetDeckPublic changes a deck's visibility, refusing with ErrPrivacyConflict (and the
// conflicts) if the change would break I1 or I2. Nothing changes on a refusal.
func (s *Store) SetDeckPublic(ctx context.Context, deckID uuid.UUID, public bool) ([]PrivacyConflict, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tags []string
	if err := tx.QueryRow(ctx, `SELECT tags FROM decklists WHERE id=$1 FOR UPDATE`, deckID).
		Scan(&tags); err != nil {
		return nil, normErr(err)
	}
	var conflicts []PrivacyConflict
	if public {
		conflicts, err = privateCollections(ctx, tx, tags)
	} else {
		conflicts, err = deckPinConflict(ctx, tx, deckID)
	}
	if err != nil {
		return nil, err
	}
	if len(conflicts) > 0 {
		return conflicts, ErrPrivacyConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE decklists SET is_public=$2 WHERE id=$1`, deckID, public); err != nil {
		return nil, err
	}
	return nil, tx.Commit(ctx)
}

// privateCollections lists the private cubes among those the tags file a deck under.
// FOR SHARE waits out a cube that is going private right now: without it the deck could
// read the cube as public, commit, and be left public inside a private cube.
func privateCollections(ctx context.Context, tx pgx.Tx, tags []string) ([]PrivacyConflict, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, is_public FROM cubes WHERE deck_tag = ANY($1)
		ORDER BY created_at, id FOR SHARE`, tags)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PrivacyConflict
	for rows.Next() {
		var id uuid.UUID
		var name string
		var public bool
		if err := rows.Scan(&id, &name, &public); err != nil {
			return nil, err
		}
		if !public {
			out = append(out, PrivacyConflict{Kind: "private_collection", CubeID: &id, CubeName: name})
		}
	}
	return out, rows.Err()
}

func deckPinConflict(ctx context.Context, tx pgx.Tx, deckID uuid.UUID) ([]PrivacyConflict, error) {
	var pinned bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM profile_pinned_decks WHERE decklist_id=$1)`, deckID).
		Scan(&pinned); err != nil {
		return nil, err
	}
	if pinned {
		return []PrivacyConflict{{Kind: "pinned"}}, nil
	}
	return nil, nil
}

// SetCubePublic changes a cube's visibility and returns the impact. Going public
// changes only the cube. Going private with an impact and no confirm returns the
// impact with ErrConfirmRequired and writes nothing; otherwise, in one transaction,
// the cube goes private, its public decks follow (I1), pins of those decks and of the
// cube are removed (I2), and each affected user gets exactly one notification.
func (s *Store) SetCubePublic(ctx context.Context, cubeID uuid.UUID, public, confirm bool) (*CubePrivacyImpact, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Locking the cube serializes this against a concurrent deck going public, which
	// takes the same row FOR SHARE (privateCollections).
	var name, tag string
	if err := tx.QueryRow(ctx, `SELECT name, deck_tag FROM cubes WHERE id=$1 FOR UPDATE`, cubeID).
		Scan(&name, &tag); err != nil {
		return nil, normErr(err)
	}
	impact := &CubePrivacyImpact{Decks: []ImpactDeck{}, AffectedUsers: []uuid.UUID{}}
	if !public {
		if impact, err = cubePrivacyImpact(ctx, tx, cubeID, tag); err != nil {
			return nil, err
		}
		if !impact.Empty() && !confirm {
			return impact, ErrConfirmRequired
		}
		if err := applyCubePrivate(ctx, tx, cubeID, name, impact); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE cubes SET is_public=$2 WHERE id=$1`, cubeID, public); err != nil {
		return nil, err
	}
	return impact, tx.Commit(ctx)
}

// cubePrivacyImpact reads, and locks, what making the cube private would change. The
// deck rows are locked so the decks made private are exactly the ones reported.
func cubePrivacyImpact(ctx context.Context, tx pgx.Tx, cubeID uuid.UUID, tag string) (*CubePrivacyImpact, error) {
	impact := &CubePrivacyImpact{Decks: []ImpactDeck{}, notices: map[uuid.UUID]*userImpact{}}
	notice := func(u uuid.UUID) *userImpact {
		if impact.notices[u] == nil {
			impact.notices[u] = &userImpact{}
			impact.AffectedUsers = append(impact.AffectedUsers, u)
		}
		return impact.notices[u]
	}

	rows, err := tx.Query(ctx, `
		SELECT d.id, d.name, u.username, d.user_id
		FROM decklists d JOIN users u ON u.id = d.user_id
		WHERE d.is_public AND $1 = ANY(d.tags)
		ORDER BY u.username, d.name, d.id FOR UPDATE OF d`, tag)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d ImpactDeck
		if err := rows.Scan(&d.ID, &d.Name, &d.OwnerUsername, &d.ownerID); err != nil {
			rows.Close()
			return nil, err
		}
		impact.Decks = append(impact.Decks, d)
		n := notice(d.ownerID)
		n.decks = append(n.decks, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Pins of any deck filed under the cube, not just the public ones: I2 says a
	// private deck is never pinned, but a pin that slipped through must not survive
	// its deck landing in a private cube.
	rows, err = tx.Query(ctx, `
		SELECT p.user_id FROM profile_pinned_decks p JOIN decklists d ON d.id = p.decklist_id
		WHERE $1 = ANY(d.tags) ORDER BY p.user_id`, tag)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return nil, err
		}
		impact.DeckPinsRemoved++
		notice(u).deckPins++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx,
		`SELECT user_id FROM profile_pinned_cubes WHERE cube_id=$1 ORDER BY user_id`, cubeID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return nil, err
		}
		impact.CubePinsRemoved++
		notice(u).cubePin = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	impact.UsersNotified = len(impact.AffectedUsers)
	return impact, nil
}

// applyCubePrivate writes the cascade cubePrivacyImpact measured.
func applyCubePrivate(ctx context.Context, tx pgx.Tx, cubeID uuid.UUID, cubeName string, impact *CubePrivacyImpact) error {
	deckIDs := make([]uuid.UUID, len(impact.Decks))
	for i, d := range impact.Decks {
		deckIDs[i] = d.ID
	}
	if _, err := tx.Exec(ctx, `UPDATE decklists SET is_public=false WHERE id = ANY($1)`, deckIDs); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM profile_pinned_decks p USING decklists d, cubes c
		WHERE d.id = p.decklist_id AND c.id = $1 AND c.deck_tag = ANY(d.tags)`, cubeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM profile_pinned_cubes WHERE cube_id=$1`, cubeID); err != nil {
		return err
	}
	for _, u := range impact.AffectedUsers {
		n, err := cubePrivateNotice(u, cubeID, cubeName, impact.notices[u])
		if err != nil {
			return err
		}
		if err := insertNotification(ctx, tx, n); err != nil {
			return err
		}
	}
	return nil
}

// cubePrivateNotice writes one user's notification: which of their decks went private
// and which of their pins were removed. It links to their deck when one was affected —
// a deck owner need not be a member, so may not be able to open the now-private cube —
// and otherwise to the cube, which a cube pinner is a member of (I2).
func cubePrivateNotice(userID, cubeID uuid.UUID, cubeName string, u *userImpact) (*Notification, error) {
	kind := NotificationDeckMadePrivate
	if u.deckPins > 0 || u.cubePin {
		kind = NotificationPinRemoved
	}

	var parts []string
	deckIDs := make([]uuid.UUID, len(u.decks))
	names := make([]string, len(u.decks))
	for i, d := range u.decks {
		deckIDs[i] = d.ID
		names[i] = fmt.Sprintf("%q", d.Name)
	}
	switch len(u.decks) {
	case 0:
	case 1:
		parts = append(parts, fmt.Sprintf("Your deck %s is filed under it, so it is now private too.", names[0]))
	default:
		parts = append(parts, fmt.Sprintf("Your %d decks filed under it are now private too: %s.",
			len(u.decks), strings.Join(names, ", ")))
	}
	switch u.deckPins {
	case 0:
	case 1:
		parts = append(parts, "A pinned deck was removed from your profile.")
	default:
		parts = append(parts, fmt.Sprintf("%d pinned decks were removed from your profile.", u.deckPins))
	}
	if u.cubePin {
		parts = append(parts, "The cube was removed from your profile's pinned cubes.")
	}

	link := "/cube/" + cubeID.String()
	if len(u.decks) > 0 {
		link = "/decks/" + u.decks[0].ID.String()
	}
	payload, err := json.Marshal(map[string]any{
		"cube_id":           cubeID,
		"cube_name":         cubeName,
		"deck_ids":          deckIDs,
		"deck_pins_removed": u.deckPins,
		"cube_pin_removed":  u.cubePin,
	})
	if err != nil {
		return nil, err
	}
	body := strings.Join(parts, " ")
	return &Notification{
		UserID:  userID,
		Kind:    kind,
		Title:   fmt.Sprintf("The cube %q is now private", cubeName),
		Body:    &body,
		Link:    &link,
		Payload: payload,
	}, nil
}
