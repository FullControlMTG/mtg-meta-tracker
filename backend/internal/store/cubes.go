package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

const cubeCols = `id, name, owner_id, moxfield_public_id, description, card_list, deck_tag, content_hash, last_synced_at, is_public, featured_card_ids, created_at, updated_at`

// cubeDest is where a row of cubeCols scans to, so the selects that extend cubeCols
// with columns of their own can't drift from it.
func cubeDest(c *domain.Cube) []any {
	return []any{&c.ID, &c.Name, &c.OwnerID, &c.MoxfieldPublicID, &c.Description, &c.CardList,
		&c.DeckTag, &c.ContentHash, &c.LastSyncedAt, &c.IsPublic, &c.FeaturedCardIDs,
		&c.CreatedAt, &c.UpdatedAt}
}

func scanCube(row pgx.Row) (*domain.Cube, error) {
	var c domain.Cube
	err := row.Scan(cubeDest(&c)...)
	if err != nil {
		return nil, normErr(err)
	}
	return &c, nil
}

// CreateCube inserts the cube and enrolls its owner as the first member, so the
// creator can see what they just made without inviting themselves. The cube is as
// public as c.IsPublic says; the API defaults that to true (PWS-140 D2).
func (s *Store) CreateCube(ctx context.Context, c *domain.Cube) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx, `
		INSERT INTO cubes (name, owner_id, moxfield_public_id, description, card_list, is_public)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id, deck_tag, featured_card_ids, created_at, updated_at`,
		c.Name, c.OwnerID, c.MoxfieldPublicID, c.Description, c.CardList, c.IsPublic,
	).Scan(&c.ID, &c.DeckTag, &c.FeaturedCardIDs, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return err
	}
	if c.OwnerID != nil {
		if _, err := tx.Exec(ctx,
			`INSERT INTO cube_members (cube_id, user_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`,
			c.ID, *c.OwnerID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) GetCube(ctx context.Context, id uuid.UUID) (*domain.Cube, error) {
	return scanCube(s.pool.QueryRow(ctx, `SELECT `+cubeCols+` FROM cubes WHERE id=$1`, id))
}

// ListCubes returns every cube, unscoped. For the scheduler (which must sync all
// pools) and internal lookups — never a user-facing list; that is ListCubesForUser.
func (s *Store) ListCubes(ctx context.Context) ([]domain.Cube, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+cubeCols+` FROM cubes ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Cube
	for rows.Next() {
		c, err := scanCube(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// ListCubesForUser returns the cubes a caller may see: an admin sees all, everyone
// else only the cubes they are a member of.
func (s *Store) ListCubesForUser(ctx context.Context, userID uuid.UUID, isAdmin bool) ([]domain.Cube, error) {
	q := `SELECT ` + cubeCols + ` FROM cubes c ORDER BY created_at`
	args := []any{}
	if !isAdmin {
		q = `SELECT ` + cubeCols + ` FROM cubes c
			WHERE EXISTS (SELECT 1 FROM cube_members m WHERE m.cube_id = c.id AND m.user_id = $1)
			ORDER BY created_at`
		args = append(args, userID)
	}
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Cube
	for rows.Next() {
		c, err := scanCube(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (s *Store) UpdateCube(ctx context.Context, c *domain.Cube) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE cubes SET name=$2, moxfield_public_id=$3, description=$4, card_list=$5 WHERE id=$1`,
		c.ID, c.Name, c.MoxfieldPublicID, c.Description, c.CardList)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetCubeFeaturedCards stores a cube's picks, in order, only if every one is an
// active card in its pool; it reports false and writes nothing otherwise. The check
// and the write are one statement, so a sync landing in between can't leave a pick
// the pool just lost. ids must already be unique.
func (s *Store) SetCubeFeaturedCards(ctx context.Context, cubeID uuid.UUID, ids []uuid.UUID) (bool, error) {
	ct, err := s.pool.Exec(ctx, `
		UPDATE cubes SET featured_card_ids = $2::uuid[]
		WHERE id = $1 AND (SELECT count(*) FROM cube_cards
			WHERE cube_id = $1 AND is_active AND card_id = ANY($2::uuid[])) = cardinality($2::uuid[])`,
		cubeID, idsOrEmpty(ids))
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}

// DeleteCube removes a cube and everything it owns — pool, members, combos, runs.
// Its decks are not its own and survive, filed under no cube unless another
// collection's tag still selects them.
func (s *Store) DeleteCube(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM cubes WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetCubeSyncState records the fingerprint of the last successfully synced
// Moxfield list along with the sync timestamp. It deliberately leaves the other
// cube columns untouched so an admin PATCH cannot race/clobber the hash.
func (s *Store) SetCubeSyncState(ctx context.Context, id uuid.UUID, hash string, t time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE cubes SET content_hash=$2, last_synced_at=$3 WHERE id=$1`, id, hash, t)
	return err
}

// ClearCubeContentHash nulls the change-detection fingerprint so the next
// SyncCube re-resolves the pool even if the card list is unchanged. Used by the
// admin "Sync Scryfall images" action to retry names that previously failed to resolve.
func (s *Store) ClearCubeContentHash(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE cubes SET content_hash=NULL WHERE id=$1`, id)
	return err
}

// CountActiveCubeCards counts the cube's distinct printings — one per cube_cards
// row, which is what a resolve produces and what sync progress is measured in.
func (s *Store) CountActiveCubeCards(ctx context.Context, cubeID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM cube_cards WHERE cube_id=$1 AND is_active`, cubeID).Scan(&n)
	return n, err
}

// CountActiveCubeCopies counts physical cards: 150 Ornithopters are 150. This is the
// "how big is this cube" number the cube pages show; for a singleton cube — nearly all
// of them — it is identical to CountActiveCubeCards.
func (s *Store) CountActiveCubeCopies(ctx context.Context, cubeID uuid.UUID) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(quantity), 0) FROM cube_cards WHERE cube_id=$1 AND is_active`,
		cubeID).Scan(&n)
	return n, err
}

