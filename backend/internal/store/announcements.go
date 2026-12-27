package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Announcements are the admin-managed banners (PWS-184), each targeted at some
// viewer groups (audiences) on some pages (locations). The store keeps
// position dense (0..n-1) on every write and applies the revision rule; input
// validation is the handler's, and the table's CHECKs are the backstop.

// ErrAnnouncementOrderMismatch is a reorder whose ids are not exactly the existing
// announcements, each once.
var ErrAnnouncementOrderMismatch = errors.New("announcement ids are not a permutation of the existing ones")

// Announcement is one announcements row.
type Announcement struct {
	ID        uuid.UUID `json:"id"`
	Markdown  string    `json:"markdown"`
	Color     string    `json:"color"`
	Audiences []string  `json:"audiences"`
	Locations []string  `json:"locations"`
	Enabled   bool      `json:"enabled"`
	Position  int       `json:"position"`
	Revision  int       `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AnnouncementPatch is a partial update; a nil field is left as it is.
type AnnouncementPatch struct {
	Markdown  *string
	Color     *string
	Audiences *[]string
	Locations *[]string
	Enabled   *bool
}

func (p AnnouncementPatch) empty() bool {
	return p.Markdown == nil && p.Color == nil && p.Audiences == nil && p.Locations == nil &&
		p.Enabled == nil
}

const announcementCols = `id, markdown, color, audiences, locations, enabled, position, revision, created_at, updated_at`

// lockAnnouncements serializes the writes that compute or rewrite positions, so two
// concurrent creates can't both take max+1 and a reorder can't miss a row inserted
// mid-check. Plain reads don't conflict with this mode.
const lockAnnouncements = `LOCK TABLE announcements IN SHARE ROW EXCLUSIVE MODE`

func scanAnnouncement(row pgx.Row) (Announcement, error) {
	var a Announcement
	err := row.Scan(&a.ID, &a.Markdown, &a.Color, &a.Audiences, &a.Locations, &a.Enabled,
		&a.Position, &a.Revision, &a.CreatedAt, &a.UpdatedAt)
	return a, normErr(err)
}

// queryAnnouncements runs a select of announcementCols. The result is never nil, so
// it encodes as [] rather than null.
func queryAnnouncements(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, sql string, args ...any) ([]Announcement, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Announcement{}
	for rows.Next() {
		a, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

const listAnnouncementsSQL = `SELECT ` + announcementCols + ` FROM announcements ORDER BY position, id`

// ListAnnouncements returns every announcement, disabled included, in display order.
func (s *Store) ListAnnouncements(ctx context.Context) ([]Announcement, error) {
	return queryAnnouncements(ctx, s.pool, listAnnouncementsSQL)
}

// ListVisibleAnnouncements returns the enabled announcements meant for group on any
// of locations, in display order, each once however many of locations it matches.
// Which group a caller is in, and which locations a page is, are the handler's call.
func (s *Store) ListVisibleAnnouncements(ctx context.Context, group string, locations []string) ([]Announcement, error) {
	return queryAnnouncements(ctx, s.pool, `SELECT `+announcementCols+` FROM announcements
		WHERE enabled AND $1 = ANY(audiences) AND locations && $2::text[]
		ORDER BY position, id`, group, locations)
}

// CreateAnnouncement appends a new announcement at the end of the order.
func (s *Store) CreateAnnouncement(ctx context.Context, markdown, color string,
	audiences, locations []string, enabled bool) (Announcement, error) {
	var a Announcement
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockAnnouncements); err != nil {
			return err
		}
		var err error
		a, err = scanAnnouncement(tx.QueryRow(ctx, `
			INSERT INTO announcements (markdown, color, audiences, locations, enabled, position)
			VALUES ($1, $2, $3, $4, $5, (SELECT coalesce(max(position), -1) + 1 FROM announcements))
			RETURNING `+announcementCols, markdown, color, audiences, locations, enabled))
		return err
	})
	return a, err
}

// UpdateAnnouncement applies patch. An edit that changes markdown, color, audiences
// or locations bumps revision, which re-shows the banner to everyone who dismissed
// it; setting a field to its current value, or toggling enabled, does not. The
// arrays compare exactly, so the caller must normalize them as the handler does. An
// empty patch writes nothing and returns the row. An unknown id is ErrNotFound.
func (s *Store) UpdateAnnouncement(ctx context.Context, id uuid.UUID, patch AnnouncementPatch) (Announcement, error) {
	if patch.empty() {
		return scanAnnouncement(s.pool.QueryRow(ctx,
			`SELECT `+announcementCols+` FROM announcements WHERE id=$1`, id))
	}
	return scanAnnouncement(s.pool.QueryRow(ctx, `
		UPDATE announcements SET
			markdown  = coalesce($2, markdown),
			color     = coalesce($3, color),
			audiences = coalesce($4::text[], audiences),
			locations = coalesce($5::text[], locations),
			enabled   = coalesce($6, enabled),
			revision = revision + CASE
				WHEN (coalesce($2, markdown), coalesce($3, color),
				      coalesce($4::text[], audiences), coalesce($5::text[], locations))
				     IS DISTINCT FROM (markdown, color, audiences, locations) THEN 1 ELSE 0 END,
			updated_at = now()
		WHERE id = $1
		RETURNING `+announcementCols,
		id, patch.Markdown, patch.Color, textArray(patch.Audiences), textArray(patch.Locations),
		patch.Enabled))
}

// textArray is p as a query argument: NULL when not sent, so coalesce keeps the
// column, and the slice itself otherwise.
func textArray(p *[]string) any {
	if p == nil {
		return nil
	}
	return *p
}

// ReorderAnnouncements sets the display order to ids, which must name every
// announcement exactly once; otherwise it is ErrAnnouncementOrderMismatch and
// nothing changes. It returns the announcements in their new order.
func (s *Store) ReorderAnnouncements(ctx context.Context, ids []uuid.UUID) ([]Announcement, error) {
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return nil, ErrAnnouncementOrderMismatch
		}
		seen[id] = true
	}
	var out []Announcement
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockAnnouncements); err != nil {
			return err
		}
		// ids are distinct, so they are a permutation iff every one exists and
		// there are as many as there are rows.
		var total, matched int
		if err := tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE id = ANY($1))
			FROM announcements`, ids).Scan(&total, &matched); err != nil {
			return err
		}
		if total != len(ids) || matched != len(ids) {
			return ErrAnnouncementOrderMismatch
		}
		if _, err := tx.Exec(ctx, `
			UPDATE announcements a SET position = o.ord - 1, updated_at = now()
			  FROM unnest($1::uuid[]) WITH ORDINALITY AS o(id, ord)
			 WHERE a.id = o.id AND a.position <> o.ord - 1`, ids); err != nil {
			return err
		}
		var err error
		out, err = queryAnnouncements(ctx, tx, listAnnouncementsSQL)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DeleteAnnouncement removes an announcement and closes the gap it leaves in the
// order. An unknown id is ErrNotFound.
func (s *Store) DeleteAnnouncement(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockAnnouncements); err != nil {
			return err
		}
		ct, err := tx.Exec(ctx, `DELETE FROM announcements WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		// Renumber from scratch rather than shifting by one, so the order comes out
		// dense whatever state it was in.
		_, err = tx.Exec(ctx, `
			UPDATE announcements a SET position = r.rn - 1, updated_at = now()
			  FROM (SELECT id, row_number() OVER (ORDER BY position, id) AS rn
			          FROM announcements) r
			 WHERE a.id = r.id AND a.position <> r.rn - 1`)
		return err
	})
}
