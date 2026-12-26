package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// The inbox API (PWS-140 §C5): the caller's system notifications, and the unread
// counts the user dropdown badges. Every route reads or writes only the caller's own.

const (
	defaultNotificationLimit = 50
	maxNotificationLimit     = 200
)

// handleListNotifications serves GET /me/notifications?limit=, newest first.
func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	limit := defaultNotificationLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxNotificationLimit {
			writeErr(w, http.StatusBadRequest, "limit must be 1-200")
			return
		}
		limit = n
	}
	out, err := s.store.ListNotifications(r.Context(), appctx.From(r.Context()).UserID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list notifications")
		return
	}
	if out == nil {
		out = []store.Notification{}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleReadNotification serves POST /me/notifications/{id}/read. Someone else's
// notification is 404, like one that doesn't exist.
func (s *Server) handleReadNotification(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.store.MarkNotificationRead(r.Context(), id, appctx.From(r.Context()).UserID); err != nil {
		writeErr(w, statusForStoreErr(err), "notification not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleReadAllNotifications serves POST /me/notifications/read-all.
func (s *Server) handleReadAllNotifications(w http.ResponseWriter, r *http.Request) {
	if err := s.store.MarkAllNotificationsRead(r.Context(), appctx.From(r.Context()).UserID); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not mark notifications read")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleInboxUnread serves GET /me/inbox/unread: pending invites and unread
// notifications.
func (s *Server) handleInboxUnread(w http.ResponseWriter, r *http.Request) {
	invites, notifications, err := s.store.InboxUnread(r.Context(), appctx.From(r.Context()).UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not count unread")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"invites": invites, "notifications": notifications})
}
