package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// The announcement banners on / (PWS-184). Anyone may read the enabled ones meant
// for them; only an admin sees, writes or reorders the full list.

const (
	audienceEveryone = "everyone"
	audienceSignedIn = "signed_in"
	audienceAdmins   = "admins"
	audienceUsers    = "users"

	maxAnnouncementLen = 2000
)

var announcementColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// audiencesFor is every audience whose banners caller sees. "users" means role
// user, so an admin is in "admins" and not "users".
func audiencesFor(caller appctx.Caller) []string {
	switch {
	case caller.IsAdmin():
		return []string{audienceEveryone, audienceSignedIn, audienceAdmins}
	case caller.IsAuthenticated():
		return []string{audienceEveryone, audienceSignedIn, audienceUsers}
	default:
		return []string{audienceEveryone}
	}
}

// visibleAnnouncement is what the public read exposes: enough to render and to key
// a dismissal, and nothing about who the banner is for.
type visibleAnnouncement struct {
	ID       uuid.UUID `json:"id"`
	Markdown string    `json:"markdown"`
	Color    string    `json:"color"`
	Revision int       `json:"revision"`
}

// announcementInput is the body of a create or a patch; nil is "not sent".
type announcementInput struct {
	Markdown *string `json:"markdown"`
	Color    *string `json:"color"`
	Audience *string `json:"audience"`
	Enabled  *bool   `json:"enabled"`
}

// validateAnnouncement normalizes the sent fields in place — markdown trimmed, color
// lower-cased — and returns the first bad one. Whether a field must be sent is the
// caller's call.
func validateAnnouncement(in *announcementInput) *fieldError {
	if in.Markdown != nil {
		v := strings.TrimSpace(*in.Markdown)
		if fe := checkLen("markdown", v, 1, maxAnnouncementLen); fe != nil {
			return fe
		}
		in.Markdown = &v
	}
	if in.Color != nil {
		if !announcementColor.MatchString(*in.Color) {
			return &fieldError{"color", "invalid"}
		}
		v := strings.ToLower(*in.Color)
		in.Color = &v
	}
	if in.Audience != nil {
		switch *in.Audience {
		case audienceEveryone, audienceSignedIn, audienceAdmins, audienceUsers:
		default:
			return &fieldError{"audience", "invalid"}
		}
	}
	return nil
}

// validateNewAnnouncement is validateAnnouncement for a create, where every field
// but enabled is required.
func validateNewAnnouncement(in *announcementInput) *fieldError {
	if in.Markdown == nil {
		return &fieldError{"markdown", "required"}
	}
	if in.Color == nil {
		return &fieldError{"color", "required"}
	}
	if in.Audience == nil {
		return &fieldError{"audience", "required"}
	}
	return validateAnnouncement(in)
}

func (s *Server) handleListVisibleAnnouncements(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListVisibleAnnouncements(r.Context(), audiencesFor(appctx.From(r.Context())))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list announcements")
		return
	}
	out := make([]visibleAnnouncement, 0, len(rows))
	for _, a := range rows {
		out = append(out, visibleAnnouncement{a.ID, a.Markdown, a.Color, a.Revision})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleListAnnouncements(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListAnnouncements(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list announcements")
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) handleCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	var in announcementInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if fe := validateNewAnnouncement(&in); fe != nil {
		writeInvalidField(w, fe.field, fe.reason)
		return
	}
	// New banners start off so a draft can be previewed before it goes live.
	enabled := in.Enabled != nil && *in.Enabled
	a, err := s.store.CreateAnnouncement(r.Context(), *in.Markdown, *in.Color, *in.Audience, enabled)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create announcement")
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handlePatchAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, ok := announcementID(w, r)
	if !ok {
		return
	}
	var in announcementInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if fe := validateAnnouncement(&in); fe != nil {
		writeInvalidField(w, fe.field, fe.reason)
		return
	}
	a, err := s.store.UpdateAnnouncement(r.Context(), id, store.AnnouncementPatch{
		Markdown: in.Markdown, Color: in.Color, Audience: in.Audience, Enabled: in.Enabled,
	})
	if err != nil {
		writeErr(w, statusForStoreErr(err), "announcement not found")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleReorderAnnouncements(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	// A malformed id can't name an existing announcement, so it fails the same
	// permutation rule as an unknown one rather than being a bad body.
	ids := make([]uuid.UUID, 0, len(req.IDs))
	for _, raw := range req.IDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeInvalidField(w, "ids", "not_permutation")
			return
		}
		ids = append(ids, id)
	}
	rows, err := s.store.ReorderAnnouncements(r.Context(), ids)
	if errors.Is(err, store.ErrAnnouncementOrderMismatch) {
		writeInvalidField(w, "ids", "not_permutation")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not reorder announcements")
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) handleDeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, ok := announcementID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteAnnouncement(r.Context(), id); err != nil {
		writeErr(w, statusForStoreErr(err), "announcement not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// announcementID parses {id}. A malformed one names no announcement, so it is the
// same 404 as an unknown one.
func announcementID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "announcement not found")
		return uuid.Nil, false
	}
	return id, true
}
