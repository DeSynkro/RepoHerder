package web

import (
	"testing"

	"github.com/desynkro/repoherder/internal/store"
)

func TestSortReposByCategoryThenOwnerThenName(t *testing.T) {
	repos := []store.Repo{
		{Category: "Tools", Owner: "zeta", Name: "b"},
		{Category: "", Owner: "alpha", Name: "a"},
		{Category: "Media", Owner: "beta", Name: "z"},
		{Category: "tools", Owner: "alpha", Name: "a"},
		{Category: "Tools", Owner: "alpha", Name: "b"},
	}

	sortRepos(repos)

	want := []string{
		"Media/beta/z",
		"Tools/alpha/b",
		"Tools/zeta/b",
		"tools/alpha/a",
		"/alpha/a",
	}
	for index, repo := range repos {
		got := repo.Category + "/" + repo.Owner + "/" + repo.Name
		if got != want[index] {
			t.Fatalf("repo %d = %q, want %q", index, got, want[index])
		}
	}
}

func TestCategoryNames(t *testing.T) {
	repos := []store.Repo{
		{Category: "Tools"},
		{Category: "Media"},
		{Category: "Tools"},
		{Category: ""},
	}

	got := categoryNames(repos)
	if len(got) != 2 || got[0] != "Media" || got[1] != "Tools" {
		t.Fatalf("categoryNames = %v, want [Media Tools]", got)
	}
}

func TestCanonicalCategory(t *testing.T) {
	categories := []string{"Tools", "Home Lab"}

	if got := canonicalCategory("tools", categories); got != "Tools" {
		t.Fatalf("canonicalCategory(tools) = %q, want Tools", got)
	}
	if got := canonicalCategory("home lab", categories); got != "Home Lab" {
		t.Fatalf("canonicalCategory(home lab) = %q, want Home Lab", got)
	}
	if got := canonicalCategory("New", categories); got != "New" {
		t.Fatalf("canonicalCategory(New) = %q, want New", got)
	}
}
