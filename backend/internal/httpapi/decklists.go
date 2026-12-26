package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// enqueueRecompute refreshes a cube's analytics. uuid.Nil — a deck filed under no
// cube — has none to refresh.
func (s *Server) enqueueRecompute(r *http.Request, cubeID uuid.UUID, trigger string) {
	if cubeID == uuid.Nil {
		return
	}
	_ = s.store.EnqueueJob(r.Context(), "recompute_analytics",
		map[string]string{"cube_id": cubeID.String(), "trigger": trigger},
		"recompute:"+cubeID.String())
}

func (s *Server) decklistView(r *http.Request, d *domain.Decklist) map[string]any {
	cards, _ := s.store.GetDecklistCardsView(r.Context(), d.ID)
	ids := make([]uuid.UUID, 0, len(cards))
	for _, c := range cards {
		if c.IsResolved && c.Board == domain.BoardMain && c.CardID != nil {
			ids = append(ids, *c.CardID)
		}
	}
	// Main board only, like colors and card stats: a piece sitting in the
	// sideboard is not a combo the deck can assemble.
	combos, _ := s.store.MatchCombos(r.Context(), deckCube(d), ids)
	view := map[string]any{
		"decklist":      d,
		"color_string":  domain.ColorIdentity(d.ColorIdentity).String(),
		"splash_string": domain.ColorIdentity(d.SplashColors).String(),
		"cards":         cards,
		"combos":        combos,
		"collections":   s.deckCollections(r, []uuid.UUID{d.ID})[d.ID],
	}
	if u, err := s.store.GetUserByID(r.Context(), d.UserID); err == nil {
		view["user"] = u.Public()
	}
	return view
}

// resolveOwner interprets the owner sent with a deck save, scoped to the deck's cube.
// Empty keeps `current`. Assigning the deck to someone else is a cube-owner/admin
// action, and the target must be a member of the cube — the picker only ever offers
// members, and this is the server-side guarantee behind it.
func (s *Server) resolveOwner(r *http.Request, cubeID uuid.UUID, requested string, current uuid.UUID) (uuid.UUID, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return current, nil
	}
	id, err := uuid.Parse(requested)
	if err != nil {
		return uuid.Nil, apiError{http.StatusBadRequest, "invalid user id"}
	}
	if id == current {
		return current, nil
	}
	caller := appctx.From(r.Context())
	mayAssign := caller.IsAdmin()
	if !mayAssign {
		if owner, err := s.store.IsCubeOwner(r.Context(), cubeID, caller.UserID); err == nil {
			mayAssign = owner
		}
	}
	if !mayAssign {
		return uuid.Nil, apiError{http.StatusForbidden, "only the cube owner or an admin may set the deck owner"}
	}
	member, err := s.store.IsCubeMember(r.Context(), cubeID, id)
	if err != nil {
		return uuid.Nil, apiError{http.StatusInternalServerError, "could not check membership"}
	}
	if !member {
		return uuid.Nil, apiError{http.StatusBadRequest, "user is not a member of this cube"}
	}
	return id, nil
}

// revalidateOwnerChange refreshes both profile pages after a deck changes hands.
// They are ISR (revalidate = 3600), so without this the deck lists the wrong
// person for up to an hour.
func (s *Server) revalidateOwnerChange(r *http.Request, from, to uuid.UUID) {
	if from == to {
		return
	}
	var paths []string
	for _, id := range []uuid.UUID{from, to} {
		if u, err := s.store.GetUserByID(r.Context(), id); err == nil {
			paths = append(paths, "/users/"+u.Username)
		}
	}
	if len(paths) > 0 {
		s.revalidatePaths(paths)
	}
}

// withUnresolved reports the names a save could not match, so a card that was
// silently dropped is visible in the response that dropped it. Only /infer-colors
// used to say anything, which meant an actual save could quietly lose cards.
// Always a list, never null, so the client can render it without a nil check.
func withUnresolved(view map[string]any, unresolved []string) map[string]any {
	if unresolved == nil {
		unresolved = []string{}
	}
	view["unresolved"] = unresolved
	return view
}

