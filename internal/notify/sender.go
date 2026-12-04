package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/desynkro/repoherder/internal/store"
)

const (
	FormatAuto    = "auto"
	FormatDiscord = "discord"
	FormatSlack   = "slack"
	FormatNtfy    = "ntfy"
	FormatGeneric = "generic"

	// BrandIconURL is the public avatar used in branded notifications.
	BrandIconURL = "https://raw.githubusercontent.com/DeSynkro/RepoHerder/main/logos/repoherder-icon.png"
)

// Sender turns repository events into webhook requests. Delivery happens on a
// small worker queue so a slow endpoint never blocks a sync.
type Sender struct {
	store      *store.Store
	client     *http.Client
	logger     *slog.Logger
	queue      chan Event
	now        func() time.Time
	retries    int
	retryDelay time.Duration
}

func New(st *store.Store, logger *slog.Logger) *Sender {
	if logger == nil {
		logger = slog.Default()
	}
	sender := &Sender{
		store: st,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		logger:     logger,
		queue:      make(chan Event, 32),
		now:        time.Now,
		retries:    3,
		retryDelay: 2 * time.Second,
	}
	go sender.run()
	return sender
}

// Notify queues an event when the current settings match it.
func (s *Sender) Notify(event Event) {
	settings := s.store.Notifications()
	if !matches(settings, event) {
		return
	}
	select {
	case s.queue <- event:
	default:
		s.logger.Warn("notification queue is full", "repo", event.RepoID, "event", event.Type)
	}
}

func (s *Sender) run() {
	for event := range s.queue {
		settings := s.store.Notifications()
		if !matches(settings, event) {
			continue
		}
		if err := s.Send(context.Background(), settings, event); err != nil {
			s.logger.Warn("notification failed", "repo", event.RepoID, "event", event.Type, "error", err)
		}
	}
}

func matches(settings store.NotificationSettings, event Event) bool {
	if !settings.Enabled || strings.TrimSpace(settings.URL) == "" {
		return false
	}
	if !contains(settings.Events, event.Type) {
		return false
	}
	if settings.AllRepos {
		return true
	}
	return contains(settings.Repositories, event.RepoID)
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

// SendTest posts a sample event, ignoring the enabled flag and filters.
func (s *Sender) SendTest(ctx context.Context, settings store.NotificationSettings) error {
	event := Event{
		Type:    "test",
		Owner:   "RepoHerder",
		Name:    "Test",
		Branch:  "main",
		Status:  "ok",
		Message: "This is a test notification.",
		Time:    s.timeNow(),
	}
	return s.Send(ctx, settings, event)
}

// Send posts one event using the selected format. It retries transient
// failures but never lets the request run without a timeout.
func (s *Sender) Send(ctx context.Context, settings store.NotificationSettings, event Event) error {
	if err := ValidateURL(settings.URL); err != nil {
		return err
	}

	format := settings.Format
	if format == "" || format == FormatAuto {
		format = DetectFormat(settings.URL)
	}

	body, contentType, headers, err := payload(format, settings, event)
	if err != nil {
		return err
	}

	attempts := s.retries
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		lastErr = s.post(ctx, settings.URL, body, contentType, headers)
		if lastErr == nil {
			return nil
		}
		if attempt < attempts && s.retryDelay > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(s.retryDelay):
			}
		}
	}
	return lastErr
}

func (s *Sender) post(ctx context.Context, target string, body []byte, contentType string, headers map[string]string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("User-Agent", "RepoHerder")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	client := s.client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", response.StatusCode)
	}
	return nil
}

// ValidateURL accepts only absolute HTTP or HTTPS webhook URLs without user
// information.
func ValidateURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid webhook URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("webhook URL must use http or https")
	}
	if parsed.Host == "" {
		return fmt.Errorf("webhook URL has no host")
	}
	if parsed.User != nil {
		return fmt.Errorf("webhook URL must not contain a username or password")
	}
	return nil
}

// DetectFormat guesses the payload from the webhook host.
func DetectFormat(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return FormatGeneric
	}
	host := strings.ToLower(parsed.Hostname())
	switch {
	case strings.Contains(host, "discord.com"), strings.Contains(host, "discordapp.com"):
		return FormatDiscord
	case strings.Contains(host, "slack.com"):
		return FormatSlack
	case host == "ntfy.sh", strings.HasPrefix(host, "ntfy."):
		return FormatNtfy
	default:
		return FormatGeneric
	}
}

func payload(format string, settings store.NotificationSettings, event Event) ([]byte, string, map[string]string, error) {
	text := eventText(event)
	switch format {
	case FormatDiscord:
		body, err := json.Marshal(discordPayload(settings, event, text))
		return body, "application/json", nil, err
	case FormatSlack:
		message := map[string]string{"text": slackText(event, text)}
		if !settings.DisableBranding {
			message["username"] = "RepoHerder"
			message["icon_url"] = BrandIconURL
		}
		body, err := json.Marshal(message)
		return body, "application/json", nil, err
	case FormatNtfy:
		headers := map[string]string{
			"Title": "RepoHerder: " + eventTitle(event),
			"Tags":  ntfyTag(event.Type),
		}
		if !settings.DisableBranding {
			headers["Icon"] = BrandIconURL
		}
		return []byte(text), "text/plain; charset=utf-8", headers, nil
	default:
		body, err := json.Marshal(genericPayload(settings, event, text))
		return body, "application/json", nil, err
	}
}
