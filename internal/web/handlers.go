package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/desynkro/repoherder/internal/config"
	"github.com/desynkro/repoherder/internal/gitops"
	"github.com/desynkro/repoherder/internal/giturl"
	"github.com/desynkro/repoherder/internal/storage"
	"github.com/desynkro/repoherder/internal/store"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) handleSetupGet(w http.ResponseWriter, r *http.Request) {
	if s.store.AdminHash() != "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	data := s.baseData(r, "Setup")
	data.CSRF = s.ensureCSRFCookie(w, r)
	s.render(w, "setup.html", http.StatusOK, data)
}

func (s *Server) handleSetupPost(w http.ResponseWriter, r *http.Request) {
	if s.store.AdminHash() != "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if !s.checkDoubleCSRF(r) {
		http.Error(w, "invalid CSRF token", http.StatusForbidden)
		return
	}

	password := r.FormValue("password")
	confirm := r.FormValue("confirm")
	switch {
	case len(password) < 12:
		s.renderSetupError(w, r, "Password must be at least 12 characters.")
		return
	case password != confirm:
		s.renderSetupError(w, r, "The passwords do not match.")
		return
	}

	hash, err := s.hashPassword(password)
	if err != nil {
		s.logger.Error("hash admin password", "error", err)
		s.renderSetupError(w, r, "Could not store the password. Check the server log.")
		return
	}
	if err := s.store.SetAdminHash(hash); err != nil {
		s.logger.Error("store admin password", "error", err)
		s.renderSetupError(w, r, "Could not save the admin account. Check the server log.")
		return
	}

	redirectWith(w, r, "/login", "Admin account created. Log in.", "")
}