// handleListDecklists lists a cube's decks that the caller may read. The cube is
// required and access-gated.
func (s *Server) handleListDecklists(w http.ResponseWriter, r *http.Request) {
	cubeID, ok := s.cubeParamAccess(w, r)
	if !ok {
		return
	}
	f := store.DecklistFilter{CubeID: &cubeID}
	if v := r.URL.Query().Get("user"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid user id")
			return
		}
		f.UserID = &id
	}
	decks, err := s.store.ListDecklists(r.Context(), f)
	if err == nil {
		// A public cube can hold private decks; only their readers see them listed.
		decks, err = readableDecks(s, r, decks, func(d *domain.Decklist) uuid.UUID { return d.ID })
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list decklists")
		return
	}
	out := s.deckListItems(r, decks)
	// This listing is of one cube, so its rows name that cube even when a deck is
	// also filed under an older one.
	if c, err := s.store.GetCube(r.Context(), cubeID); err == nil {
		for _, item := range out {
			item["cube_name"] = c.Name
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGetDecklist(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	if !s.requireDeckAccess(w, r, d) {
		return
	}
	writeJSON(w, http.StatusOK, s.decklistView(r, d))
}

func (s *Server) handleCreateDecklist(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CubeID string `json:"cube_id"`
		// Owner. Empty means the caller; only an admin may name someone else.
		UserID      string `json:"user_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Archetype   string `json:"archetype"`
		SourceURL   string `json:"source_url"`
		DecklistRaw string `json:"decklist_raw"`
		Status      string `json:"status"`
		// The day the deck was played, "2006-01-02". Omitted means today.
		PlayedAt string `json:"played_at"`
		// Optional record, if the deck was already played before listing.
		GamesPlayed *int    `json:"games_played"`
		Wins        int     `json:"wins"`
		Losses      int     `json:"losses"`
		EventName   *string `json:"event_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	cubeID, err := uuid.Parse(strings.TrimSpace(req.CubeID))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid cube id")
		return
	}
	if !s.requireCubeMember(w, r, cubeID) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	if strings.TrimSpace(req.DecklistRaw) == "" {
		writeErr(w, http.StatusBadRequest, "decklist_raw required")
		return
	}
	status := domain.StatusActive
	if req.Status != "" {
		if !validStatus(req.Status) {
			writeErr(w, http.StatusBadRequest, "invalid status")
			return
		}
		status = req.Status
	}
	playedAt, err := s.parsePlayedAt(req.PlayedAt)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	resolved, err := s.resolver.Resolve(r.Context(), cubeID, decklist.ParseList(req.DecklistRaw))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "could not resolve cards: "+err.Error())
		return
	}

	caller := appctx.From(r.Context())
	ownerID, err := s.resolveOwner(r, cubeID, req.UserID, caller.UserID)
	if err != nil {
		writeAPIErr(w, err)
		return
	}
	format := domain.FormatCube
	d := &domain.Decklist{
		CubeID:        &cubeID,
		Format:        &format,
		UserID:        ownerID,
		Name:          req.Name,
		ColorIdentity: resolved.ColorIdentity,
		SplashColors:  resolved.SplashColors,
		DecklistRaw:   req.DecklistRaw,
		CardCount:     countMain(resolved.Cards),
		Status:        status,
		PlayedAt:      playedAt,
	}
	if req.Description != "" {
		d.Description = &req.Description
	}
	if req.Archetype != "" {
		if !validArchetype(req.Archetype) {
			writeErr(w, http.StatusBadRequest, "invalid archetype")
			return
		}
		d.Archetype = &req.Archetype
	}
	if req.SourceURL != "" {
		d.SourceURL = &req.SourceURL
	}
	// Optional record supplied at create time.
	hasRecord := req.GamesPlayed != nil || req.Wins > 0 || req.Losses > 0 || req.EventName != nil
	var rec store.DecklistRecord
	if hasRecord {
		rec, err = buildRecord(req.GamesPlayed, req.Wins, req.Losses, req.EventName)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	if err := s.store.CreateDecklist(r.Context(), d, resolved.Cards); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create decklist")
		return
	}
	if hasRecord {
		if err := s.store.UpdateDecklistRecord(r.Context(), d.ID, rec); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not save record")
			return
		}
		d, _ = s.store.GetDecklist(r.Context(), d.ID)
	}
	s.enqueueRecompute(r, cubeID, "deck_created")
	writeJSON(w, http.StatusCreated, withUnresolved(s.decklistView(r, d), resolved.Unresolved))
}

