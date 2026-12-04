// Package notify sends repository events to a user-configured webhook.
package notify

import "time"

const (
	EventUpdated  = "updated"
	EventDiverged = "diverged"
	EventRepaired = "repaired"
	EventError    = "error"
)

// Event is one repository state change.
type Event struct {
	Type    string
	RepoID  string
	Owner   string
	Name    string
	URL     string
	Branch  string
	Commit  string
	Status  string
	Message string
	Time    time.Time
}

// Notifier accepts events without blocking the caller.
type Notifier interface {
	Notify(Event)
}
