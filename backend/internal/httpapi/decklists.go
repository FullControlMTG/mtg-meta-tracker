package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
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
	refs, err := s.store.GetDecklistCardRefs(r.Context(), d.ID)
	if err != nil {
		refs = []store.CardRef{} // best-effort, like the combos: the refs render unresolved
	}
	view := map[string]any{
		"decklist":      d,
		"color_string":  domain.ColorIdentity(d.ColorIdentity).String(),
		"splash_string": domain.ColorIdentity(d.SplashColors).String(),
		"cards":         cards,
		"combos":        combos,
		"card_refs":     refs,
		"collections":   s.deckCollections(r, []uuid.UUID{d.ID})[d.ID],
		// The picks by name, so the edit form can show them without a card lookup.
		"featured_cards": featuredCards(d.FeaturedCardIDs, cards),
		// The same cover the listings show, so a share preview can draw the deck's
		// art from the one detail read it already makes.
		"cover_card_ids": s.deckCovers(r, []uuid.UUID{d.ID})[d.ID],
	}
	if u, err := s.store.GetUserByID(r.Context(), d.UserID); err == nil {
		view["user"] = u.Public()
	}
	putEngagement(view, s.deckEngagement(r, []uuid.UUID{d.ID})[d.ID])
	return view
}

// resolveOwner interprets the owner sent with a deck save. Empty keeps `current`.
// Assigning the deck to someone else is a site admin's, or the owner or a cube admin
// of one of the cubes the deck is being filed under assigning to a member of that
// cube — the picker only ever offers members, and this is the server-side guarantee
// behind it. That the new owner is a member of every cube is requireOwnerMembership's
// to check.
func (s *Server) resolveOwner(r *http.Request, cubes []*domain.Cube, requested string, current uuid.UUID) (uuid.UUID, error) {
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
	ctx := r.Context()
	caller := appctx.From(ctx)
	if caller.IsAdmin() {
		if _, err := s.store.GetUserByID(ctx, id); err != nil {
			return uuid.Nil, apiError{http.StatusBadRequest, "unknown user"}
		}
		return id, nil
	}
	administersOne := false
	for _, c := range cubes {
		admin, err := s.store.IsCubeAdmin(ctx, c.ID, caller.UserID)
		if err != nil {
			return uuid.Nil, apiError{http.StatusInternalServerError, "could not check cube role"}
		}
		if !admin {
			continue
		}
		administersOne = true
		member, err := s.store.IsCubeMember(ctx, c.ID, id)
		if err != nil {
			return uuid.Nil, apiError{http.StatusInternalServerError, "could not check membership"}
		}
		if member {
			return id, nil
		}
	}
	if !administersOne {
		return uuid.Nil, apiError{http.StatusForbidden, "only an admin or an owner or admin of one of the deck's cubes may set the deck owner"}
	}
	return uuid.Nil, apiError{http.StatusBadRequest, "user is not a member of a cube you own that the deck is filed under"}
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

// withUnresolvedRefs reports the [[Card Name]] references a save could not match, so
// the form can say which names will render unresolved. Unlike withUnresolved it is
// omitted when empty: most decks have no references at all.
func withUnresolvedRefs(view map[string]any, unresolved []string) map[string]any {
	if len(unresolved) > 0 {
		view["unresolved_refs"] = unresolved
	}
	return view
}

// deckCardRefs parses the references in a deck's description and primer as it is
// about to be saved, and resolves them against poolCube's pool, then Scryfall.
func (s *Server) deckCardRefs(ctx context.Context, poolCube uuid.UUID, d *domain.Decklist) ([]store.CardRef, []string) {
	var texts []string
	for _, t := range []*string{d.Description, d.Primer} {
		if t != nil {
			texts = append(texts, *t)
		}
	}
	return s.resolver.ResolveCardRefs(ctx, poolCube, decklist.ParseCardRefs(texts...))
}

// handleListDecklists lists the decks the caller may read in a cube, by a user, or
// both. With only ?user= it is that user's decks — standalone ones included — as the
// deck read rule shows them to this caller; ?cube= is access-gated as ever.
func (s *Server) handleListDecklists(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	callerID, isAdmin := callerScope(appctx.From(r.Context()))
	f := store.DecklistFilter{ReadableBy: &store.DeckViewer{ID: callerID, IsAdmin: isAdmin}}
	if v := q.Get("user"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid user id")
			return
		}
		f.UserID = &id
	}
	if q.Get("cube") != "" || f.UserID == nil {
		cubeID, ok := s.cubeParamAccess(w, r)
		if !ok {
			return
		}
		f.CubeID = &cubeID
	}
	switch v := q.Get("sort"); v {
	case "", store.SortCreated, store.SortUpdated, store.SortPlayed:
		f.Sort = v
	default:
		writeErr(w, http.StatusBadRequest, "sort must be created, updated or played")
		return
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			writeErr(w, http.StatusBadRequest, "limit must be 1-200")
			return
		}
		f.Limit = n
	}
	// The read rule runs in the query, so a public cube's private decks stay
	// unlisted to those who can't open them, and a limit counts only listed decks.
	decks, err := s.store.ListDecklists(r.Context(), f)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list decklists")
		return
	}
	out := s.deckListItems(r, decks)
	// A listing of one cube names that cube on every row, even when a deck is also
	// filed under an older one.
	if f.CubeID != nil {
		if c, err := s.store.GetCube(r.Context(), *f.CubeID); err == nil {
			for _, item := range out {
				item["cube_name"] = c.Name
			}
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
		// The cubes to file the deck under, first one first; none makes it standalone.
		CollectionIDs *[]string `json:"collection_ids"`
		// Deprecated: collection_ids [cube_id]. Ignored when collection_ids is sent.
		CubeID string `json:"cube_id"`
		// Defaults to public (PWS-140 D2).
		IsPublic *bool `json:"is_public"`
		// One of domain.Formats, any case and padding; defaults to "limited".
		Format *string `json:"format"`
		// Owner. Empty means the caller; see resolveOwner for who may name someone else.
		UserID      string `json:"user_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		// Markdown, up to domain.DeckPrimerMaxLen; blank means none.
		Primer      string `json:"primer"`
		Archetype   string `json:"archetype"`
		SourceURL   string `json:"source_url"`
		DecklistRaw string `json:"decklist_raw"`
		Status      string `json:"status"`
		// The day the deck was played, "2006-01-02". Omitted, "" or null means none.
		PlayedAt string `json:"played_at"`
		// Optional record, if the deck was already played before listing.
		GamesPlayed *int    `json:"games_played"`
		Wins        int     `json:"wins"`
		Losses      int     `json:"losses"`
		EventName   *string `json:"event_name"`
		// Up to three main-board cards for the deck's tile art, in pick order.
		FeaturedCardNames []string `json:"featured_card_names"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	var cubes []*domain.Cube
	if ids := collectionIDs(req.CollectionIDs, req.CubeID); ids != nil {
		var err error
		if cubes, err = s.loadCollections(r.Context(), *ids); err != nil {
			writeAPIErr(w, err)
			return
		}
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
	description, err := deckText("description", req.Description, domain.DeckDescriptionMaxLen)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	primer, err := deckText("primer", req.Primer, domain.DeckPrimerMaxLen)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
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
	if req.Archetype != "" && !validArchetype(req.Archetype) {
		writeErr(w, http.StatusBadRequest, "invalid archetype")
		return
	}
	playedAt, err := parsePlayedAt(req.PlayedAt)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	format := domain.FormatLimited
	if req.Format != nil {
		var ok bool
		if format, ok = parseFormat(*req.Format); !ok {
			writeErr(w, http.StatusBadRequest, domain.FormatError())
			return
		}
	}
	isPublic := req.IsPublic == nil || *req.IsPublic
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

	caller := appctx.From(r.Context())
	ownerID, err := s.resolveOwner(r, cubes, req.UserID, caller.UserID)
	if err != nil {
		writeAPIErr(w, err)
		return
	}
	if err := s.requireOwnerMembership(r.Context(), ownerID, cubes); err != nil {
		writeFilingErr(w, err)
		return
	}
	if err := privacyConflict(isPublic, cubes); err != nil {
		writeFilingErr(w, err)
		return
	}
	resolved, err := s.resolver.Resolve(r.Context(), poolCube(cubes), decklist.ParseList(req.DecklistRaw))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "could not resolve cards: "+err.Error())
		return
	}
	if err := s.checkPools(r.Context(), cubes, resolved.Cards); err != nil {
		writeFilingErr(w, err)
		return
	}
	featured, err := s.featuredIDs(r.Context(), req.FeaturedCardNames, resolved.Cards)
	if err != nil {
		writeAPIErr(w, err)
		return
	}

	d := &domain.Decklist{
		Tags:            withCubeTags(nil, cubes),
		Format:          &format,
		UserID:          ownerID,
		Name:            req.Name,
		ColorIdentity:   resolved.ColorIdentity,
		SplashColors:    resolved.SplashColors,
		DecklistRaw:     req.DecklistRaw,
		CardCount:       countMain(resolved.Cards),
		Status:          status,
		IsPublic:        isPublic,
		PlayedAt:        playedAt,
		FeaturedCardIDs: featured,
		Description:     description,
		Primer:          primer,
	}
	if req.Archetype != "" {
		d.Archetype = &req.Archetype
	}
	if req.SourceURL != "" {
		d.SourceURL = &req.SourceURL
	}
	// Last, once nothing else can reject the save: it may go out to Scryfall.
	refs, unresolvedRefs := s.deckCardRefs(r.Context(), poolCube(cubes), d)
	if err := s.store.CreateDecklist(r.Context(), d, resolved.Cards, refs); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create decklist")
		return
	}
	if hasRecord {
		if err := s.store.UpdateDecklistRecord(r.Context(), d.ID, rec); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not save record")
			return
		}
	}
	// Reread for the derived cube_id and the record.
	if fresh, err := s.store.GetDecklist(r.Context(), d.ID); err == nil {
		d = fresh
	}
	s.enqueueRecomputes(r, cubes, "deck_created")
	writeJSON(w, http.StatusCreated,
		withUnresolvedRefs(withUnresolved(s.decklistView(r, d), resolved.Unresolved), unresolvedRefs))
}