func (s *Server) renderSetupError(w http.ResponseWriter, r *http.Request, message string) {
	data := s.baseData(r, "Setup")
	data.CSRF = s.ensureCSRFCookie(w, r)
	data.Error = message
	s.render(w, "setup.html", http.StatusOK, data)
}

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if s.store.AdminHash() == "" {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	if _, ok := s.sessionFromRequest(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	data := s.baseData(r, "Log in")
	data.CSRF = s.ensureCSRFCookie(w, r)
	s.render(w, "login.html", http.StatusOK, data)
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if s.store.AdminHash() == "" {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if !s.checkDoubleCSRF(r) {
		http.Error(w, "invalid CSRF token", http.StatusForbidden)
		return
	}

	key := clientIP(r)
	if !s.limiter.Allowed(key) {
		s.renderLoginError(w, r, "Too many attempts. Try again in 15 minutes.", http.StatusTooManyRequests)
		return
	}

	if !s.verifyPassword(s.store.AdminHash(), r.FormValue("password")) {
		s.limiter.Fail(key)
		s.renderLoginError(w, r, "Incorrect password.", http.StatusUnauthorized)
		return
	}

	s.limiter.Reset(key)
	created := s.sessions.Create(sessionTTL)
	s.setSessionCookie(w, created.Token)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) renderLoginError(w http.ResponseWriter, r *http.Request, message string, status int) {
	data := s.baseData(r, "Log in")
	data.CSRF = s.ensureCSRFCookie(w, r)
	data.Error = message
	s.render(w, "login.html", status, data)
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	theme := r.FormValue("theme")
	if theme != "system" && theme != "light" && theme != "dark" {
		http.Error(w, "invalid theme", http.StatusBadRequest)
		return
	}
	if !s.themeCSRF(w, r) {
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     themeCookieName,
		Value:    theme,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(themeTTL.Seconds()),
		Expires:  s.now().Add(themeTTL),
	})

	target := r.FormValue("return_to")
	if target == "" || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") || strings.ContainsAny(target, "\r\n") {
		target = "/"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) themeCSRF(w http.ResponseWriter, r *http.Request) bool {
	if _, ok := s.sessionFromRequest(r); ok {
		if !s.checkSessionCSRF(r) {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return false
		}
		return true
	}
	if !s.checkDoubleCSRF(r) {
		http.Error(w, "invalid CSRF token", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		s.sessions.Delete(cookie.Value)
	}
	s.clearSessionCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if s.store.AdminHash() == "" {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	found, ok := s.sessionFromRequest(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	sortMode, view := s.repoPrefs(r)
	s.saveRepoPrefs(w, r)

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	allRepos := s.store.Repos()
	repos := filterRepos(allRepos, query)
	sortRepos(repos, sortMode)

	data := s.baseData(r, "Repositories")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	data.Categories = categoryNames(allRepos)
	data.Repos = repos
	data.Sort = sortMode
	data.View = view
	data.Compact = view == viewCompact
	data.Query = query
	data.Stats = summarizeRepos(allRepos)
	data.RecentRepos = recentRepos(allRepos, 5)
	s.render(w, "index.html", http.StatusOK, data)
}

func (s *Server) handlePasswordGet(w http.ResponseWriter, r *http.Request) {
	found, ok := sessionFromContext(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := s.baseData(r, "Change password")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	s.render(w, "password.html", http.StatusOK, data)
}

func (s *Server) handlePasswordPost(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	current := r.FormValue("current")
	next := r.FormValue("new")
	confirm := r.FormValue("confirm")

	key := "password:" + clientIP(r)
	if !s.limiter.Allowed(key) {
		s.renderPasswordError(w, r, "Too many attempts. Try again in 15 minutes.", http.StatusTooManyRequests)
		return
	}

	if len(next) < 12 {
		s.renderPasswordError(w, r, "New password must be at least 12 characters.", http.StatusOK)
		return
	}
	if next != confirm {
		s.renderPasswordError(w, r, "The new passwords do not match.", http.StatusOK)
		return
	}
	if !s.verifyPassword(s.store.AdminHash(), current) {
		s.limiter.Fail(key)
		s.renderPasswordError(w, r, "Current password is incorrect.", http.StatusUnauthorized)
		return
	}
	if next == current {
		s.renderPasswordError(w, r, "New password must be different from the current password.", http.StatusOK)
		return
	}
	s.limiter.Reset(key)

	hash, err := s.hashPassword(next)
	if err != nil {
		s.logger.Error("hash new password", "error", err)
		s.renderPasswordError(w, r, "Could not store the new password. Check the server log.", http.StatusInternalServerError)
		return
	}
	if err := s.store.SetAdminHash(hash); err != nil {
		s.logger.Error("store new password", "error", err)
		s.renderPasswordError(w, r, "Could not save the new password. Check the server log.", http.StatusInternalServerError)
		return
	}

	// Rotate every session after a credential change. The current browser gets
	// a fresh cookie so the user does not have to log in again.
	s.sessions.Clear()
	created := s.sessions.Create(sessionTTL)
	s.setSessionCookie(w, created.Token)
	redirectWith(w, r, "/", "Password changed. Other sessions were signed out.", "")
}

func (s *Server) renderPasswordError(w http.ResponseWriter, r *http.Request, message string, status int) {
	found, ok := sessionFromContext(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	data := s.baseData(r, "Change password")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	data.Error = message
	s.render(w, "password.html", status, data)
}

func (s *Server) handleHelp(w http.ResponseWriter, r *http.Request) {
	found, ok := sessionFromContext(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := s.baseData(r, "How to use")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	s.render(w, "help.html", http.StatusOK, data)
}

func (s *Server) allowedHosts() []string {
	return giturl.UniqueHosts(s.cfg.AllowedHosts, s.store.CustomHosts())
}

func (s *Server) handleHostsGet(w http.ResponseWriter, r *http.Request) {
	found, ok := sessionFromContext(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	data := s.baseData(r, "Repository hosts")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	data.BuiltInHosts = append([]string(nil), giturl.BuiltInHosts...)
	data.EnvHosts = append([]string(nil), s.cfg.EnvHosts...)
	data.CustomHosts = s.visibleCustomHosts()
	data.AllowPrivateHosts = s.cfg.AllowPrivateHosts
	s.render(w, "hosts.html", http.StatusOK, data)
}

func (s *Server) handleHostsAdd(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}
	if r.FormValue("trust") != "yes" {
		redirectWith(w, r, "/hosts", "", "Tick the trust box before adding a host.")
		return
	}

	host, err := giturl.ValidateHostEntry(r.FormValue("host"), s.cfg.AllowPrivateHosts)
	if err != nil {
		redirectWith(w, r, "/hosts", "", err.Error())
		return
	}
	if err := giturl.ResolveHost(host, s.cfg.AllowPrivateHosts); err != nil {
		redirectWith(w, r, "/hosts", "", err.Error())
		return
	}
	// Adding www.example.com when example.com is already allowed would create
	// two entries for the same place.
	if strings.HasPrefix(host, "www.") {
		short := strings.TrimPrefix(host, "www.")
		if giturl.ContainsHost(short, s.allowedHosts()) {
			host = short
		}
	}
	if giturl.ContainsHost(host, s.allowedHosts()) {
		redirectWith(w, r, "/hosts", "", fmt.Sprintf("%s is already allowed.", host))
		return
	}

	if err := s.store.AddCustomHost(host); err != nil {
		s.logger.Error("add custom host", "host", host, "error", err)
		redirectWith(w, r, "/hosts", "", "Could not save the host. Check the server log.")
		return
	}
	s.logger.Info("custom host added", "host", host, "remote", clientIP(r))
	redirectWith(w, r, "/hosts", fmt.Sprintf("Added %s.", host), "")
}

func (s *Server) handleHostRemove(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	host := strings.ToLower(strings.TrimSpace(r.FormValue("host")))
	if host == "" {
		redirectWith(w, r, "/hosts", "", "Choose a host to remove.")
		return
	}
	if giturl.ContainsHost(host, s.cfg.AllowedHosts) {
		redirectWith(w, r, "/hosts", "", "That host is built in or comes from the environment.")
		return
	}
	removed, err := s.store.RemoveCustomHost(host)
	if err != nil {
		s.logger.Error("remove custom host", "host", host, "error", err)
		redirectWith(w, r, "/hosts", "", "Could not remove the host. Check the server log.")
		return
	}
	if !removed {
		redirectWith(w, r, "/hosts", "", fmt.Sprintf("%s was not found.", host))
		return
	}
	s.logger.Info("custom host removed", "host", host, "remote", clientIP(r))
	redirectWith(w, r, "/hosts", fmt.Sprintf("Removed %s. Existing repositories on it keep syncing.", host), "")
}

func (s *Server) visibleCustomHosts() []string {
	var hosts []string
	for _, host := range s.store.CustomHosts() {
		if giturl.ContainsHost(host, s.cfg.AllowedHosts) {
			continue
		}
		hosts = append(hosts, host)
	}
	return hosts
}

func (s *Server) handleRepoFragment(w http.ResponseWriter, r *http.Request) {
	found, ok := s.sessionFromRequest(r)
	if !ok {
		http.Error(w, "not logged in", http.StatusUnauthorized)
		return
	}

	sortMode, view := s.repoPrefs(r)
	s.saveRepoPrefs(w, r)

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	allRepos := s.store.Repos()
	repos := filterRepos(allRepos, query)
	sortRepos(repos, sortMode)

	data := s.baseData(r, "Repositories")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	data.Categories = categoryNames(allRepos)
	data.Repos = repos
	data.Sort = sortMode
	data.View = view
	data.Compact = view == viewCompact
	data.Query = query
	data.Stats = summarizeRepos(allRepos)
	data.RecentRepos = recentRepos(allRepos, 5)
	data.RepoTotal = len(allRepos)

	render := func(name string) (string, bool) {
		var fragment bytes.Buffer
		if err := s.pages["index.html"].ExecuteTemplate(&fragment, name, data); err != nil {
			s.logger.Error("render dashboard fragment", "template", name, "error", err)
			http.Error(w, "could not render repositories", http.StatusInternalServerError)
			return "", false
		}
		return fragment.String(), true
	}

	html, ok := render("repoList")
	if !ok {
		return
	}
	statsHTML, ok := render("dashboardStats")
	if !ok {
		return
	}
	healthHTML, ok := render("herdHealthPanel")
	if !ok {
		return
	}
	recentHTML, ok := render("recentPanel")
	if !ok {
		return
	}
	summary, ok := render("dashboardSummary")
	if !ok {
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(struct {
		Count      int    `json:"count"`
		HTML       string `json:"html"`
		StatsHTML  string `json:"stats_html"`
		HealthHTML string `json:"health_html"`
		RecentHTML string `json:"recent_html"`
		Summary    string `json:"summary"`
		RepoTotal  int    `json:"repo_total"`
	}{
		Count:      len(repos),
		HTML:       html,
		StatsHTML:  statsHTML,
		HealthHTML: healthHTML,
		RecentHTML: recentHTML,
		Summary:    summary,
		RepoTotal:  len(allRepos),
	})
}

func (s *Server) handleAddRepo(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	rawURL := strings.TrimSpace(r.FormValue("url"))
	branch := strings.TrimSpace(r.FormValue("branch"))
	category := canonicalCategory(r.FormValue("category"), categoryNames(s.store.Repos()))
	flat := r.FormValue("flat") == "yes"
	includeHost := r.FormValue("include_host") == "yes"
	custom := r.FormValue("custom_dir") == "yes"

	root := s.cfg.DefaultRoot()
	subdir := ""
	if custom {
		rootPath := strings.TrimSpace(r.FormValue("root"))
		var ok bool
		root, ok = findRoot(s.cfg.Roots, rootPath)
		if !ok {
			redirectWith(w, r, "/", "", "Choose a mounted location for the custom directory.")
			return
		}
		subdir = strings.TrimSpace(r.FormValue("subdir"))
	}

	if branch != "" && !gitops.ValidBranch(branch) {
		redirectWith(w, r, "/", "", "That branch name contains characters RepoHerder does not allow.")
		return
	}

	ref, err := giturl.ParseWithOptions(rawURL, giturl.Options{
		AllowedHosts: s.allowedHosts(),
		AllowPrivate: s.cfg.AllowPrivateHosts,
	})
	if err != nil {
		message := err.Error()
		if strings.Contains(message, "is not supported") {
			message += " Add it under Repository hosts first."
		}
		redirectWith(w, r, "/", "", message)
		return
	}
	if err := giturl.ResolveHost(ref.Host, s.cfg.AllowPrivateHosts); err != nil {
		redirectWith(w, r, "/", "", err.Error())
		return
	}

	base, err := storage.SafeSubdir(root.Path, subdir)
	if err != nil {
		redirectWith(w, r, "/", "", "That custom directory is not allowed.")
		return
	}
	destination, err := storage.SafeJoinLayout(base, category, ref.Host, ref.Owner, ref.Name, flat, includeHost)
	if err != nil {
		redirectWith(w, r, "/", "", err.Error())
		return
	}
	if err := storage.CheckDestination(destination); err != nil {
		redirectWith(w, r, "/", "", err.Error())
		return
	}

	for _, existing := range s.store.Repos() {
		if strings.EqualFold(existing.URL, ref.URL) || existing.Path == destination {
			redirectWith(w, r, "/", "", "That repository is already tracked.")
			return
		}
	}

	now := s.now().UTC()
	repo := store.Repo{
		ID:          newRepoID(),
		URL:         ref.URL,
		Host:        ref.Host,
		Owner:       ref.Owner,
		Name:        ref.Name,
		IncludeHost: includeHost,
		Category:    category,
		Subdir:      subdir,
		Flat:        flat,
		Branch:      branch,
		Root:        root.Path,
		Path:        destination,
		AddedAt:     now,
		Status:      "queued",
		NextCheckAt: now,
	}
	if err := s.store.Add(repo); err != nil {
		redirectWith(w, r, "/", "", err.Error())
		return
	}

	go s.syncOne(repo.ID)
	redirectWith(w, r, "/", fmt.Sprintf("Added %s/%s. Cloning in the background.", ref.Owner, ref.Name), "")
}

func (s *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	id := r.PathValue("id")
	repo, ok := s.store.Repo(id)
	if !ok {
		http.NotFound(w, r)
		return
	}

	paused := !repo.Paused
	if _, _, err := s.store.Update(id, func(current *store.Repo) {
		current.Paused = paused
	}); err != nil {
		http.Error(w, "could not update repository", http.StatusInternalServerError)
		return
	}

	message := "Repository resumed."
	if paused {
		message = "Repository paused."
	}
	redirectWith(w, r, "/#repo-"+id, message, "")
}

func (s *Server) handleSyncAll(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	count := 0
	for _, repo := range s.store.Repos() {
		if repo.Paused {
			continue
		}
		count++
		go s.syncOne(repo.ID)
	}

	if count == 0 {
		redirectWith(w, r, "/#repositories", "No active repositories to sync.", "")
		return
	}
	redirectWith(w, r, "/#repositories", fmt.Sprintf("Sync started for %d repositories.", count), "")
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	id := r.PathValue("id")
	if _, ok := s.store.Repo(id); !ok {
		http.NotFound(w, r)
		return
	}

	go s.syncOne(id)
	redirectWith(w, r, "/#repo-"+id, "Sync started.", "")
}

func (s *Server) handleDeleteGet(w http.ResponseWriter, r *http.Request) {
	found, ok := sessionFromContext(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	repo, ok := s.store.Repo(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}

	data := s.baseData(r, "Remove repository")
	data.LoggedIn = true
	data.CSRF = found.CSRF
	data.Repo = repo
	s.render(w, "delete.html", http.StatusOK, data)
}

func (s *Server) handleDeletePost(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if _, ok := s.checkAuthCSRF(w, r); !ok {
		return
	}

	id := r.PathValue("id")
	repo, ok := s.store.Repo(id)
	if !ok {
		http.NotFound(w, r)
		return
	}

	deleteFiles := r.FormValue("delete_files") == "yes"
	if deleteFiles {
		if err := s.deleteCheckout(repo); err != nil {
			s.logger.Warn("delete checkout refused", "repo", id, "error", err)
			redirectWith(w, r, "/repos/"+id+"/delete", "", err.Error())
			return
		}
	}

	if _, err := s.store.Remove(id); err != nil {
		http.Error(w, "could not remove repository", http.StatusInternalServerError)
		return
	}

	message := fmt.Sprintf("Removed %s/%s from RepoHerder. The local files were left alone.", repo.Owner, repo.Name)
	if deleteFiles {
		message = fmt.Sprintf("Removed %s/%s and deleted the local checkout.", repo.Owner, repo.Name)
	}
	redirectWith(w, r, "/#repositories", message, "")
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if s.archive == nil {
		http.Error(w, "downloads are not configured", http.StatusServiceUnavailable)
		return
	}

	repo, ok := s.store.Repo(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}

	path, _, err := s.checkoutPath(repo)
	if err != nil {
		http.Error(w, "download refused: "+err.Error(), http.StatusForbidden)
		return
	}
	info, err := os.Lstat(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		http.Error(w, "checkout is not a directory", http.StatusConflict)
		return
	}

	filename := archiveFilename(repo.Owner+"-"+repo.Name) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")

	if err := s.archive.ArchiveZip(r.Context(), path, w); err != nil {
		// Headers may already be on the wire; log the failure and let the
		// client see the truncated archive rather than corrupting the page.
		s.logger.Warn("download repository", "repo", repo.ID, "error", err)
	}
}

// checkoutPath re-derives the expected path and rejects a state entry whose
// stored path no longer matches its root and repository fields.
func (s *Server) checkoutPath(repo store.Repo) (string, config.Root, error) {
	root, ok := findRoot(s.cfg.Roots, repo.Root)
	if !ok {
		return "", config.Root{}, fmt.Errorf("storage root is not configured")
	}

	base, err := storage.SafeSubdir(root.Path, repo.Subdir)
	if err != nil {
		return "", config.Root{}, err
	}
	expected, err := storage.SafeJoinLayout(base, repo.Category, repo.Host, repo.Owner, repo.Name, repo.Flat, repo.IncludeHost)
	if err != nil {
		return "", config.Root{}, err
	}
	if filepath.Clean(expected) != filepath.Clean(repo.Path) {
		return "", config.Root{}, fmt.Errorf("stored path does not match the repository")
	}
	return expected, root, nil
}

func archiveFilename(value string) string {
	var b strings.Builder
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z',
			char >= 'A' && char <= 'Z',
			char >= '0' && char <= '9',
			char == '-', char == '_', char == '.':
			b.WriteRune(char)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "repository"
	}
	return b.String()
}

// deleteCheckout removes a checkout only when the stored path still matches the
// configured root and the repo fields. A tampered state file cannot point this
// at an arbitrary directory.
func (s *Server) deleteCheckout(repo store.Repo) error {
	path, root, err := s.checkoutPath(repo)
	if err != nil {
		return fmt.Errorf("refusing to delete: %w", err)
	}

	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect checkout: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to delete a symlink")
	}
	if !info.IsDir() {
		return fmt.Errorf("refusing to delete a non-directory")
	}

	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("delete checkout: %w", err)
	}
	removeEmptyParents(path, root.Path)
	return nil
}

func removeEmptyParents(path, root string) {
	parent := filepath.Dir(path)
	prefix := root + string(os.PathSeparator)
	for parent != root && strings.HasPrefix(parent, prefix) {
		if err := os.Remove(parent); err != nil {
			return
		}
		parent = filepath.Dir(parent)
	}
}

func (s *Server) syncOne(id string) {
	timeout := s.cfg.GitTimeout + time.Minute
	if timeout < time.Minute {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := s.sync.SyncRepo(ctx, id); err != nil {
		s.logger.Warn("manual sync failed", "repo", id, "error", err)
	}
}

func findRoot(roots []config.Root, path string) (config.Root, bool) {
	if strings.TrimSpace(path) == "" {
		if len(roots) == 0 {
			return config.Root{}, false
		}
		return roots[0], true
	}
	for _, root := range roots {
		if root.Path == path {
			return root, true
		}
	}
	return config.Root{}, false
}

func newRepoID() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic("repoherder: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(raw[:])
}
