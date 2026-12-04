package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/desynkro/repoherder/internal/store"
)

func testEvent() Event {
	return Event{
		Type:   EventUpdated,
		RepoID: "repo-1",
		Owner:  "owner",
		Name:   "repo",
		URL:    "https://github.com/owner/repo",
		Branch: "main",
		Commit: "abcdef1234567890",
		Status: "updated",
		Time:   time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
	}
}

func TestDetectFormat(t *testing.T) {
	cases := map[string]string{
		"https://discord.com/api/webhooks/123/abc":    FormatDiscord,
		"https://discordapp.com/api/webhooks/123/abc": FormatDiscord,
		"https://hooks.slack.com/services/abc":        FormatSlack,
		"https://ntfy.sh/mytopic":                     FormatNtfy,
		"https://example.com/hook":                    FormatGeneric,
	}
	for url, want := range cases {
		if got := DetectFormat(url); got != want {
			t.Fatalf("DetectFormat(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestValidateURL(t *testing.T) {
	valid := []string{"https://example.com/hook", "http://127.0.0.1:8080/hook"}
	for _, value := range valid {
		if err := ValidateURL(value); err != nil {
			t.Fatalf("ValidateURL(%q) = %v", value, err)
		}
	}
	invalid := []string{"", "ftp://example.com/hook", "https://user:pass@example.com/hook", "/hook"}
	for _, value := range invalid {
		if err := ValidateURL(value); err == nil {
			t.Fatalf("ValidateURL(%q) accepted an invalid URL", value)
		}
	}
}

func TestMatches(t *testing.T) {
	event := testEvent()
	settings := store.NotificationSettings{
		Enabled:      true,
		URL:          "https://example.com/hook",
		Events:       []string{EventUpdated},
		Repositories: []string{"repo-1"},
	}
	if !matches(settings, event) {
		t.Fatal("expected a match")
	}
	settings.Events = []string{EventError}
	if matches(settings, event) {
		t.Fatal("matched the wrong event")
	}
	settings.Events = []string{EventUpdated}
	settings.Repositories = []string{"repo-2"}
	if matches(settings, event) {
		t.Fatal("matched the wrong repository")
	}
	settings.AllRepos = true
	if !matches(settings, event) {
		t.Fatal("AllRepos did not match")
	}
	settings.Enabled = false
	if matches(settings, event) {
		t.Fatal("disabled settings matched")
	}
}

func TestPayloadFormats(t *testing.T) {
	event := testEvent()
	settings := store.NotificationSettings{}

	discord, contentType, _, err := payload(FormatDiscord, settings, event)
	if err != nil || contentType != "application/json" {
		t.Fatalf("discord payload error: %v", err)
	}
	var discordBody map[string]any
	if err := json.Unmarshal(discord, &discordBody); err != nil {
		t.Fatal(err)
	}
	embeds, _ := discordBody["embeds"].([]any)
	if len(embeds) != 1 || !strings.Contains(string(discord), "owner/repo") {
		t.Fatalf("discord payload = %s", discord)
	}
	if !strings.Contains(string(discord), `"avatar_url"`) || !strings.Contains(string(discord), `"username":"RepoHerder"`) {
		t.Fatalf("discord branding is missing: %s", discord)
	}

	slack, _, _, err := payload(FormatSlack, settings, event)
	if err != nil || !strings.Contains(string(slack), `"text"`) || !strings.Contains(string(slack), "owner/repo") {
		t.Fatalf("slack payload = %s, %v", slack, err)
	}

	ntfy, _, headers, err := payload(FormatNtfy, settings, event)
	if err != nil || !strings.Contains(string(ntfy), "owner/repo") {
		t.Fatalf("ntfy payload = %s, %v", ntfy, err)
	}
	if headers["Title"] == "" || headers["Tags"] == "" {
		t.Fatalf("ntfy headers = %v", headers)
	}

	generic, _, _, err := payload(FormatGeneric, settings, event)
	if err != nil {
		t.Fatal(err)
	}
	var genericBody map[string]any
	if err := json.Unmarshal(generic, &genericBody); err != nil {
		t.Fatal(err)
	}
	if genericBody["event"] != EventUpdated || genericBody["title"] != "owner/repo" {
		t.Fatalf("generic payload = %s", generic)
	}
	if genericBody["source"] != "RepoHerder" {
		t.Fatalf("generic branding is missing: %s", generic)
	}

	plain := store.NotificationSettings{DisableBranding: true}
	plainDiscord, _, _, err := payload(FormatDiscord, plain, event)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plainDiscord), "avatar_url") || strings.Contains(string(plainDiscord), "username") {
		t.Fatalf("branding was not disabled: %s", plainDiscord)
	}
}

func TestSendPostsPayload(t *testing.T) {
	var body string
	var contentType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body = string(raw)
		contentType = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	sender := &Sender{
		client:  server.Client(),
		now:     func() time.Time { return testEvent().Time },
		retries: 1,
	}
	settings := store.NotificationSettings{
		Enabled:  true,
		URL:      server.URL,
		Format:   FormatGeneric,
		Events:   []string{EventUpdated},
		AllRepos: true,
	}
	if err := sender.Send(context.Background(), settings, testEvent()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"event":"updated"`) || !strings.Contains(body, `"owner":"owner"`) {
		t.Fatalf("body = %s", body)
	}
	if contentType != "application/json" {
		t.Fatalf("content type = %q", contentType)
	}
}

func TestSendRetries(t *testing.T) {
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	sender := &Sender{
		client:  server.Client(),
		retries: 2,
	}
	settings := store.NotificationSettings{URL: server.URL, Format: FormatGeneric, Enabled: true, AllRepos: true}
	if err := sender.Send(context.Background(), settings, testEvent()); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}
