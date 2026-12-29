package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Notification kinds, matching the CHECK on notifications.kind.
const (
	NotificationPinRemoved      = "pin_removed"
	NotificationDeckMadePrivate = "deck_made_private"
	NotificationSystem          = "system"

	NotificationCubeAdminGranted      = "cube_admin_granted"
	NotificationCubeOwnershipReceived = "cube_ownership_received"
)

// Notification is one inbox system message. Link is an app-relative path.
type Notification struct {
	ID        uuid.UUID       `json:"id"`
	UserID    uuid.UUID       `json:"-"`
	Kind      string          `json:"kind"`
	Title     string          `json:"title"`
	Body      *string         `json:"body"`
	Link      *string         `json:"link"`
	Payload   json.RawMessage `json:"payload"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

// execer is what inserting a notification needs, so the cube-private cascade can
// write them inside its own transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func insertNotification(ctx context.Context, q execer, n *Notification) error {
	payload := n.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	_, err := q.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, title, body, link, payload)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		n.UserID, n.Kind, n.Title, n.Body, n.Link, payload)
	return err
}

// CreateNotification adds a message to a user's inbox.
func (s *Store) CreateNotification(ctx context.Context, n *Notification) error {
	return insertNotification(ctx, s.pool, n)
}

// ListNotifications returns a user's notifications, newest first.
func (s *Store) ListNotifications(ctx context.Context, userID uuid.UUID, limit int) ([]Notification, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, kind, title, body, link, payload, read_at, created_at
		FROM notifications WHERE user_id=$1
		ORDER BY created_at DESC, id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notification, error) {
		var n Notification
		err := row.Scan(&n.ID, &n.UserID, &n.Kind, &n.Title, &n.Body, &n.Link, &n.Payload,
			&n.ReadAt, &n.CreatedAt)
		return n, err
	})
}

// MarkNotificationRead marks one of the user's notifications read. Someone else's
// notification is ErrNotFound, the same as one that doesn't exist. Re-reading keeps
// the first read time.
func (s *Store) MarkNotificationRead(ctx context.Context, id, userID uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE notifications SET read_at = coalesce(read_at, now())
		WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAllNotificationsRead marks every unread notification of the user read.
func (s *Store) MarkAllNotificationsRead(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE notifications SET read_at = now() WHERE user_id=$1 AND read_at IS NULL`, userID)
	return err
}

// InboxUnread counts what the inbox badge shows: the user's pending cube invites and
// unread notifications.
func (s *Store) InboxUnread(ctx context.Context, userID uuid.UUID) (invites, notifications int, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM cube_invites WHERE invitee_id=$1 AND status='pending'),
		  (SELECT count(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL)`,
		userID).Scan(&invites, &notifications)
	return invites, notifications, err
}