func (s *Server) handlePatchDecklist(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	if !appctx.From(r.Context()).CanMutateOwned(d.UserID) {
		writeErr(w, http.StatusForbidden, "not allowed")
		return
	}
	var req struct {
		// Reassigns the deck. Admin-only; see resolveOwner.
		UserID      *string `json:"user_id"`
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Archetype   *string `json:"archetype"`
		SourceURL   *string `json:"source_url"`
		DecklistRaw *string `json:"decklist_raw"`
		Status      *string `json:"status"`
		// "2006-01-02". Absent leaves the date alone; it can be changed, never cleared.
		PlayedAt *string `json:"played_at"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	prevOwner := d.UserID
	if req.UserID != nil {
		owner, err := s.resolveOwner(r, deckCube(d), *req.UserID, d.UserID)
		if err != nil {
			writeAPIErr(w, err)
			return
		}
		d.UserID = owner
	}
	if req.Name != nil {
		d.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		d.Description = req.Description
	}
	if req.Archetype != nil {
		switch {
		case *req.Archetype == "": // the form's "none" option clears the tag
			d.Archetype = nil
		case !validArchetype(*req.Archetype):
			writeErr(w, http.StatusBadRequest, "invalid archetype")
			return
		default:
			d.Archetype = req.Archetype
		}
	}
	if req.SourceURL != nil {
		d.SourceURL = req.SourceURL
	}
	if req.Status != nil {
		if !validStatus(*req.Status) {
			writeErr(w, http.StatusBadRequest, "invalid status")
			return
		}
		d.Status = *req.Status
	}
	if req.PlayedAt != nil {
		// Unlike create, an empty string here is not "today" — it is a form sending a
		// cleared date input, and the deck's date is not nullable. Reject it.
		played, err := s.parsePlayedAt(*req.PlayedAt)
		if err != nil || *req.PlayedAt == "" {
			writeErr(w, http.StatusBadRequest, "played_at must be a date (YYYY-MM-DD)")
			return
		}
		d.PlayedAt = played
	}

	var cards []domain.DecklistCard
	var unresolved []string
	if req.DecklistRaw != nil && *req.DecklistRaw != d.DecklistRaw {
		if strings.TrimSpace(*req.DecklistRaw) == "" {
			writeErr(w, http.StatusBadRequest, "decklist_raw cannot be empty")
			return
		}
		// Cards resolve against a cube's pool; with no cube every name would come
		// back unresolved and the saved list would silently lose its cards.
		if d.CubeID == nil {
			writeErr(w, http.StatusConflict, "deck is not in a cube; its list cannot be re-resolved")
			return
		}
		resolved, err := s.resolver.Resolve(r.Context(), *d.CubeID, decklist.ParseList(*req.DecklistRaw))
		if err != nil {
			writeErr(w, http.StatusBadGateway, "could not resolve cards: "+err.Error())
			return
		}
		d.DecklistRaw = *req.DecklistRaw
		d.ColorIdentity = resolved.ColorIdentity
		d.SplashColors = resolved.SplashColors
		d.CardCount = countMain(resolved.Cards)
		cards = resolved.Cards
		unresolved = resolved.Unresolved
	}

	if err := s.store.UpdateDecklist(r.Context(), d, cards); err != nil {
		writeErr(w, statusForStoreErr(err), "could not update decklist")
		return
	}
	s.enqueueRecompute(r, deckCube(d), "deck_updated")
	s.revalidateOwnerChange(r, prevOwner, d.UserID)
	writeJSON(w, http.StatusOK, withUnresolved(s.decklistView(r, d), unresolved))
}

func (s *Server) handlePatchDecklistRecord(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	if !appctx.From(r.Context()).CanMutateOwned(d.UserID) {
		writeErr(w, http.StatusForbidden, "not allowed")
		return
	}
	// The date the deck was played is not part of the record — it is a deck field,
	// patched through PATCH /decklists/{id}. Sending it here does nothing.
	var req struct {
		GamesPlayed *int    `json:"games_played"`
		Wins        int     `json:"wins"`
		Losses      int     `json:"losses"`
		EventName   *string `json:"event_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	rec, err := buildRecord(req.GamesPlayed, req.Wins, req.Losses, req.EventName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateDecklistRecord(r.Context(), id, rec); err != nil {
		writeErr(w, statusForStoreErr(err), "could not update record")
		return
	}
	s.enqueueRecompute(r, deckCube(d), "record_updated")
	d, _ = s.store.GetDecklist(r.Context(), id)
	writeJSON(w, http.StatusOK, s.decklistView(r, d))
}

