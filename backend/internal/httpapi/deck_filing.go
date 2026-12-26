package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// Filing a deck under collections (PWS-140 D3/D3a, §C2/§C4). A save names the cubes
// it wants; the rules below run before anything is written, so a rejected save
// leaves the deck exactly as it was.

// filingError is a structured error (PWS-140 §C3): a message plus a machine code
// and details the deck form renders.
type filingError struct {
	status  int
	code    string
	msg     string
	details any
}

func (e filingError) Error() string { return e.msg }

// writeFilingErr writes a filingError in the §C3 shape, and anything else as
// writeAPIErr would.
func writeFilingErr(w http.ResponseWriter, err error) {
	var fe filingError
	if errors.As(err, &fe) {
		writeJSON(w, fe.status, map[string]any{"error": fe.msg, "code": fe.code, "details": fe.details})
		return
	}
	writeAPIErr(w, err)
}

// collectionIDs reads a save's collections: collection_ids when sent, else the
// deprecated cube_id alias. nil means the request named none.
func collectionIDs(ids *[]string, cubeID string) *[]string {
	if ids != nil {
		return ids
	}
	if strings.TrimSpace(cubeID) == "" {
		return nil
	}
	return &[]string{cubeID}
}

// loadCollections parses and loads the requested cubes in request order, dropping
// repeats. A cube the caller can't read is a 404, like every unreadable object.
func (s *Server) loadCollections(ctx context.Context, raw []string) ([]*domain.Cube, error) {
	seen := map[uuid.UUID]bool{}
	var out []*domain.Cube
	for _, v := range raw {
		id, err := uuid.Parse(strings.TrimSpace(v))
		if err != nil {
			return nil, apiError{http.StatusBadRequest, "invalid cube id"}
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		readable, err := s.cubeReadable(ctx, id)
		if err != nil {
			return nil, apiError{http.StatusInternalServerError, "could not check cube access"}
		}
		if !readable {
			return nil, apiError{http.StatusNotFound, "cube not found"}
		}
		c, err := s.store.GetCube(ctx, id)
		if err != nil {
			return nil, apiError{statusForStoreErr(err), "cube not found"}
		}
		out = append(out, c)
	}
	return out, nil
}

// deckCubes loads every cube a deck is filed under, oldest first, whoever is asking.
func (s *Server) deckCubes(ctx context.Context, d *domain.Decklist) ([]*domain.Cube, error) {
	cols, err := s.store.DeckCollections(ctx, []uuid.UUID{d.ID}, nil, true)
	if err != nil {
		return nil, err
	}
	out := make([]*domain.Cube, 0, len(cols[d.ID]))
	for _, col := range cols[d.ID] {
		c, err := s.store.GetCube(ctx, col.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// requireOwnerMembership enforces that the deck's owner is a member of each cube it
// is being filed under. Admins bypass. A cube owner is enrolled as a member when the
// cube is created, so this also covers them.
func (s *Server) requireOwnerMembership(ctx context.Context, owner uuid.UUID, cubes []*domain.Cube) error {
	if appctx.From(ctx).IsAdmin() {
		return nil
	}
	for _, c := range cubes {
		member, err := s.store.IsCubeMember(ctx, c.ID, owner)
		if err != nil {
			return apiError{http.StatusInternalServerError, "could not check membership"}
		}
		if !member {
			return filingError{http.StatusForbidden, "not_member",
				"the deck's owner is not a member of " + c.Name,
				map[string]any{"cube_id": c.ID}}
		}
	}
	return nil
}

// privacyConflict refuses to file a public deck under a private cube (I1): its
// members' private space would show on a page anyone can open. Every conflicting
// cube is listed, so the user can fix them all at once.
func privacyConflict(isPublic bool, cubes []*domain.Cube) error {
	if !isPublic {
		return nil
	}
	var conflicts []map[string]any
	for _, c := range cubes {
		if !c.IsPublic {
			conflicts = append(conflicts, map[string]any{
				"kind": "private_collection", "cube_id": c.ID, "cube_name": c.Name,
			})
		}
	}
	if len(conflicts) == 0 {
		return nil
	}
	return filingError{http.StatusConflict, "privacy_conflict",
		"a public deck can't be filed under a private collection; make the deck private first",
		map[string]any{"conflicts": conflicts}}
}

// checkPools runs the pool subset check (§C4) against each cube in turn and reports
// every violation of the first cube that fails.
func (s *Server) checkPools(ctx context.Context, cubes []*domain.Cube, cards []domain.DecklistCard) error {
	for _, c := range cubes {
		violations, err := s.store.CheckPoolSubset(ctx, c.ID, cards)
		if err != nil {
			return apiError{http.StatusInternalServerError, "could not check the cube's pool"}
		}
		if len(violations) > 0 {
			return filingError{http.StatusUnprocessableEntity, "not_in_pool",
				"the deck uses cards outside " + c.Name + "'s pool",
				map[string]any{"cube_id": c.ID, "cube_name": c.Name, "cards": violations}}
		}
	}
	return nil
}

// poolCube is the cube whose pool a list resolves against: the first chosen, or
// uuid.Nil (Scryfall only) for a standalone deck.
func poolCube(cubes []*domain.Cube) uuid.UUID {
	if len(cubes) == 0 {
		return uuid.Nil
	}
	return cubes[0].ID
}

// withCubeTags replaces a deck's cube tags with the given cubes', keeping every
// other tag (an event, say) as it was.
func withCubeTags(tags []string, cubes []*domain.Cube) []string {
	out := []string{}
	for _, t := range tags {
		if !strings.HasPrefix(t, cubeTagPrefix) {
			out = append(out, t)
		}
	}
	for _, c := range cubes {
		out = append(out, c.DeckTag)
	}
	return out
}

// cubeTagPrefix starts every cube's deck_tag (migration 0002: 'cube:' || id).
const cubeTagPrefix = "cube:"

// cubeDiff splits two cube sets into those only in next (added) and only in prev
// (removed).
func cubeDiff(prev, next []*domain.Cube) (added, removed []*domain.Cube) {
	in := func(set []*domain.Cube, id uuid.UUID) bool {
		for _, c := range set {
			if c.ID == id {
				return true
			}
		}
		return false
	}
	for _, c := range next {
		if !in(prev, c.ID) {
			added = append(added, c)
		}
	}
	for _, c := range prev {
		if !in(next, c.ID) {
			removed = append(removed, c)
		}
	}
	return added, removed
}

// enqueueRecomputes refreshes the analytics of every cube a change touched.
func (s *Server) enqueueRecomputes(r *http.Request, cubes []*domain.Cube, trigger string) {
	seen := map[uuid.UUID]bool{}
	for _, c := range cubes {
		if !seen[c.ID] {
			seen[c.ID] = true
			s.enqueueRecompute(r, c.ID, trigger)
		}
	}
}