func (s *Server) handlePatchDecklist(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	ctx := r.Context()
	d, err := s.store.GetDecklist(ctx, id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	if !appctx.From(ctx).CanMutateOwned(d.UserID) {
		writeErr(w, http.StatusForbidden, "not allowed")
		return
	}
	var req struct {
		// The cubes the deck is filed under, first one first: a full replacement of its
		// cube tags. Absent leaves them alone; [] makes the deck standalone.
		CollectionIDs *[]string `json:"collection_ids"`
		// Reassigns the deck; see resolveOwner.
		UserID *string `json:"user_id"`
		Name   *string `json:"name"`
		// Absent leaves the text alone, even a description stored over today's limit;
		// "" (or blank) clears it.
		Description *string `json:"description"`
		Primer      *string `json:"primer"`
		Archetype   *string `json:"archetype"`
		SourceURL   *string `json:"source_url"`
		DecklistRaw *string `json:"decklist_raw"`
		Status      *string `json:"status"`
		// One of domain.Formats. Absent leaves the format alone, even an off-list one
		// stored before the list existed.
		Format *string `json:"format"`
		// "2006-01-02". Absent leaves the date alone; it can be changed, never cleared.
		PlayedAt *string `json:"played_at"`
		// Replaces the picks, in order. Absent keeps them (less any a list edit
		// removes); [] clears them.
		FeaturedCardNames *[]string `json:"featured_card_names"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}

	current, err := s.deckCubes(ctx, d)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not load the deck's collections")
		return
	}
	next := current
	if req.CollectionIDs != nil {
		requested, err := s.loadCollections(ctx, *req.CollectionIDs)
		if err != nil {
			writeAPIErr(w, err)
			return
		}
		// A cube the caller can't read is one the form never showed them — the deck
		// owner left it, say — so the replacement can't name it, and it stays filed
		// rather than being dropped by an edit that never mentioned it. Membership
		// changes never untag a deck (PWS-140 I3).
		next = requested
		for _, c := range current {
			ok, err := s.cubeReadable(ctx, c.ID)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "could not check cube access")
				return
			}
			if !ok {
				next = append(next, c)
			}
		}
	}
	added, removed := cubeDiff(current, next)

	prevOwner := d.UserID
	if req.UserID != nil {
		owner, err := s.resolveOwner(r, next, *req.UserID, d.UserID)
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
		if d.Description, err = deckText("description", *req.Description, domain.DeckDescriptionMaxLen); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.Primer != nil {
		if d.Primer, err = deckText("primer", *req.Primer, domain.DeckPrimerMaxLen); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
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
	if req.Format != nil {
		format, ok := parseFormat(*req.Format)
		if !ok {
			writeErr(w, http.StatusBadRequest, domain.FormatError())
			return
		}
		d.Format = &format
	}
	if req.PlayedAt != nil {
		// Absent or null leaves the date as it is; "" is a cleared date input and
		// clears it.
		played, err := parsePlayedAt(*req.PlayedAt)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		d.PlayedAt = played
	}
	listChanged := req.DecklistRaw != nil && *req.DecklistRaw != d.DecklistRaw
	if listChanged && strings.TrimSpace(*req.DecklistRaw) == "" {
		writeErr(w, http.StatusBadRequest, "decklist_raw cannot be empty")
		return
	}

	// A new owner must belong to every cube the deck stays in; otherwise only the
	// cubes being added are new to the owner.
	mustJoin := added
	if d.UserID != prevOwner {
		mustJoin = next
	}
	if err := s.requireOwnerMembership(ctx, d.UserID, mustJoin); err != nil {
		writeFilingErr(w, err)
		return
	}
	if err := privacyConflict(d.IsPublic, added); err != nil {
		writeFilingErr(w, err)
		return
	}

	// The pool check (§C4) runs for every cube when the list changed, and otherwise
	// only for the cubes being added: a deck already in a cube is grandfathered until
	// its list is edited.
	var cards []domain.DecklistCard
	var unresolved []string
	checkCubes := added
	if listChanged {
		resolved, err := s.resolver.Resolve(ctx, poolCube(next), decklist.ParseList(*req.DecklistRaw))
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
		checkCubes = next
	}
	if len(checkCubes) > 0 {
		checked := cards
		if checked == nil {
			if checked, err = s.store.GetDecklistCards(ctx, d.ID); err != nil {
				writeErr(w, http.StatusInternalServerError, "could not load the deck's cards")
				return
			}
		}
		if err := s.checkPools(ctx, checkCubes, checked); err != nil {
			writeFilingErr(w, err)
			return
		}
	}

	// Picks are checked against the list being saved: the new one if it changed.
	switch {
	case req.FeaturedCardNames != nil:
		current := cards
		if current == nil {
			if current, err = s.store.GetDecklistCards(ctx, d.ID); err != nil {
				writeErr(w, http.StatusInternalServerError, "could not load the deck's cards")
				return
			}
		}
		if d.FeaturedCardIDs, err = s.featuredIDs(ctx, *req.FeaturedCardNames, current); err != nil {
			writeAPIErr(w, err)
			return
		}
	case listChanged:
		d.FeaturedCardIDs = keepFeatured(d.FeaturedCardIDs, cards)
	}

	d.Tags = withCubeTags(d.Tags, next)
	// Setting either text re-resolves the references in both, as they now stand, and
	// replaces the stored ones; an edit that touches neither leaves them alone. A nil
	// refs is what tells UpdateDecklist the difference.
	var refs []store.CardRef
	var unresolvedRefs []string
	if req.Description != nil || req.Primer != nil {
		refs, unresolvedRefs = s.deckCardRefs(ctx, poolCube(next), d)
	}
	if err := s.store.UpdateDecklist(ctx, d, cards, refs); err != nil {
		writeErr(w, statusForStoreErr(err), "could not update decklist")
		return
	}
	// Every cube the deck is in, was in, or just joined: the kept ones too, since a
	// status or list change moves their numbers.
	s.enqueueRecomputes(r, append(append([]*domain.Cube{}, next...), removed...), "deck_updated")
	s.revalidateOwnerChange(r, prevOwner, d.UserID)
	if fresh, err := s.store.GetDecklist(ctx, d.ID); err == nil {
		d = fresh
	}
	writeJSON(w, http.StatusOK,
		withUnresolvedRefs(withUnresolved(s.decklistView(r, d), unresolved), unresolvedRefs))
}

// parseFormat normalises a submitted format and reports whether it is on the list.
func parseFormat(raw string) (string, bool) {
	f := domain.NormalizeFormat(raw)
	return f, domain.ValidFormat(f)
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
	if cubes, err := s.deckCubes(r.Context(), d); err == nil {
		s.enqueueRecomputes(r, cubes, "record_updated")
	}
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
	// Read before the delete: afterwards the deck carries no tags to find them by.
	cubes, _ := s.deckCubes(r.Context(), d)
	if err := s.store.DeleteDecklist(r.Context(), id); err != nil {
		writeErr(w, statusForStoreErr(err), "could not delete decklist")
		return
	}
	s.enqueueRecomputes(r, cubes, "deck_updated")
	// The recompute's own revalidation derives its paths from the cube's decklists,
	// which no longer include this one, so the deck's page and its owner's profile
	// (both ISR, revalidate = 3600) would keep serving the deleted deck for an hour.
	var paths []string
	for _, c := range cubes {
		paths = append(paths, "/cube/"+c.ID.String()+"/decks/"+id.String())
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
// cube's pool never leaks through it. Combos are /decklists/infer-combos's: they are
// stored, so they take the cube read rule.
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
	resolved, _, err := s.resolveList(r.Context(), poolCube, req.DecklistRaw)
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
	writeJSON(w, http.StatusOK, map[string]any{
		"color_identity": resolved.ColorIdentity,
		"color_string":   domain.ColorIdentity(resolved.ColorIdentity).String(),
		"splash_colors":  resolved.SplashColors,
		"splash_string":  domain.ColorIdentity(resolved.SplashColors).String(),
		"resolved":       resolvedNames,
		"unresolved":     resolved.Unresolved,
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
// preview.
func (s *Server) matchCombos(ctx context.Context, cubeID uuid.UUID, mainIDs []uuid.UUID) []store.ComboView {
	combos, err := s.store.MatchCombos(ctx, cubeID, mainIDs)
	if err != nil || combos == nil {
		return []store.ComboView{}
	}
	return combos
}

// today is the current calendar day in the playgroup's timezone (config.Timezone,
// America/Los_Angeles). The server itself runs in UTC, where the day turns over
// mid-afternoon locally — a date picker opened after 5pm would show tomorrow.
func (s *Server) today() time.Time {
	now := time.Now().In(s.cfg.Timezone)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// parsePlayedAt reads the date a deck was played. Empty means no date (nil): played_at
// is optional, set only for limited or collection decks.
//
// The wire format is a plain calendar day, "2006-01-02", which is what an <input
// type="date"> submits and what a DATE column stores; RFC3339 is accepted too, since
// that is how the field is *served* and a client may well hand back what it was given.
// The result is midnight UTC, so the calendar day survives the round trip whatever
// timezone anything downstream keeps.
func parsePlayedAt(v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	t, err := parseDay(v)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// parseDay reads a non-empty calendar day, "2006-01-02" or RFC3339, as midnight UTC.
func parseDay(v string) (time.Time, error) {
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("played_at must be a date (YYYY-MM-DD)")
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

// handleToday serves the playgroup's current date so a form's date picker opens on
// the playgroup's day rather than the browser's. Public: it is a clock, not data.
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

// deckText normalises a deck's free-text field (domain.NormalizeDeckText) and
// rejects it when the trimmed value is over maxLen code points.
func deckText(field, raw string, maxLen int) (*string, error) {
	t := domain.NormalizeDeckText(raw)
	if t != nil && domain.DeckTextLen(*t) > maxLen {
		return nil, fmt.Errorf("%s must be at most %d characters", field, maxLen)
	}
	return t, nil
}
