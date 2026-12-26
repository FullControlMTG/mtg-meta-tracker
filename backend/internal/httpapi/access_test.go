package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

type fakeMembers struct {
	members, owners map[uuid.UUID]bool
	public          bool
	missing         bool // the cube doesn't exist
	err             error
	// deckReadable answers DeckReadable; the rule itself is store.DeckReadable's and
	// is tested against a database in store/access_db_test.go. gotCaller records
	// what the helper passed, so the anonymous case can be checked.
	deckReadable bool
	gotCaller    **uuid.UUID
}

func (f fakeMembers) IsCubeMember(_ context.Context, _, userID uuid.UUID) (bool, error) {
	return f.members[userID], f.err
}

func (f fakeMembers) IsCubeOwner(_ context.Context, _, userID uuid.UUID) (bool, error) {
	return f.owners[userID], f.err
}

func (f fakeMembers) IsCubePublic(context.Context, uuid.UUID) (bool, error) {
	return f.public, f.err
}

func (f fakeMembers) CubeExists(context.Context, uuid.UUID) (bool, error) {
	return !f.missing, f.err
}

func (f fakeMembers) DeckReadable(_ context.Context, _ *domain.Decklist, callerID *uuid.UUID, _ bool) (bool, error) {
	if f.gotCaller != nil {
		*f.gotCaller = callerID
	}
	return f.deckReadable, f.err
}

var (
	ownerID    = uuid.New()
	memberID   = uuid.New()
	outsiderID = uuid.New()
	adminID    = uuid.New()
)

func accessServer(err error) *Server {
	return &Server{members: testMembers(err)}
}

func testMembers(err error) fakeMembers {
	return fakeMembers{
		members: map[uuid.UUID]bool{ownerID: true, memberID: true},
		owners:  map[uuid.UUID]bool{ownerID: true},
		err:     err,
	}
}

func anonymous(target string) *http.Request {
	return httptest.NewRequest(http.MethodGet, target, nil)
}

func asCaller(id uuid.UUID, role appctx.Role, target string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	return r.WithContext(appctx.With(r.Context(),
		appctx.Caller{Kind: appctx.Authenticated, UserID: id, Role: role}))
}

// The cube row of §C2: public, or admin, or member. Anyone else gets 404, not 403 —
// they aren't told the cube exists.
func TestRequireCubeAccess(t *testing.T) {
	cases := []struct {
		name   string
		public bool
		req    *http.Request
		ok     bool
	}{
		{"private, anonymous", false, anonymous("/"), false},
		{"private, non-member", false, asCaller(outsiderID, appctx.RoleUser, "/"), false},
		{"private, member", false, asCaller(memberID, appctx.RoleUser, "/"), true},
		{"private, owner", false, asCaller(ownerID, appctx.RoleUser, "/"), true},
		{"private, admin non-member", false, asCaller(adminID, appctx.RoleAdmin, "/"), true},
		{"public, anonymous", true, anonymous("/"), true},
		{"public, non-member", true, asCaller(outsiderID, appctx.RoleUser, "/"), true},
		{"public, member", true, asCaller(memberID, appctx.RoleUser, "/"), true},
		{"public, owner", true, asCaller(ownerID, appctx.RoleUser, "/"), true},
		{"public, admin", true, asCaller(adminID, appctx.RoleAdmin, "/"), true},
	}
	for _, tc := range cases {
		m := testMembers(nil)
		m.public = tc.public
		w := httptest.NewRecorder()
		ok := (&Server{members: m}).requireCubeAccess(w, tc.req, uuid.New())
		want := http.StatusOK
		if !tc.ok {
			want = http.StatusNotFound
		}
		if ok != tc.ok || w.Code != want {
			t.Errorf("%s: ok=%v status=%d, want ok=%v status=%d", tc.name, ok, w.Code, tc.ok, want)
		}
	}
}

// An admin reads any cube that exists, but a made-up ID is still a 404 for them —
// as it is for everyone else — rather than an empty 200.
func TestRequireCubeAccessUnknownCube(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  *http.Request
	}{
		{"anonymous", anonymous("/")},
		{"user", asCaller(outsiderID, appctx.RoleUser, "/")},
		{"admin", asCaller(adminID, appctx.RoleAdmin, "/")},
	} {
		m := testMembers(nil)
		m.missing = true
		w := httptest.NewRecorder()
		if ok := (&Server{members: m}).requireCubeAccess(w, tc.req, uuid.New()); ok ||
			w.Code != http.StatusNotFound {
			t.Errorf("%s: ok=%v status=%d, want 404", tc.name, ok, w.Code)
		}
	}
}

// Membership-only actions stay closed to non-members even on a public cube.
func TestRequireCubeMember(t *testing.T) {
	cases := []struct {
		name string
		req  *http.Request
		ok   bool
	}{
		{"anonymous", anonymous("/"), false},
		{"non-member", asCaller(outsiderID, appctx.RoleUser, "/"), false},
		{"member", asCaller(memberID, appctx.RoleUser, "/"), true},
		{"owner", asCaller(ownerID, appctx.RoleUser, "/"), true},
		{"admin non-member", asCaller(adminID, appctx.RoleAdmin, "/"), true},
	}
	for _, tc := range cases {
		m := testMembers(nil)
		m.public = true
		w := httptest.NewRecorder()
		ok := (&Server{members: m}).requireCubeMember(w, tc.req, uuid.New())
		want := http.StatusOK
		if !tc.ok {
			want = http.StatusNotFound
		}
		if ok != tc.ok || w.Code != want {
			t.Errorf("%s: ok=%v status=%d, want ok=%v status=%d", tc.name, ok, w.Code, tc.ok, want)
		}
	}
}

