package web_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/desynkro/repoherder/internal/config"
	"github.com/desynkro/repoherder/internal/store"
	"github.com/desynkro/repoherder/internal/web"
)

var csrfPattern = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

type fakeSyncer struct {
	mu     sync.Mutex
	calls  []string
	called chan string
}

func (f *fakeSyncer) SyncRepo(context.Context, string) error {
	f.mu.Lock()
	f.calls = append(f.calls, "sync")
	f.mu.Unlock()
	if f.called != nil {
		f.called <- "sync"
	}
	return nil
}

func (f *fakeSyncer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

type testEnv struct {
	server  *httptest.Server
	client  *http.Client
	store   *store.Store
	syncer  *fakeSyncer
	cfg     config.Config
	handler http.Handler
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	dir := t.TempDir()
	root := filepath.Join(dir, "repos")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		DataDir:       dir,
		Addr:          ":8080",
		Roots:         []config.Root{{Path: root}},
		CheckInterval: 15 * time.Minute,
		GitTimeout:    5 * time.Minute,
		MaxConcurrent: 1,
		AllowedHosts:  []string{"github.com", "www.github.com"},
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	syncer := &fakeSyncer{called: make(chan string, 10)}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := web.New(cfg, st, syncer, logger).Handler()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}

	return &testEnv{
		server:  server,
		client:  client,
		store:   st,
		syncer:  syncer,
		cfg:     cfg,
		handler: handler,
	}
}

