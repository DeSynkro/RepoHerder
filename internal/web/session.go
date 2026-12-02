package web

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

// session is the server-side state behind one login cookie. The cookie only
// carries Token; CSRF is rendered into authenticated forms.
type session struct {
	Token     string
	CSRF      string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]session
	now      func() time.Time
}

func newSessionStore() *sessionStore {
	return &sessionStore{
		sessions: make(map[string]session),
		now:      time.Now,
	}
}

func (s *sessionStore) Create(ttl time.Duration) session {
	now := s.now().UTC()
	created := session{
		Token:     randomToken(),
		CSRF:      randomToken(),
		CreatedAt: now,
		ExpiresAt: now.Add(ttl),
	}

	s.mu.Lock()
	s.sessions[created.Token] = created
	s.mu.Unlock()
	return created
}

func (s *sessionStore) Get(token string) (session, bool) {
	if token == "" {
		return session{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	found, ok := s.sessions[token]
	if !ok {
		return session{}, false
	}
	if !s.now().Before(found.ExpiresAt) {
		delete(s.sessions, token)
		return session{}, false
	}
	return found, true
}

func (s *sessionStore) Delete(token string) {
	if token == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

// Clear signs out every session. Used after a password change.
func (s *sessionStore) Clear() {
	s.mu.Lock()
	s.sessions = make(map[string]session)
	s.mu.Unlock()
}

func (s *sessionStore) Cleanup() {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, found := range s.sessions {
		if !now.Before(found.ExpiresAt) {
			delete(s.sessions, token)
		}
	}
}

func randomToken() string {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		// A system without working entropy cannot safely run an
		// authentication service. Stopping is safer than issuing a weak token.
		panic("repoherder: crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(raw[:])
}
