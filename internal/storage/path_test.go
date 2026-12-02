package storage_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/desynkro/repoherder/internal/storage"
)

func TestSafeJoinBuildsPath(t *testing.T) {
	root := t.TempDir()

	got, err := storage.SafeJoin(root, "owner", "repo")
	if err != nil {
		t.Fatalf("SafeJoin returned error: %v", err)
	}
	want := filepath.Join(root, "owner", "repo")
	if got != want {
		t.Fatalf("SafeJoin = %q, want %q", got, want)
	}
}

func TestSafeJoinCategory(t *testing.T) {
	root := t.TempDir()

	got, err := storage.SafeJoinCategory(root, "Tools", "owner", "repo")
	if err != nil {
		t.Fatalf("SafeJoinCategory returned error: %v", err)
	}
	want := filepath.Join(root, "Tools", "owner", "repo")
	if got != want {
		t.Fatalf("SafeJoinCategory = %q, want %q", got, want)
	}

	empty, err := storage.SafeJoinCategory(root, "", "owner", "repo")
	if err != nil {
		t.Fatalf("SafeJoinCategory with empty category returned error: %v", err)
	}
	if empty != filepath.Join(root, "owner", "repo") {
		t.Fatalf("empty category path = %q", empty)
	}
}

func TestSafeSubdir(t *testing.T) {
	root := t.TempDir()

	got, err := storage.SafeSubdir(root, "My Game/Mods")
	if err != nil {
		t.Fatalf("SafeSubdir returned error: %v", err)
	}
	if got != filepath.Join(root, "My Game", "Mods") {
		t.Fatalf("SafeSubdir = %q", got)
	}

	empty, err := storage.SafeSubdir(root, "")
	if err != nil || empty != root {
		t.Fatalf("SafeSubdir(empty) = %q, %v", empty, err)
	}
}

func TestSafeSubdirRejectsUnsafePaths(t *testing.T) {
	root := t.TempDir()
	bad := []string{"..", "../x", "a/../../b", "/absolute", `a\..\b`, ".hidden", "a//b", "a/./b"}
	for _, subdir := range bad {
		t.Run(subdir, func(t *testing.T) {
			if got, err := storage.SafeSubdir(root, subdir); err == nil {
				t.Fatalf("SafeSubdir(%q) = %q, want error", subdir, got)
			}
		})
	}
}

func TestSafeSubdirRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if got, err := storage.SafeSubdir(root, "linked"); err == nil {
		t.Fatalf("SafeSubdir followed symlink to %q", got)
	}
}

func TestSafeJoinLayoutFlat(t *testing.T) {
	root := t.TempDir()

	plain, err := storage.SafeJoinLayout(root, "", "owner", "repo", true)
	if err != nil {
		t.Fatalf("SafeJoinLayout returned error: %v", err)
	}
	if plain != filepath.Join(root, "repo") {
		t.Fatalf("flat path = %q", plain)
	}

	categorized, err := storage.SafeJoinLayout(root, "Tools", "owner", "repo", true)
	if err != nil {
		t.Fatalf("SafeJoinLayout returned error: %v", err)
	}
	if categorized != filepath.Join(root, "Tools", "repo") {
		t.Fatalf("flat category path = %q", categorized)
	}
}

func TestSafeJoinCategoryRejectsBadCategories(t *testing.T) {
	root := t.TempDir()

	bad := []string{
		".",
		"..",
		"../escape",
		"a/b",
		`a\b`,
		".hidden",
		"bad\x00category",
		"bad:category",
	}

	for _, category := range bad {
		t.Run(category, func(t *testing.T) {
			if got, err := storage.SafeJoinCategory(root, category, "owner", "repo"); err == nil {
				t.Fatalf("SafeJoinCategory(%q) = %q, want error", category, got)
			}
		})
	}
}

func TestSafeJoinRejectsBadComponents(t *testing.T) {
	root := t.TempDir()

	cases := []struct {
		name  string
		owner string
		repo  string
	}{
		{"empty owner", "", "repo"},
		{"empty repo", "owner", ""},
		{"dot owner", ".", "repo"},
		{"dot repo", "owner", "."},
		{"dotdot owner", "..", "repo"},
		{"dotdot repo", "owner", ".."},
		{"slash in repo", "owner", "a/b"},
		{"backslash in repo", "owner", `a\b`},
		{"leading dot", ".owner", "repo"},
		{"leading dash repo", "owner", "-repo"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := storage.SafeJoin(root, tc.owner, tc.repo); err == nil {
				t.Fatalf("SafeJoin(%q, %q) = %q, want error", tc.owner, tc.repo, got)
			}
		})
	}
}

func TestSafeJoinRejectsSymlinkComponent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	if err := os.Symlink(outside, filepath.Join(root, "owner")); err != nil {
		t.Fatal(err)
	}

	if got, err := storage.SafeJoin(root, "owner", "repo"); err == nil {
		t.Fatalf("SafeJoin followed a symlink to %q, want error", got)
	}
}

func TestCheckDestination(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "repo")

	if err := storage.CheckDestination(path); err != nil {
		t.Fatalf("CheckDestination on a missing path returned error: %v", err)
	}

	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := storage.CheckDestination(path); err == nil {
		t.Fatal("CheckDestination accepted an existing file")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), path); err != nil {
		t.Fatal(err)
	}
	if err := storage.CheckDestination(path); err == nil {
		t.Fatal("CheckDestination accepted an existing symlink")
	}
}