func (e *testEnv) get(t *testing.T, path string) (int, string) {
	t.Helper()
	response, err := e.client.Get(e.server.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func (e *testEnv) post(t *testing.T, path string, values url.Values) (int, string) {
	t.Helper()
	response, err := e.client.PostForm(e.server.URL+path, values)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

func extractCSRF(t *testing.T, body string) string {
	t.Helper()
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("CSRF token not found in page:\n%s", body)
	}
	return match[1]
}

func (e *testEnv) setupAndLogin(t *testing.T) {
	t.Helper()
	status, body := e.get(t, "/setup")
	if status != http.StatusOK {
		t.Fatalf("GET /setup = %d, want 200", status)
	}
	csrf := extractCSRF(t, body)
	status, body = e.post(t, "/setup", url.Values{
		"password": {"correct horse battery staple"},
		"confirm":  {"correct horse battery staple"},
		"csrf":     {csrf},
	})
	if status != http.StatusOK {
		t.Fatalf("POST /setup = %d, want login page 200; body:\n%s", status, body)
	}

	csrf = extractCSRF(t, body)
	status, body = e.post(t, "/login", url.Values{
		"password": {"correct horse battery staple"},
		"csrf":     {csrf},
	})
	if status != http.StatusOK {
		t.Fatalf("POST /login = %d, want dashboard 200; body:\n%s", status, body)
	}
	if !strings.Contains(body, "Add a repository") {
		t.Fatalf("dashboard does not contain the add form:\n%s", body)
	}
}

func TestFirstRunRedirectsToSetup(t *testing.T) {
	env := newTestEnv(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()
	env.handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("GET / = %d, want 303", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "/setup" {
		t.Fatalf("Location = %q, want /setup", location)
	}
}

func TestSetupCreatesAdminAndLoginWorks(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	if env.store.AdminHash() == "" {
		t.Fatal("admin password hash was not stored")
	}
}

func TestSetupRejectsShortPassword(t *testing.T) {
	env := newTestEnv(t)
	status, body := env.get(t, "/setup")
	if status != http.StatusOK {
		t.Fatalf("GET /setup = %d", status)
	}
	csrf := extractCSRF(t, body)
	status, body = env.post(t, "/setup", url.Values{
		"password": {"short"},
		"confirm":  {"short"},
		"csrf":     {csrf},
	})
	if status != http.StatusOK {
		t.Fatalf("POST /setup = %d, want 200", status)
	}
	if !strings.Contains(strings.ToLower(body), "at least 12") {
		t.Fatalf("short password error missing:\n%s", body)
	}
	if env.store.AdminHash() != "" {
		t.Fatal("short password created an admin")
	}
}

func TestAddRepoRequiresCSRF(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	status, _ := env.post(t, "/repos", url.Values{
		"url":  {"https://github.com/owner/repo"},
		"root": {env.cfg.Roots[0].Path},
	})
	if status != http.StatusForbidden {
		t.Fatalf("POST /repos without CSRF = %d, want 403", status)
	}
	if len(env.store.Repos()) != 0 {
		t.Fatal("repository was added without CSRF")
	}
}

func TestAddRepoRejectsNonGitHubURL(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	status, body := env.post(t, "/repos", url.Values{
		"url":  {"http://example.com/owner/repo"},
		"root": {env.cfg.Roots[0].Path},
		"csrf": {csrf},
	})
	if status != http.StatusOK {
		t.Fatalf("POST /repos = %d, want redirected dashboard 200", status)
	}
	if len(env.store.Repos()) != 0 {
		t.Fatal("invalid repository was added")
	}
	if !strings.Contains(strings.ToLower(body), "https") {
		t.Fatalf("URL error missing from dashboard:\n%s", body)
	}
}

func TestAddRepoRejectsUnknownRoot(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":  {"https://github.com/owner/repo"},
		"root": {"/not-mounted"},
		"csrf": {csrf},
	})
	if len(env.store.Repos()) != 0 {
		t.Fatal("repository was added with an unknown root")
	}
}

func TestAddRepoAddsQueuedRepository(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	status, body := env.post(t, "/repos", url.Values{
		"url":  {"https://github.com/owner/repo.git"},
		"root": {env.cfg.Roots[0].Path},
		"csrf": {csrf},
	})
	if status != http.StatusOK {
		t.Fatalf("POST /repos = %d, want 200; body:\n%s", status, body)
	}

	repos := env.store.Repos()
	if len(repos) != 1 {
		t.Fatalf("repos = %d, want 1", len(repos))
	}
	repo := repos[0]
	if repo.URL != "https://github.com/owner/repo" {
		t.Fatalf("URL = %q", repo.URL)
	}
	if repo.Status != "queued" {
		t.Fatalf("status = %q, want queued", repo.Status)
	}
	wantPath := filepath.Join(env.cfg.Roots[0].Path, "owner", "repo")
	if repo.Path != wantPath {
		t.Fatalf("path = %q, want %q", repo.Path, wantPath)
	}

	select {
	case <-env.syncer.called:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler was not triggered")
	}
}

func TestAddRepoWithCategory(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	status, body := env.post(t, "/repos", url.Values{
		"url":      {"https://github.com/owner/repo"},
		"root":     {env.cfg.Roots[0].Path},
		"category": {"Tools"},
		"csrf":     {csrf},
	})
	if status != http.StatusOK {
		t.Fatalf("POST /repos = %d, want 200; body:\n%s", status, body)
	}

	repos := env.store.Repos()
	if len(repos) != 1 {
		t.Fatalf("repos = %d, want 1", len(repos))
	}
	repo := repos[0]
	if repo.Category != "Tools" {
		t.Fatalf("Category = %q, want Tools", repo.Category)
	}
	wantPath := filepath.Join(env.cfg.Roots[0].Path, "Tools", "owner", "repo")
	if repo.Path != wantPath {
		t.Fatalf("Path = %q, want %q", repo.Path, wantPath)
	}
}

func TestAddRepoReusesCategorySpelling(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":      {"https://github.com/owner/first"},
		"root":     {env.cfg.Roots[0].Path},
		"category": {"Tools"},
		"csrf":     {csrf},
	})
	_, body = env.get(t, "/")
	csrf = extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":      {"https://github.com/owner/second"},
		"root":     {env.cfg.Roots[0].Path},
		"category": {"tools"},
		"csrf":     {csrf},
	})

	repos := env.store.Repos()
	if len(repos) != 2 {
		t.Fatalf("repos = %d, want 2", len(repos))
	}
	for _, repo := range repos {
		if repo.Category != "Tools" {
			t.Fatalf("Category = %q, want canonical Tools", repo.Category)
		}
	}
}

