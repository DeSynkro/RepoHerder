package giturl_test

import (
	"testing"

	"github.com/desynkro/repoherder/internal/giturl"
)

func TestParseGitHubURLs(t *testing.T) {
	allowed := []string{"github.com", "www.github.com"}

	cases := []struct {
		name  string
		input string
		url   string
		owner string
		repo  string
	}{
		{"plain", "https://github.com/owner/repo", "https://github.com/owner/repo", "owner", "repo"},
		{"dot git", "https://github.com/owner/repo.git", "https://github.com/owner/repo", "owner", "repo"},
		{"trailing slash", "https://github.com/owner/repo/", "https://github.com/owner/repo", "owner", "repo"},
		{"dot git and slash", "https://github.com/owner/repo.git/", "https://github.com/owner/repo", "owner", "repo"},
		{"www host", "https://www.github.com/owner/repo", "https://github.com/owner/repo", "owner", "repo"},
		{"no scheme", "github.com/owner/repo", "https://github.com/owner/repo", "owner", "repo"},
		{"whitespace", "  https://github.com/owner/repo  ", "https://github.com/owner/repo", "owner", "repo"},
		{"dashes and dots", "https://github.com/my-org/my.repo_name", "https://github.com/my-org/my.repo_name", "my-org", "my.repo_name"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := giturl.Parse(tc.input, allowed)
			if err != nil {
				t.Fatalf("Parse(%q) returned error: %v", tc.input, err)
			}
			if got.URL != tc.url || got.Owner != tc.owner || got.Name != tc.repo {
				t.Fatalf("Parse(%q) = %+v, want URL=%q owner=%q name=%q", tc.input, got, tc.url, tc.owner, tc.repo)
			}
			if got.Host != "github.com" {
				t.Fatalf("Parse(%q) host = %q, want github.com", tc.input, got.Host)
			}
		})
	}
}

func TestRejectsUnsafeURLs(t *testing.T) {
	allowed := []string{"github.com", "www.github.com"}

	bad := []string{
		"",
		"http://github.com/owner/repo",
		"https://gitlab.com/owner/repo",
		"https://github.com/owner/repo/tree/main",
		"https://github.com/owner/repo?tab=readme",
		"https://github.com/owner/repo#readme",
		"https://user@github.com/owner/repo",
		"https://user:pass@github.com/owner/repo",
		"https://github.com:443/owner/repo",
		"https://github.com/../repo",
		"https://github.com/owner/..",
		"https://github.com/owner/.",
		"https://github.com/owner",
		"https://github.com/owner/repo%2Fextra",
		"https://github.com/owner/repo%00",
		"https://github.com./owner/repo",
		"file:///tmp/repo",
		"git@github.com:owner/repo.git",
		"ssh://git@github.com/owner/repo",
		"git://github.com/owner/repo",
		"https://github.com/-owner/repo",
		"https://github.com/owner/-repo",
		"https://github.com/owner/repo\n",
	}

	for _, input := range bad {
		t.Run(input, func(t *testing.T) {
			if got, err := giturl.Parse(input, allowed); err == nil {
				t.Fatalf("Parse(%q) succeeded with %+v, want error", input, got)
			}
		})
	}
}

func TestHonorsAllowedHosts(t *testing.T) {
	if _, err := giturl.Parse("https://github.com/owner/repo", []string{"git.example.com"}); err == nil {
		t.Fatal("Parse accepted github.com when it was not in the allowlist")
	}

	got, err := giturl.Parse("https://git.example.com/owner/repo", []string{"git.example.com"})
	if err != nil {
		t.Fatalf("Parse rejected an allowed host: %v", err)
	}
	if got.Host != "git.example.com" {
		t.Fatalf("host = %q, want git.example.com", got.Host)
	}
}
