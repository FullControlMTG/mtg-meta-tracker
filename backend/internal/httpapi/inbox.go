package httpapi

import "net/http"

// The inbox API (PWS-140 §C5). Stubs until the notifications ticket lands.

// handleListNotifications serves GET /me/notifications.
func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handleReadNotification serves POST /me/notifications/{id}/read.
func (s *Server) handleReadNotification(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handleReadAllNotifications serves POST /me/notifications/read-all.
func (s *Server) handleReadAllNotifications(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handleInboxUnread serves GET /me/inbox/unread.
func (s *Server) handleInboxUnread(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}
