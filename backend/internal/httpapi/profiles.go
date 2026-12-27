package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// Public profiles, pins and the user cubes listing (PWS-140 §C5). Profiles are public
// by design (D1): anyone, signed out included, may read one. What a profile lists —
// pinned decks and cubes — still goes through the viewer's read rules.

const (
	maxPinnedDecks   = 15
	maxPinnedCubes   = 3
	maxSocialLinks   = 6
	maxUserCubeLimit = 200
	maxURLLen        = 2048
)

// socialLinkHosts is the D6 allowlist. A link's host must be one of these, or its
// www./m. subdomain — an exact match, so "evilmoxfield.com" and
// "moxfield.com.evil.io" are refused.
var socialLinkHosts = []string{
	"archidekt.com", "moxfield.com", "youtube.com", "youtu.be",
	"x.com", "twitter.com", "instagram.com", "facebook.com",
}

// fieldError is a request field that failed validation, as invalid_field reports it.
type fieldError struct{ field, reason string }

// profileView builds the Profile type for u as the request's caller sees it.
func (s *Server) profileView(r *http.Request, u *domain.User) (map[string]any, error) {
	ctx := r.Context()
	profile, err := s.store.GetUserProfile(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	pinned, err := s.store.PinnedDecklists(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	// I2 keeps pinned decks public, so this filter drops nothing today; it is here so
	// a profile can never become the one listing that shows a deck its page would 404.
	pinned, err = readableDecks(s, r, pinned, func(d *domain.Decklist) uuid.UUID { return d.ID })
	if err != nil {
		return nil, err
	}
	caller := appctx.From(ctx)
	callerID, isAdmin := callerScope(caller)
	cubes, err := s.store.PinnedCubes(ctx, u.ID, callerID, isAdmin)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"user":         u.Public(),
		"profile":      profile,
		"pinned_decks": s.deckListItems(r, pinned),
		"pinned_cubes": s.withCubeCovers(r, cubes),
		"is_self":      caller.IsAuthenticated() && caller.UserID == u.ID,
	}, nil
}

// writeProfile answers with u's Profile, or a 500 if it could not be assembled.
func (s *Server) writeProfile(w http.ResponseWriter, r *http.Request, u *domain.User) {
	view, err := s.profileView(r, u)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// handleGetProfile serves GET /profiles/{username}.
func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.GetUserByUsername(r.Context(), chi.URLParam(r, "username"))
	if err != nil {
		writeErr(w, statusForStoreErr(err), "user not found")
		return
	}
	s.writeProfile(w, r, u)
}

// profileUpdate is PUT /me/profile's body. Every field is optional; an absent one is
// left as it is, and "" clears an optional one.
type profileUpdate struct {
	DisplayName *string `json:"display_name"`
	Bio         *string `json:"bio"`
	Avatar      *string `json:"avatar"`
	// AvatarURL is accepted and ignored: custom avatar URLs are retired, but the
	// decoder rejects unknown fields and a frontend from before the change must not
	// get a 400 mid-deploy. Remove it with the avatar_url column.
	AvatarURL   *string             `json:"avatar_url"`
	Pronouns    *string             `json:"pronouns"`
	Location    *string             `json:"location"`
	SocialLinks *[]store.SocialLink `json:"social_links"`
}

// handlePutProfile serves PUT /me/profile.
func (s *Server) handlePutProfile(w http.ResponseWriter, r *http.Request) {
	var req profileUpdate
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	caller := appctx.From(r.Context())
	u, err := s.store.GetUserByID(r.Context(), caller.UserID)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "user not found")
		return
	}
	profile, err := s.store.GetUserProfile(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load profile")
		return
	}
	if fe := applyProfileUpdate(u, &profile, req); fe != nil {
		writeInvalidField(w, fe.field, fe.reason)
		return
	}
	if err := s.store.SaveProfile(r.Context(), u, profile); err != nil {
		writeErr(w, statusForStoreErr(err), "could not save profile")
		return
	}
	s.revalidatePaths([]string{"/" + u.Username})
	s.writeProfile(w, r, u)
}

// applyProfileUpdate validates req and writes it onto u and p. On a validation
// failure it returns the first bad field, and u and p must be discarded.
func applyProfileUpdate(u *domain.User, p *store.UserProfile, req profileUpdate) *fieldError {
	if req.DisplayName != nil {
		v := strings.TrimSpace(*req.DisplayName)
		if fe := checkLen("display_name", v, 1, 60); fe != nil {
			return fe
		}
		u.DisplayName = v
	}
	if req.Bio != nil {
		v := strings.TrimSpace(*req.Bio)
		if fe := checkLen("bio", v, 0, 1000); fe != nil {
			return fe
		}
		u.Bio = optional(v)
	}
	if req.Avatar != nil {
		v := *req.Avatar
		if v != "" && !domain.ValidAvatar(v) {
			return &fieldError{"avatar", "unknown_avatar"}
		}
		u.Avatar = optional(v)
	}
	if req.Pronouns != nil {
		v := strings.TrimSpace(*req.Pronouns)
		if fe := checkLen("pronouns", v, 0, 40); fe != nil {
			return fe
		}
		p.Pronouns = optional(v)
	}
	if req.Location != nil {
		v := strings.TrimSpace(*req.Location)
		if fe := checkLen("location", v, 0, 80); fe != nil {
			return fe
		}
		p.Location = optional(v)
	}
	if req.SocialLinks != nil {
		links, fe := validateSocialLinks(*req.SocialLinks)
		if fe != nil {
			return fe
		}
		p.SocialLinks = links
	}
	return nil
}

