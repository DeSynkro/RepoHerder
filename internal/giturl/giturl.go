// Package giturl parses and normalizes repository links before they are used
// for a clone. It is deliberately strict: only HTTPS links to an allowed host
// are accepted, and only a plain owner/repository path.
package giturl

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// RepoRef is the normalized form of a repository link.
type RepoRef struct {
	Host  string
	Owner string
	Name  string
	URL   string
}

// componentPattern matches the characters GitHub uses for owners and
// repository names. Starting with an alphanumeric character also rules out
// names such as "." and "-repo".
var componentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// Parse accepts a GitHub-style repository link and returns its canonical form.
//
// Accepted examples:
//
//	https://github.com/owner/repo
//	https://github.com/owner/repo.git
//	https://www.github.com/owner/repo/
//	github.com/owner/repo
//
// Everything else is rejected, including SSH links, other hosts, ports,
// query strings, fragments, user info and paths with additional segments.
func Parse(raw string, allowedHosts []string) (RepoRef, error) {
	if strings.ContainsAny(raw, "\r\n\t") {
		return RepoRef{}, fmt.Errorf("repository URL contains control characters")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return RepoRef{}, fmt.Errorf("repository URL is empty")
	}
	if len(allowedHosts) == 0 {
		allowedHosts = []string{"github.com", "www.github.com"}
	}

	// Be forgiving when someone pastes "github.com/owner/repo" instead of a
	// full URL, but never infer a scheme other than HTTPS.
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return RepoRef{}, fmt.Errorf("invalid repository URL: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return RepoRef{}, fmt.Errorf("repository URL must use HTTPS")
	}
	if parsed.User != nil {
		return RepoRef{}, fmt.Errorf("repository URL must not contain user information")
	}
	if parsed.Port() != "" {
		return RepoRef{}, fmt.Errorf("repository URL must not contain a port")
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return RepoRef{}, fmt.Errorf("repository URL must not contain a query or fragment")
	}

	host := strings.ToLower(parsed.Hostname())
	if !hostAllowed(host, allowedHosts) {
		return RepoRef{}, fmt.Errorf("repository host %q is not allowed", host)
	}
	// www.github.com and github.com point at the same place. Use the short
	// form so the same repository cannot be added twice under two hosts.
	if host == "www.github.com" && hostAllowed("github.com", allowedHosts) {
		host = "github.com"
	}

	path := strings.Trim(parsed.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return RepoRef{}, fmt.Errorf("repository URL must point to an owner and a repository")
	}

	owner := parts[0]
	name := strings.TrimSuffix(parts[1], ".git")
	if !validComponent(owner) || !validComponent(name) {
		return RepoRef{}, fmt.Errorf("repository owner or name is invalid")
	}

	return RepoRef{
		Host:  host,
		Owner: owner,
		Name:  name,
		URL:   "https://" + host + "/" + owner + "/" + name,
	}, nil
}

func validComponent(value string) bool {
	return value != "." && value != ".." && len(value) <= 100 && componentPattern.MatchString(value)
}

func hostAllowed(host string, allowedHosts []string) bool {
	for _, allowed := range allowedHosts {
		if strings.EqualFold(strings.TrimSpace(allowed), host) {
			return true
		}
	}
	return false
}
