package web

import (
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/desynkro/repoherder/internal/config"
	"github.com/desynkro/repoherder/internal/store"
)

const (
	sessionCookieName = "repoherder_session"
	csrfCookieName    = "repoherder_csrf"
	sessionTTL        = 12 * time.Hour
	csrfTTL           = time.Hour
	maxFormBytes      = 64 << 10
)

type sessionContextKey struct{}

type pageData struct {
	Title             string
	LoggedIn          bool
	CSRF              string
	Roots             []config.Root
	DefaultRoot       string
	Categories        []string
	Repos             []store.Repo
	Repo              store.Repo
	Sort              string
	View              string
	Compact           bool
	Query             string
	CheckInterval     string
	BuiltInHosts      []string
	EnvHosts          []string
	CustomHosts       []string
	AllowPrivateHosts bool
	RepoTotal         int
	Stats             repoStats
	RecentRepos       []store.Repo
	Notice            string
	Error             string
	Version           string
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		found, ok := s.sessionFromRequest(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		ctx := context.WithValue(r.Context(), sessionContextKey{}, found)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) sessionFromRequest(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return session{}, false
	}
	return s.sessions.Get(cookie.Value)
}

func sessionFromContext(r *http.Request) (session, bool) {
	found, ok := r.Context().Value(sessionContextKey{}).(session)
	return found, ok
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
		Expires:  s.now().Add(sessionTTL),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}

func (s *Server) csrfCookieValue(r *http.Request) string {
	cookie, err := r.Cookie(csrfCookieName)
	if err != nil || len(cookie.Value) < 32 {
		return ""
	}
	return cookie.Value
}

func (s *Server) ensureCSRFCookie(w http.ResponseWriter, r *http.Request) string {
	if value := s.csrfCookieValue(r); value != "" {
		return value
	}
	value := randomToken()
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(csrfTTL.Seconds()),
		Expires:  s.now().Add(csrfTTL),
	})
	return value
}

func (s *Server) checkDoubleCSRF(r *http.Request) bool {
	cookie := s.csrfCookieValue(r)
	form := r.FormValue("csrf")
	if cookie == "" || form == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie), []byte(form)) == 1
}

func (s *Server) checkAuthCSRF(w http.ResponseWriter, r *http.Request) (session, bool) {
	found, ok := sessionFromContext(r)
	if !ok {
		http.Error(w, "not logged in", http.StatusUnauthorized)
		return session{}, false
	}
	form := r.FormValue("csrf")
	if form == "" || subtle.ConstantTimeCompare([]byte(found.CSRF), []byte(form)) != 1 {
		http.Error(w, "invalid CSRF token", http.StatusForbidden)
		return session{}, false
	}
	return found, true
}

func (s *Server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	referer := r.Header.Get("Referer")
	secFetchSite := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))

	allowed := []string{r.Host}
	if s.cfg.PublicURL != "" {
		if parsed, err := url.Parse(s.cfg.PublicURL); err == nil {
			allowed = append(allowed, parsed.Host)
		}
	}

	if origin != "" {
		// Browsers use "null" for opaque origins, for example a sandboxed
		// preview frame. The CSRF token is still required, and a cross-site
		// page cannot read it, so accepting it here does not bypass CSRF.
		if strings.EqualFold(origin, "null") {
			return true
		}
		if parsed, err := url.Parse(origin); err == nil && originHostAllowed(parsed.Host, allowed) {
			return true
		}
		// A browser that says the request is same-origin has already made the
		// same decision for us. This also covers a local proxy or port forward
		// that rewrites Host but preserves the browser headers.
		if secFetchSite == "same-origin" {
			return true
		}
		if referer != "" {
			if parsed, err := url.Parse(referer); err == nil && originHostAllowed(parsed.Host, allowed) {
				return true
			}
		}
		s.logOriginMismatch(r)
		return false
	}

	if referer != "" {
		if parsed, err := url.Parse(referer); err == nil && originHostAllowed(parsed.Host, allowed) {
			return true
		}
		s.logOriginMismatch(r)
		return false
	}

	// Non-browser clients (curl, tests) do not send either header. They still
	// need a valid CSRF token, so this is not a bypass.
	return true
}

func originHostAllowed(host string, allowed []string) bool {
	for _, candidate := range allowed {
		if strings.EqualFold(strings.TrimSpace(candidate), host) {
			return true
		}
	}
	return false
}

func (s *Server) logOriginMismatch(r *http.Request) {
	if s.logger == nil {
		return
	}
	s.logger.Warn(
		"origin check failed",
		"host", r.Host,
		"origin", r.Header.Get("Origin"),
		"referer", r.Header.Get("Referer"),
		"sec_fetch_site", r.Header.Get("Sec-Fetch-Site"),
	)
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Server) baseData(r *http.Request, title string) pageData {
	return pageData{
		Title:         title,
		Roots:         s.cfg.Roots,
		DefaultRoot:   s.cfg.DefaultRoot().Path,
		Notice:        queryMessage(r, "notice"),
		Error:         queryMessage(r, "error"),
		Version:       Version,
		CheckInterval: intervalLabel(s.cfg.CheckInterval),
		RepoTotal:     len(s.store.Repos()),
	}
}

func queryMessage(r *http.Request, key string) string {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if len(value) > 300 {
		value = value[:300] + "..."
	}
	return value
}

func (s *Server) render(w http.ResponseWriter, page string, status int, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.pages[page].ExecuteTemplate(w, "layout", data); err != nil {
		s.logger.Error("render page", "page", page, "error", err)
	}
}

func redirectWith(w http.ResponseWriter, r *http.Request, path, notice, problem string) {
	values := url.Values{}
	if notice != "" {
		values.Set("notice", notice)
	}
	if problem != "" {
		values.Set("error", problem)
	}
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}
