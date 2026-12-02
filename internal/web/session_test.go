package web

import (
	"testing"
	"time"
)

func TestSessionStoreCreateAndGet(t *testing.T) {
	store := newSessionStore()
	store.now = func() time.Time {
		return time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	}

	session := store.Create(12 * time.Hour)
	if len(session.Token) < 32 || len(session.CSRF) < 32 {
		t.Fatalf("tokens are too short: token=%d csrf=%d", len(session.Token), len(session.CSRF))
	}
	if session.Token == session.CSRF {
		t.Fatal("session and CSRF tokens are identical")
	}

	got, ok := store.Get(session.Token)
	if !ok {
		t.Fatal("session was not found")
	}
	if got.CSRF != session.CSRF {
		t.Fatal("CSRF token changed")
	}
}

func TestSessionStoreExpires(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store := newSessionStore()
	store.now = func() time.Time { return now }

	session := store.Create(time.Hour)
	now = now.Add(2 * time.Hour)

	if _, ok := store.Get(session.Token); ok {
		t.Fatal("expired session was accepted")
	}
	if _, ok := store.Get(session.Token); ok {
		t.Fatal("expired session was not removed")
	}
}

func TestSessionStoreDeleteAndCleanup(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	store := newSessionStore()
	store.now = func() time.Time { return now }

	first := store.Create(time.Hour)
	second := store.Create(time.Hour)
	store.Delete(first.Token)
	if _, ok := store.Get(first.Token); ok {
		t.Fatal("deleted session was accepted")
	}

	now = now.Add(2 * time.Hour)
	store.Cleanup()
	if _, ok := store.Get(second.Token); ok {
		t.Fatal("expired session survived cleanup")
	}
}

func TestSessionStoreClear(t *testing.T) {
	store := newSessionStore()
	first := store.Create(time.Hour)
	second := store.Create(time.Hour)
	store.Clear()

	if _, ok := store.Get(first.Token); ok {
		t.Fatal("first session survived Clear")
	}
	if _, ok := store.Get(second.Token); ok {
		t.Fatal("second session survived Clear")
	}
}

func TestSessionTokensAreUnique(t *testing.T) {
	store := newSessionStore()
	seen := make(map[string]bool)
	for i := 0; i < 20; i++ {
		session := store.Create(time.Hour)
		if seen[session.Token] {
			t.Fatal("duplicate session token")
		}
		seen[session.Token] = true
	}
}
