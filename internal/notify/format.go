package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/desynkro/repoherder/internal/store"
)

func (s *Sender) timeNow() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func eventTitle(event Event) string {
	if event.Owner == "" && event.Name == "" {
		return "RepoHerder"
	}
	if event.Owner == "" {
		return event.Name
	}
	if event.Name == "" {
		return event.Owner
	}
	return event.Owner + "/" + event.Name
}

func eventText(event Event) string {
	title := eventTitle(event)
	switch event.Type {
	case EventUpdated:
		if event.Branch != "" {
			return fmt.Sprintf("%s updated to %s on %s.", title, shortCommit(event.Commit), event.Branch)
		}
		return fmt.Sprintf("%s updated to %s.", title, shortCommit(event.Commit))
	case EventDiverged:
		return fmt.Sprintf("%s diverged from the remote. Repair is available.", title)
	case EventRepaired:
		return fmt.Sprintf("%s was repaired. A timestamped backup was kept.", title)
	case EventError:
		if strings.TrimSpace(event.Message) != "" {
			return fmt.Sprintf("%s check failed: %s", title, event.Message)
		}
		return fmt.Sprintf("%s check failed.", title)
	default:
		return "This is a test notification from RepoHerder."
	}
}

func shortCommit(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	if commit == "" {
		return "an unknown commit"
	}
	return commit
}

func eventLabel(eventType string) string {
	switch eventType {
	case EventUpdated:
		return "Updated"
	case EventDiverged:
		return "Diverged"
	case EventRepaired:
		return "Repaired"
	case EventError:
		return "Error"
	default:
		return "Test"
	}
}

func eventColor(eventType string) int {
	switch eventType {
	case EventUpdated:
		return 0x3ba55d
	case EventDiverged:
		return 0xfaa61a
	case EventRepaired:
		return 0x5865f2
	case EventError:
		return 0xed4245
	default:
		return 0x5865f2
	}
}

func ntfyTag(eventType string) string {
	switch eventType {
	case EventUpdated:
		return "white_check_mark"
	case EventDiverged:
		return "warning"
	case EventRepaired:
		return "hammer_and_wrench"
	case EventError:
		return "x"
	default:
		return "test_tube"
	}
}

type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordEmbed struct {
	Title       string         `json:"title"`
	Description string         `json:"description"`
	URL         string         `json:"url,omitempty"`
	Color       int            `json:"color"`
	Fields      []discordField `json:"fields,omitempty"`
	Timestamp   string         `json:"timestamp"`
}

type discordMessage struct {
	Username  string         `json:"username,omitempty"`
	AvatarURL string         `json:"avatar_url,omitempty"`
	Embeds    []discordEmbed `json:"embeds"`
}

func discordPayload(settings store.NotificationSettings, event Event, text string) discordMessage {
	fields := []discordField{{Name: "Event", Value: eventLabel(event.Type), Inline: true}}
	if event.Status != "" && event.Type != "test" {
		fields = append(fields, discordField{Name: "Status", Value: event.Status, Inline: true})
	}
	if event.Branch != "" {
		fields = append(fields, discordField{Name: "Branch", Value: event.Branch, Inline: true})
	}
	if event.Commit != "" {
		fields = append(fields, discordField{Name: "Commit", Value: "`" + shortCommit(event.Commit) + "`", Inline: true})
	}
	message := discordMessage{
		Embeds: []discordEmbed{{
			Title:       eventTitle(event),
			Description: text,
			URL:         event.URL,
			Color:       eventColor(event.Type),
			Fields:      fields,
			Timestamp:   event.Time.UTC().Format(time.RFC3339),
		}},
	}
	if !settings.DisableBranding {
		message.Username = "RepoHerder"
		message.AvatarURL = BrandIconURL
	}
	return message
}

func slackText(event Event, text string) string {
	if event.URL != "" {
		return text + "\n<" + event.URL + "|View repository>"
	}
	return text
}

type genericRepository struct {
	ID     string `json:"id,omitempty"`
	Owner  string `json:"owner,omitempty"`
	Name   string `json:"name,omitempty"`
	URL    string `json:"url,omitempty"`
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit,omitempty"`
}

type genericMessage struct {
	Event      string            `json:"event"`
	Title      string            `json:"title"`
	Text       string            `json:"text"`
	Source     string            `json:"source,omitempty"`
	Icon       string            `json:"icon,omitempty"`
	Repository genericRepository `json:"repository"`
	Status     string            `json:"status,omitempty"`
	Message    string            `json:"message,omitempty"`
	Time       string            `json:"time"`
}

func genericPayload(settings store.NotificationSettings, event Event, text string) genericMessage {
	message := genericMessage{
		Event: event.Type,
		Title: eventTitle(event),
		Text:  text,
		Repository: genericRepository{
			ID:     event.RepoID,
			Owner:  event.Owner,
			Name:   event.Name,
			URL:    event.URL,
			Branch: event.Branch,
			Commit: event.Commit,
		},
		Status:  event.Status,
		Message: event.Message,
		Time:    event.Time.UTC().Format(time.RFC3339),
	}
	if !settings.DisableBranding {
		message.Source = "RepoHerder"
		message.Icon = BrandIconURL
	}
	return message
}