func (s *Server) handleDeleteDecklist(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	if !appctx.From(r.Context()).CanMutateOwned(d.UserID) {
		writeErr(w, http.StatusForbidden, "not allowed")
		return
	}
	if err := s.store.DeleteDecklist(r.Context(), id); err != nil {
		writeErr(w, statusForStoreErr(err), "could not delete decklist")
		return
	}
	s.enqueueRecompute(r, deckCube(d), "deck_updated")
	// The recompute's own revalidation derives its paths from the cube's decklists,
	// which no longer include this one, so the deck's page and its owner's profile
	// (both ISR, revalidate = 3600) would keep serving the deleted deck for an hour.
	var paths []string
	if d.CubeID != nil {
		paths = append(paths, "/cube/"+d.CubeID.String()+"/decks/"+id.String())
	}
	if u, err := s.store.GetUserByID(r.Context(), d.UserID); err == nil {
		paths = append(paths, "/users/"+u.Username)
	}
	s.revalidatePaths(paths)
	w.WriteHeader(http.StatusNoContent)
}

// inferRequest is the body of both infer endpoints.
type inferRequest struct {
	CubeID      string `json:"cube_id"`
	DecklistRaw string `json:"decklist_raw"`
}

// handleInferColors resolves a list's cards and infers its colors while the deck form
// is being typed. The response exposes nothing stored, so there is no object check
// (PWS-140 D15/D16): a cube_id the caller can read resolves against that cube's pool
// first; any other cube_id — or none — resolves against Scryfall alone, so a private
// cube's pool never leaks through it.
//
// combos is deprecated (PWS-158 removes it; use /decklists/infer-combos): the readable
// cube's matched combos, or [] when no readable cube was given.
func (s *Server) handleInferColors(w http.ResponseWriter, r *http.Request) {
	var req inferRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	poolCube := uuid.Nil // no pool: Scryfall only
	if raw := strings.TrimSpace(req.CubeID); raw != "" {
		cubeID, err := uuid.Parse(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid cube id")
			return
		}
		readable, err := s.cubeReadable(r.Context(), cubeID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not check cube access")
			return
		}
		if readable {
			poolCube = cubeID
		}
	}
	resolved, mainIDs, err := s.resolveList(r.Context(), poolCube, req.DecklistRaw)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "could not resolve cards: "+err.Error())
		return
	}
	var resolvedNames []string
	for _, c := range resolved.Cards {
		if c.IsResolved {
			resolvedNames = append(resolvedNames, c.CardName)
		}
	}
	combos := []store.ComboView{}
	if poolCube != uuid.Nil {
		combos = s.matchCombos(r.Context(), poolCube, mainIDs)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"color_identity": resolved.ColorIdentity,
		"color_string":   domain.ColorIdentity(resolved.ColorIdentity).String(),
		"splash_colors":  resolved.SplashColors,
		"splash_string":  domain.ColorIdentity(resolved.SplashColors).String(),
		"resolved":       resolvedNames,
		"unresolved":     resolved.Unresolved,
		"combos":         combos,
	})
}

// handleInferCombos names the cube's combos a list assembles, so the deck form can show
// them while it is still being typed — the same match the saved deck will report. It
// exposes the cube's combos, so it takes the cube read rule (PWS-140 §C2).
func (s *Server) handleInferCombos(w http.ResponseWriter, r *http.Request) {
	var req inferRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	cubeID, err := uuid.Parse(strings.TrimSpace(req.CubeID))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid cube id")
		return
	}
	if !s.requireCubeAccess(w, r, cubeID) {
		return
	}
	_, mainIDs, err := s.resolveList(r.Context(), cubeID, req.DecklistRaw)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "could not resolve cards: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"combos": s.matchCombos(r.Context(), cubeID, mainIDs)})
}

