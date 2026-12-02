package web

import (
	"sort"
	"strings"

	"github.com/desynkro/repoherder/internal/store"
)

// sortRepos keeps the dashboard in the same order as the folders: category,
// owner, repository. Uncategorised repositories come last.
func sortRepos(repos []store.Repo) {
	sort.SliceStable(repos, func(i, j int) bool {
		left := repos[i]
		right := repos[j]

		leftCategory := strings.ToLower(left.Category)
		rightCategory := strings.ToLower(right.Category)
		if leftCategory == "" && rightCategory != "" {
			return false
		}
		if leftCategory != "" && rightCategory == "" {
			return true
		}
		if leftCategory != rightCategory {
			return leftCategory < rightCategory
		}
		if left.Category != right.Category {
			return left.Category < right.Category
		}

		leftOwner := strings.ToLower(left.Owner)
		rightOwner := strings.ToLower(right.Owner)
		if leftOwner != rightOwner {
			return leftOwner < rightOwner
		}
		if left.Owner != right.Owner {
			return left.Owner < right.Owner
		}

		leftName := strings.ToLower(left.Name)
		rightName := strings.ToLower(right.Name)
		if leftName != rightName {
			return leftName < rightName
		}
		return left.Name < right.Name
	})
}

// categoryNames returns the unique, sorted categories currently in use.
func categoryNames(repos []store.Repo) []string {
	seen := make(map[string]string)
	for _, repo := range repos {
		category := strings.TrimSpace(repo.Category)
		if category == "" {
			continue
		}
		key := strings.ToLower(category)
		if _, ok := seen[key]; !ok {
			seen[key] = category
		}
	}

	names := make([]string, 0, len(seen))
	for _, category := range seen {
		names = append(names, category)
	}
	sort.Slice(names, func(i, j int) bool {
		left := strings.ToLower(names[i])
		right := strings.ToLower(names[j])
		if left != right {
			return left < right
		}
		return names[i] < names[j]
	})
	return names
}

// canonicalCategory reuses the existing spelling when the user types a
// category that only differs by case.
func canonicalCategory(input string, categories []string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	for _, category := range categories {
		if strings.EqualFold(category, input) {
			return category
		}
	}
	return input
}