// --- membership ---

func (s *Store) IsCubeMember(ctx context.Context, cubeID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM cube_members WHERE cube_id=$1 AND user_id=$2)`,
		cubeID, userID).Scan(&ok)
	return ok, err
}

func (s *Store) IsCubeOwner(ctx context.Context, cubeID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM cubes WHERE id=$1 AND owner_id=$2)`,
		cubeID, userID).Scan(&ok)
	return ok, err
}

// CubeRole returns userID's effective role in the cube: owner when they are its
// owner_id, else their member row's role, else "" for a non-member or no such cube.
// The owner's own member row is never read for a role; owner_id decides.
func (s *Store) CubeRole(ctx context.Context, cubeID, userID uuid.UUID) (string, error) {
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT CASE WHEN c.owner_id = $2 THEN 'owner' ELSE coalesce(m.role, '') END
		FROM cubes c LEFT JOIN cube_members m ON m.cube_id = c.id AND m.user_id = $2
		WHERE c.id = $1`, cubeID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// IsCubeAdmin reports whether userID may administer the cube: its owner or an admin
// member. Owner-only actions use IsCubeOwner.
func (s *Store) IsCubeAdmin(ctx context.Context, cubeID, userID uuid.UUID) (bool, error) {
	role, err := s.CubeRole(ctx, cubeID, userID)
	return role == domain.CubeRoleOwner || role == domain.CubeRoleAdmin, err
}

// SetCubeMemberRole sets a member's role to admin or member, reporting whether it
// changed so the caller notifies only on a real promotion. A non-member is
// ErrNotFound; the owner is ErrConflict, because ownership moves by transfer.
func (s *Store) SetCubeMemberRole(ctx context.Context, cubeID, userID uuid.UUID, role string) (bool, error) {
	var isOwner, isMember, changed bool
	err := s.pool.QueryRow(ctx, `
		WITH target AS (
			SELECT c.owner_id IS NOT DISTINCT FROM $2::uuid AS is_owner, m.role
			FROM cubes c LEFT JOIN cube_members m ON m.cube_id = c.id AND m.user_id = $2
			WHERE c.id = $1
		), upd AS (
			UPDATE cube_members m SET role = $3
			FROM target t
			WHERE m.cube_id = $1 AND m.user_id = $2 AND NOT t.is_owner AND t.role <> $3
			RETURNING 1
		)
		SELECT t.is_owner, t.role IS NOT NULL, EXISTS (SELECT 1 FROM upd) FROM target t`,
		cubeID, userID, role).Scan(&isOwner, &isMember, &changed)
	if err != nil {
		return false, normErr(err)
	}
	if isOwner {
		return false, ErrConflict
	}
	if !isMember {
		return false, ErrNotFound
	}
	return changed, nil
}

// TransferCubeOwnership makes newOwnerID, who must already be an admin member, the
// cube's owner, in one transaction: the old owner (if any; an orphaned cube has
// none) drops to admin, the new owner's row goes back to member (owner_id is their
// role now), and the new owner's inbox gets a cube_ownership_received message. The
// cube row is locked first so two transfers can't interleave. A target that is a
// plain member, a non-member or already the owner is ErrConflict, changing nothing.
func (s *Store) TransferCubeOwnership(ctx context.Context, cubeID, newOwnerID uuid.UUID) (*uuid.UUID, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var name string
	var oldOwnerID *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT name, owner_id FROM cubes WHERE id=$1 FOR UPDATE`,
		cubeID).Scan(&name, &oldOwnerID); err != nil {
		return nil, normErr(err)
	}
	if oldOwnerID != nil && *oldOwnerID == newOwnerID {
		return nil, ErrConflict
	}
	var role string
	err = tx.QueryRow(ctx, `SELECT role FROM cube_members WHERE cube_id=$1 AND user_id=$2`,
		cubeID, newOwnerID).Scan(&role)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, ErrConflict
	case err != nil:
		return nil, err
	case role != domain.CubeRoleAdmin:
		return nil, ErrConflict
	}

	if _, err := tx.Exec(ctx, `UPDATE cubes SET owner_id=$2 WHERE id=$1`, cubeID, newOwnerID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE cube_members SET role='member' WHERE cube_id=$1 AND user_id=$2`,
		cubeID, newOwnerID); err != nil {
		return nil, err
	}
	if oldOwnerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE cube_members SET role='admin' WHERE cube_id=$1 AND user_id=$2`,
			cubeID, *oldOwnerID); err != nil {
			return nil, err
		}
	}
	payload, err := json.Marshal(map[string]any{"cube_id": cubeID, "from_user_id": oldOwnerID})
	if err != nil {
		return nil, err
	}
	link := "/cube/" + cubeID.String() + "/manage"
	if err := insertNotification(ctx, tx, &Notification{
		UserID:  newOwnerID,
		Kind:    NotificationCubeOwnershipReceived,
		Title:   "You're now the owner of " + name,
		Link:    &link,
		Payload: payload,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return oldOwnerID, nil
}

// CubeMember is a member's user row and their effective role in the cube. User is
// embedded so callers that only want the user (m.Public()) read it directly.
type CubeMember struct {
	domain.User
	Role string `json:"cube_role"`
}

// ListCubeMembers returns a cube's members as full user rows with their effective
// role, ordered by join time, for the owner picker and the members admin panel.
func (s *Store) ListCubeMembers(ctx context.Context, cubeID uuid.UUID) ([]CubeMember, error) {
	rows, err := s.pool.Query(ctx, `SELECT
		u.id, u.username, u.email, u.display_name, u.bio, u.avatar, u.role, u.password_hash, u.created_at, u.updated_at,
		CASE WHEN c.owner_id = u.id THEN 'owner' ELSE m.role END
		FROM cube_members m JOIN users u ON u.id = m.user_id JOIN cubes c ON c.id = m.cube_id
		WHERE m.cube_id=$1 ORDER BY m.joined_at`, cubeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CubeMember
	for rows.Next() {
		var m CubeMember
		u := &m.User
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.DisplayName, &u.Bio, &u.Avatar,
			&u.Role, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RemoveCubeMember drops a member, and with them their pin of the cube: a pinned cube's
// pinner is a member (I2). Their decks stay theirs and keep their tags (I3), which is
// why nothing here touches decklists. Removing the owner is refused — ownership is
// transferred, not abandoned.
func (s *Store) RemoveCubeMember(ctx context.Context, cubeID, userID uuid.UUID) error {
	owner, err := s.IsCubeOwner(ctx, cubeID, userID)
	if err != nil {
		return err
	}
	if owner {
		return ErrConflict
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ct, err := tx.Exec(ctx, `DELETE FROM cube_members WHERE cube_id=$1 AND user_id=$2`, cubeID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM profile_pinned_cubes WHERE cube_id=$1 AND user_id=$2`, cubeID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// --- invites ---

// CreateInvite records a pending invite. Re-inviting a user who declined (or was
// removed after accepting) resets their existing row to pending rather than erroring
// on the UNIQUE(cube_id, invitee_id) constraint.
func (s *Store) CreateInvite(ctx context.Context, cubeID, inviteeID, invitedBy uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `
		INSERT INTO cube_invites (cube_id, invitee_id, invited_by, status)
		VALUES ($1,$2,$3,'pending')
		ON CONFLICT (cube_id, invitee_id)
		DO UPDATE SET status='pending', invited_by=$3, created_at=now(), responded_at=NULL
		RETURNING id`, cubeID, inviteeID, invitedBy).Scan(&id)
	return id, err
}

// CubeInviteView is a pending invite joined to the names a UI needs, so neither the
// dashboard nor the members panel has to look users/cubes up per row.
type CubeInviteView struct {
	ID          uuid.UUID `json:"id"`
	CubeID      uuid.UUID `json:"cube_id"`
	CubeName    string    `json:"cube_name"`
	InviteeID   uuid.UUID `json:"invitee_id"`
	InviteeName string    `json:"invitee_name"`
	InvitedBy   *string   `json:"invited_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// ListUserInvites returns a user's pending invites, for their dashboard.
func (s *Store) ListUserInvites(ctx context.Context, userID uuid.UUID) ([]CubeInviteView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.cube_id, c.name, i.invitee_id, invitee.display_name,
		       inviter.display_name, i.created_at
		FROM cube_invites i
		JOIN cubes c ON c.id = i.cube_id
		JOIN users invitee ON invitee.id = i.invitee_id
		LEFT JOIN users inviter ON inviter.id = i.invited_by
		WHERE i.invitee_id=$1 AND i.status='pending'
		ORDER BY i.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return scanInviteViews(rows)
}

// ListCubeInvites returns a cube's outstanding invites, for the owner's members panel.
func (s *Store) ListCubeInvites(ctx context.Context, cubeID uuid.UUID) ([]CubeInviteView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.cube_id, c.name, i.invitee_id, invitee.display_name,
		       inviter.display_name, i.created_at
		FROM cube_invites i
		JOIN cubes c ON c.id = i.cube_id
		JOIN users invitee ON invitee.id = i.invitee_id
		LEFT JOIN users inviter ON inviter.id = i.invited_by
		WHERE i.cube_id=$1 AND i.status='pending'
		ORDER BY i.created_at DESC`, cubeID)
	if err != nil {
		return nil, err
	}
	return scanInviteViews(rows)
}

func scanInviteViews(rows pgx.Rows) ([]CubeInviteView, error) {
	defer rows.Close()
	out := []CubeInviteView{}
	for rows.Next() {
		var v CubeInviteView
		if err := rows.Scan(&v.ID, &v.CubeID, &v.CubeName, &v.InviteeID, &v.InviteeName,
			&v.InvitedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetInviteRecipient returns the invitee a pending invite is addressed to, so a
// handler can confirm the caller is the one accepting/declining it.
func (s *Store) GetInviteRecipient(ctx context.Context, inviteID uuid.UUID) (uuid.UUID, error) {
	var invitee uuid.UUID
	err := s.pool.QueryRow(ctx,
		`SELECT invitee_id FROM cube_invites WHERE id=$1 AND status='pending'`, inviteID).Scan(&invitee)
	if err != nil {
		return uuid.Nil, normErr(err)
	}
	return invitee, nil
}

// AcceptInvite enrolls the invitee and marks the invite accepted, in one transaction.
func (s *Store) AcceptInvite(ctx context.Context, inviteID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var cubeID, inviteeID uuid.UUID
	if err := tx.QueryRow(ctx, `
		UPDATE cube_invites SET status='accepted', responded_at=now()
		WHERE id=$1 AND status='pending'
		RETURNING cube_id, invitee_id`, inviteID).Scan(&cubeID, &inviteeID); err != nil {
		return normErr(err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO cube_members (cube_id, user_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`,
		cubeID, inviteeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) DeclineInvite(ctx context.Context, inviteID uuid.UUID) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE cube_invites SET status='declined', responded_at=now() WHERE id=$1 AND status='pending'`,
		inviteID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