// resolveList parses and resolves a raw list against poolCube's pool (none for
// uuid.Nil) then Scryfall, and returns the resolved main-board card IDs alongside.
func (s *Server) resolveList(ctx context.Context, poolCube uuid.UUID, raw string) (*decklist.Resolved, []uuid.UUID, error) {
	resolved, err := s.resolver.Resolve(ctx, poolCube, decklist.ParseList(raw))
	if err != nil {
		return nil, nil, err
	}
	var mainIDs []uuid.UUID
	for _, c := range resolved.Cards {
		if c.IsResolved && c.Board == domain.BoardMain && c.CardID != nil {
			mainIDs = append(mainIDs, *c.CardID)
		}
	}
	return resolved, mainIDs, nil
}

// matchCombos is best-effort: a lookup failure shows no combos rather than failing the
// preview, as before the split.
func (s *Server) matchCombos(ctx context.Context, cubeID uuid.UUID, mainIDs []uuid.UUID) []store.ComboView {
	combos, err := s.store.MatchCombos(ctx, cubeID, mainIDs)
	if err != nil || combos == nil {
		return []store.ComboView{}
	}
	return combos
}

// today is the current calendar day in the playgroup's timezone (config.Timezone,
// America/Los_Angeles). The server itself runs in UTC, where the day turns over
// mid-afternoon locally — a deck uploaded after 5pm would be dated tomorrow.
func (s *Server) today() time.Time {
	now := time.Now().In(s.cfg.Timezone)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// parsePlayedAt reads the date a deck was played. Empty means today, which the server
// decides — a browser's idea of the day is its own timezone's, and the deck belongs to
// a playgroup that sits in one.
//
// The wire format is a plain calendar day, "2006-01-02", which is what an <input
// type="date"> submits and what a DATE column stores; RFC3339 is accepted too, since
// that is how the field is *served* and a client may well hand back what it was given.
// The result is midnight UTC, so the calendar day survives the round trip whatever
// timezone anything downstream keeps.
func (s *Server) parsePlayedAt(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return s.today(), nil
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("played_at must be a date (YYYY-MM-DD)")
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

// handleToday serves the server's current date so a form's date picker can open on
// the same day the server would have chosen. Public: it is a clock, not data.
func (s *Server) handleToday(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"date":     s.today().Format("2006-01-02"),
		"timezone": s.cfg.Timezone.String(),
	})
}

// buildRecord validates the optional record fields and assembles a store record.
// games_played defaults to wins+losses when the caller omits it.
func buildRecord(gamesPlayed *int, wins, losses int, event *string) (store.DecklistRecord, error) {
	gp := wins + losses
	if gamesPlayed != nil {
		gp = *gamesPlayed
	}
	if gp < 0 || wins < 0 || losses < 0 {
		return store.DecklistRecord{}, fmt.Errorf("record values must be non-negative")
	}
	if wins+losses > gp {
		return store.DecklistRecord{}, fmt.Errorf("wins+losses exceeds games_played")
	}
	return store.DecklistRecord{
		GamesPlayed: gp,
		Wins:        wins,
		Losses:      losses,
		EventName:   event,
	}, nil
}

func validStatus(s string) bool {
	return s == domain.StatusDraft || s == domain.StatusActive || s == domain.StatusArchived
}

func validArchetype(s string) bool {
	switch s {
	case domain.ArchetypeAggro, domain.ArchetypeControl, domain.ArchetypeMidrange,
		domain.ArchetypeTempo, domain.ArchetypeCombo:
		return true
	}
	return false
}

// deckCube is the cube a deck is filed under, or uuid.Nil when it is in none.
func deckCube(d *domain.Decklist) uuid.UUID {
	if d.CubeID == nil {
		return uuid.Nil
	}
	return *d.CubeID
}

func countMain(cards []domain.DecklistCard) int {
	n := 0
	for _, c := range cards {
		if c.Board == domain.BoardMain {
			n += c.Quantity
		}
	}
	return n
}