func TestAddRepoRejectsUnsafeCategory(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":      {"https://github.com/owner/repo"},
		"root":     {env.cfg.Roots[0].Path},
		"category": {"../escape"},
		"csrf":     {csrf},
	})
	if len(env.store.Repos()) != 0 {
		t.Fatal("repository was added with an unsafe category")
	}
}

func TestDashboardShowsCategorySuggestionsAndBadge(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":      {"https://github.com/owner/repo"},
		"root":     {env.cfg.Roots[0].Path},
		"category": {"Tools"},
		"csrf":     {csrf},
	})

	_, body = env.get(t, "/")
	if !strings.Contains(body, `list="category-list"`) {
		t.Fatal("add form does not use the category datalist")
	}
	if !strings.Contains(body, `<option value="Tools">`) {
		t.Fatal("category suggestion is missing")
	}
	if !strings.Contains(body, `class="repo-category"`) {
		t.Fatal("category badge is missing")
	}
}

func TestAddRepoRejectsExistingDestination(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	destination := filepath.Join(env.cfg.Roots[0].Path, "owner", "repo")
	if err := os.MkdirAll(destination, 0755); err != nil {
		t.Fatal(err)
	}

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":  {"https://github.com/owner/repo"},
		"root": {env.cfg.Roots[0].Path},
		"csrf": {csrf},
	})
	if len(env.store.Repos()) != 0 {
		t.Fatal("repository was added over an existing directory")
	}
}

func TestPauseRepository(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":  {"https://github.com/owner/repo"},
		"root": {env.cfg.Roots[0].Path},
		"csrf": {csrf},
	})
	repos := env.store.Repos()
	if len(repos) != 1 {
		t.Fatal("repository was not added")
	}

	_, body = env.get(t, "/")
	csrf = extractCSRF(t, body)
	env.post(t, "/repos/"+repos[0].ID+"/pause", url.Values{"csrf": {csrf}})

	got, _ := env.store.Repo(repos[0].ID)
	if !got.Paused {
		t.Fatal("repository was not paused")
	}
}

func TestRepoFragmentRequiresAuth(t *testing.T) {
	env := newTestEnv(t)
	response, err := env.client.Get(env.server.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("GET /api/repos = %d, want 401", response.StatusCode)
	}
}

func TestRepoFragmentAPI(t *testing.T) {
	env := newTestEnv(t)
	env.setupAndLogin(t)

	_, body := env.get(t, "/")
	csrf := extractCSRF(t, body)
	env.post(t, "/repos", url.Values{
		"url":      {"https://github.com/owner/repo"},
		"root":     {env.cfg.Roots[0].Path},
		"category": {"Tools"},
		"csrf":     {csrf},
	})

	response, err := env.client.Get(env.server.URL + "/api/repos")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/repos = %d, want 200", response.StatusCode)
	}

	var payload struct {
		Count int    `json:"count"`
		HTML  string `json:"html"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Count != 1 {
		t.Fatalf("count = %d, want 1", payload.Count)
	}
	if !strings.Contains(payload.HTML, "owner/repo") {
		t.Fatalf("fragment does not contain the repository:\n%s", payload.HTML)
	}
	if !strings.Contains(payload.HTML, "repo-category") {
		t.Fatalf("fragment does not contain the category badge:\n%s", payload.HTML)
	}
}

func TestSecurityHeaders(t *testing.T) {
	env := newTestEnv(t)
	response, err := env.client.Get(env.server.URL + "/setup")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("Content-Security-Policy header is missing")
	}
	if response.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatal("X-Frame-Options is missing")
	}
	if response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("X-Content-Type-Options is missing")
	}
	if response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("Cache-Control: no-store is missing")
	}
	if !strings.Contains(response.Header.Get("Content-Security-Policy"), "script-src 'self'") {
		t.Fatal("CSP does not allow the local refresh script")
	}
}