// validateSocialLinks checks the D6 rules — at most six links, a 1–40 character
// label, an https URL on the allowlist — and returns the links trimmed.
func validateSocialLinks(in []store.SocialLink) ([]store.SocialLink, *fieldError) {
	if len(in) > maxSocialLinks {
		return nil, &fieldError{"social_links", "too_many"}
	}
	out := make([]store.SocialLink, len(in))
	for i, l := range in {
		path := fmt.Sprintf("social_links[%d]", i)
		label := strings.TrimSpace(l.Label)
		if fe := checkLen(path+".label", label, 1, 40); fe != nil {
			return nil, fe
		}
		raw := strings.TrimSpace(l.URL)
		if fe := checkLen(path+".url", raw, 1, maxURLLen); fe != nil {
			return nil, fe
		}
		host, ok := httpsHost(raw)
		if !ok {
			return nil, &fieldError{path + ".url", "not_https"}
		}
		if !allowedSocialHost(host) {
			return nil, &fieldError{path + ".url", "host_not_allowed"}
		}
		out[i] = store.SocialLink{Label: label, URL: raw}
	}
	return out, nil
}

// httpsHost returns the lower-cased host of an absolute https URL. ok is false for
// any other scheme, or a URL without a host.
func httpsHost(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" {
		return "", false
	}
	return strings.ToLower(u.Hostname()), true
}

// allowedSocialHost reports whether host is an allowlisted domain or its www./m.
// subdomain.
func allowedSocialHost(host string) bool {
	for _, d := range socialLinkHosts {
		if host == d || host == "www."+d || host == "m."+d {
			return true
		}
	}
	return false
}

// checkLen bounds v's length in characters, as the database's char_length does.
func checkLen(field, v string, min, max int) *fieldError {
	n := utf8.RuneCountInString(v)
	switch {
	case n < min:
		return &fieldError{field, "required"}
	case n > max:
		return &fieldError{field, "too_long"}
	}
	return nil
}

// optional maps "" to nil, so a cleared field is stored as NULL rather than "".
func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// handlePutPins serves PUT /me/pins: an ordered, full replacement of the caller's
// pinned decks and cubes.
func (s *Server) handlePutPins(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeckIDs []uuid.UUID `json:"deck_ids"`
		CubeIDs []uuid.UUID `json:"cube_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	// A repeated ID is one pin; keeping its first position is what the user meant.
	decks, cubes := dedupeIDs(req.DeckIDs), dedupeIDs(req.CubeIDs)
	if len(decks) > maxPinnedDecks || len(cubes) > maxPinnedCubes {
		writeCodedErr(w, http.StatusUnprocessableEntity,
			fmt.Sprintf("pin at most %d decks and %d cubes", maxPinnedDecks, maxPinnedCubes),
			"pin_limit", map[string]int{"max_decks": maxPinnedDecks, "max_cubes": maxPinnedCubes})
		return
	}
	caller := appctx.From(r.Context())
	err := s.store.ReplacePins(r.Context(), caller.UserID, caller.IsAdmin(), decks, cubes)
	var pe *store.PinInvalidError
	if errors.As(err, &pe) {
		writeCodedErr(w, http.StatusUnprocessableEntity, pe.Error(), "pin_invalid",
			map[string]string{"id": pe.ID.String(), "kind": pe.Kind, "reason": pe.Reason})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not save pins")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), caller.UserID)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "user not found")
		return
	}
	s.revalidatePaths([]string{"/" + u.Username})
	s.writeProfile(w, r, u)
}

// dedupeIDs drops repeats, keeping each ID's first position.
func dedupeIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// handleListUserCubes serves GET /users/{username}/cubes: the cubes the user owns or
// belongs to that the caller may read, most recently updated first.
func (s *Server) handleListUserCubes(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxUserCubeLimit {
			writeErr(w, http.StatusBadRequest, "limit must be 1-200")
			return
		}
		limit = n
	}
	u, err := s.store.GetUserByUsername(r.Context(), chi.URLParam(r, "username"))
	if err != nil {
		writeErr(w, statusForStoreErr(err), "user not found")
		return
	}
	callerID, isAdmin := callerScope(appctx.From(r.Context()))
	cubes, err := s.store.ListUserCubes(r.Context(), u.ID, callerID, isAdmin, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list cubes")
		return
	}
	writeJSON(w, http.StatusOK, s.withCubeCovers(r, cubes))
}
