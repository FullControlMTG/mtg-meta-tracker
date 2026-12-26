package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

func (f *readFixture) notify(user, title string) *store.Notification {
	f.t.Helper()
	n := &store.Notification{UserID: f.user(user), Kind: store.NotificationSystem, Title: title}
	if err := f.st.CreateNotification(context.Background(), n); err != nil {
		f.t.Fatal(err)
	}
	if err := f.pool.QueryRow(context.Background(),
		`SELECT id FROM notifications WHERE user_id=$1 AND title=$2`, n.UserID, title).Scan(&n.ID); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *readFixture) unread(viewer string) (invites, notifications int) {
	f.t.Helper()
	w := f.do(http.MethodGet, viewer, "/api/me/inbox/unread", "")
	var body struct{ Invites, Notifications int }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		f.t.Fatalf("unread: %d %s", w.Code, w.Body)
	}
	return body.Invites, body.Notifications
}

func TestNotificationsInbox(t *testing.T) {
	f := newReadFixture(t)
	first := f.notify("deckuser", "first")
	// created_at orders the list; give the second a later one than the first.
	f.exec(`UPDATE notifications SET created_at = now() - interval '1 minute' WHERE id=$1`, first.ID)
	second := f.notify("deckuser", "second")
	theirs := f.notify("member", "not yours")
	if _, err := f.st.CreateInvite(context.Background(), f.pubCube.ID, f.user("deckuser"), f.user("cubeowner")); err != nil {
		t.Fatal(err)
	}

	w := f.do(http.MethodGet, "deckuser", "/api/me/notifications", "")
	var list []map[string]any
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	if len(list) != 2 || list[0]["title"] != "second" || list[1]["title"] != "first" {
		t.Fatalf("list: %s", w.Body)
	}
	for _, key := range []string{"id", "kind", "title", "body", "link", "payload", "read_at", "created_at"} {
		if _, ok := list[0][key]; !ok {
			t.Errorf("notification lacks %q: %v", key, list[0])
		}
	}
	if _, ok := list[0]["user_id"]; ok {
		t.Error("notification leaks user_id")
	}
	if w := f.do(http.MethodGet, "deckuser", "/api/me/notifications?limit=1", ""); json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 1 {
		t.Errorf("limit=1: %s", w.Body)
	}
	for _, bad := range []string{"0", "201", "x"} {
		if w := f.do(http.MethodGet, "deckuser", "/api/me/notifications?limit="+bad, ""); w.Code != http.StatusBadRequest {
			t.Errorf("limit=%s: %d, want 400", bad, w.Code)
		}
	}

	if inv, n := f.unread("deckuser"); inv != 1 || n != 2 {
		t.Errorf("unread: invites %d notifications %d, want 1 and 2", inv, n)
	}

	// Someone else's notification is a 404, and stays unread.
	if w := f.do(http.MethodPost, "deckuser", "/api/me/notifications/"+theirs.ID.String()+"/read", ""); w.Code != http.StatusNotFound {
		t.Errorf("reading another's: %d, want 404", w.Code)
	}
	if _, n := f.unread("member"); n != 1 {
		t.Errorf("member's unread: %d, want 1", n)
	}

	if w := f.do(http.MethodPost, "deckuser", "/api/me/notifications/"+second.ID.String()+"/read", ""); w.Code != http.StatusNoContent {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	var readAt time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT read_at FROM notifications WHERE id=$1`, second.ID).Scan(&readAt); err != nil {
		t.Fatal(err)
	}
	// Re-reading is harmless and keeps the first read time.
	if w := f.do(http.MethodPost, "deckuser", "/api/me/notifications/"+second.ID.String()+"/read", ""); w.Code != http.StatusNoContent {
		t.Errorf("re-read: %d", w.Code)
	}
	if n := f.count(`SELECT count(*) FROM notifications WHERE id=$1 AND read_at=$2`, second.ID, readAt); n != 1 {
		t.Error("re-read moved read_at")
	}
	if _, n := f.unread("deckuser"); n != 1 {
		t.Errorf("unread after one read: %d, want 1", n)
	}

	if w := f.do(http.MethodPost, "deckuser", "/api/me/notifications/read-all", ""); w.Code != http.StatusNoContent {
		t.Fatalf("read-all: %d", w.Code)
	}
	if _, n := f.unread("deckuser"); n != 0 {
		t.Errorf("unread after read-all: %d, want 0", n)
	}
	if _, n := f.unread("member"); n != 1 {
		t.Error("read-all reached another user's inbox")
	}

	// An empty inbox is a list, not null.
	if w := f.do(http.MethodGet, "outsider", "/api/me/notifications", ""); w.Body.String() != "[]\n" {
		t.Errorf("empty inbox: %q", w.Body)
	}
	for _, path := range []string{"/api/me/notifications", "/api/me/inbox/unread"} {
		if w := f.do(http.MethodGet, "", path, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("%s signed out: %d, want 401", path, w.Code)
		}
	}
}