func TestRequireCubeOwner(t *testing.T) {
	cases := []struct {
		name   string
		caller uuid.UUID
		role   appctx.Role
		ok     bool
		status int
	}{
		{"owner", ownerID, appctx.RoleUser, true, http.StatusOK},
		{"member", memberID, appctx.RoleUser, false, http.StatusForbidden},
		{"outsider", outsiderID, appctx.RoleUser, false, http.StatusNotFound},
		{"admin non-member", adminID, appctx.RoleAdmin, true, http.StatusOK},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		ok := accessServer(nil).requireCubeOwner(w, asCaller(tc.caller, tc.role, "/"), uuid.New())
		if ok != tc.ok || w.Code != tc.status {
			t.Errorf("%s: ok=%v status=%d, want ok=%v status=%d", tc.name, ok, w.Code, tc.ok, tc.status)
		}
	}
}

// A store error must deny with a 500, never fall through to allowing the request.
func TestAccessHelpersDenyOnStoreError(t *testing.T) {
	s := accessServer(errors.New("db down"))
	for name, check := range map[string]func(http.ResponseWriter, *http.Request, uuid.UUID) bool{
		"access": s.requireCubeAccess,
		"owner":  s.requireCubeOwner,
		"member": s.requireCubeMember,
		"deck": func(w http.ResponseWriter, r *http.Request, _ uuid.UUID) bool {
			return s.requireDeckAccess(w, r, &domain.Decklist{ID: uuid.New()})
		},
	} {
		reqs := []*http.Request{asCaller(ownerID, appctx.RoleUser, "/")}
		if name != "member" { // an anonymous caller is refused before any lookup
			reqs = append(reqs, anonymous("/"))
		}
		for _, r := range reqs {
			w := httptest.NewRecorder()
			if check(w, r, uuid.New()) || w.Code != http.StatusInternalServerError {
				t.Errorf("%s: status %d, want a 500 denial", name, w.Code)
			}
		}
	}
}

// Anonymous callers carry the zero user ID, which must not be asked about as if it
// were a user: a private cube is closed to them without a membership lookup.
func TestRequireCubeAccessRejectsPublicCaller(t *testing.T) {
	m := testMembers(nil)
	m.members[uuid.Nil] = true // would let the zero ID in, if it were ever checked
	w := httptest.NewRecorder()
	if (&Server{members: m}).requireCubeAccess(w, anonymous("/"), uuid.New()) || w.Code != http.StatusNotFound {
		t.Fatalf("public caller let into a private cube (status %d)", w.Code)
	}
}

func TestCubeParamAccess(t *testing.T) {
	cube := uuid.New()
	w := httptest.NewRecorder()
	id, ok := accessServer(nil).cubeParamAccess(w, asCaller(memberID, appctx.RoleUser, "/?cube="+cube.String()))
	if !ok || id != cube {
		t.Fatalf("member: id=%v ok=%v", id, ok)
	}

	w = httptest.NewRecorder()
	if _, ok := accessServer(nil).cubeParamAccess(w, asCaller(memberID, appctx.RoleUser, "/?cube=nope")); ok || w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: ok=%v status=%d, want 400", ok, w.Code)
	}

	w = httptest.NewRecorder()
	if _, ok := accessServer(nil).cubeParamAccess(w, asCaller(outsiderID, appctx.RoleUser, "/?cube="+cube.String())); ok || w.Code != http.StatusNotFound {
		t.Fatalf("outsider: ok=%v status=%d, want 404", ok, w.Code)
	}
}

// requireDeckAccess defers the rule to the store and turns a denial into the same 404
// as a missing deck. An anonymous caller is passed as a nil user, never the zero ID.
func TestRequireDeckAccess(t *testing.T) {
	cases := []struct {
		name     string
		readable bool
		req      *http.Request
		wantNil  bool
	}{
		{"readable, signed in", true, asCaller(memberID, appctx.RoleUser, "/"), false},
		{"unreadable, signed in", false, asCaller(outsiderID, appctx.RoleUser, "/"), false},
		{"readable, anonymous", true, anonymous("/"), true},
		{"unreadable, anonymous", false, anonymous("/"), true},
	}
	for _, tc := range cases {
		var got *uuid.UUID
		m := testMembers(nil)
		m.deckReadable = tc.readable
		m.gotCaller = &got
		w := httptest.NewRecorder()
		ok := (&Server{members: m}).requireDeckAccess(w, tc.req, &domain.Decklist{ID: uuid.New()})
		want := http.StatusOK
		if !tc.readable {
			want = http.StatusNotFound
		}
		if ok != tc.readable || w.Code != want {
			t.Errorf("%s: ok=%v status=%d, want ok=%v status=%d", tc.name, ok, w.Code, tc.readable, want)
		}
		if (got == nil) != tc.wantNil {
			t.Errorf("%s: caller passed as %v", tc.name, got)
		}
	}
}
