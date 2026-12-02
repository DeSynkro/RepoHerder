// Package storage contains the path rules for local checkouts. Keeping these
// rules in one place makes it harder for a URL or a state file to point a
// clone outside a directory the operator mounted.
package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var componentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// SafeJoin builds the checkout path for a repository and verifies that it stays
// below root. Existing symlink components are rejected so a link cannot move
// the clone somewhere else.
func SafeJoin(root, owner, name string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", fmt.Errorf("storage root is empty")
	}
	if !validComponent(owner) || !validComponent(name) {
		return "", fmt.Errorf("invalid repository owner or name")
	}

	root, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve storage root: %w", err)
	}
	root = filepath.Clean(root)

	destination := filepath.Join(root, owner, name)
	relative, err := filepath.Rel(root, destination)
	if err != nil {
		return "", fmt.Errorf("check destination: %w", err)
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("destination escapes the storage root")
	}

	// The destination may not exist yet, so walk only the components that do.
	// A symlink anywhere between the root and the destination is a red flag.
	current := root
	if info, statErr := os.Lstat(current); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("storage root is a symlink")
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return "", fmt.Errorf("inspect storage root: %w", statErr)
	}

	for _, part := range strings.Split(relative, string(os.PathSeparator)) {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, fs.ErrNotExist) {
			break
		}
		if statErr != nil {
			return "", fmt.Errorf("inspect destination: %w", statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("destination contains a symlink: %s", current)
		}
	}

	return destination, nil
}

// CheckDestination rejects anything already present at path. RepoHerder never
// adopts or overwrites an existing directory.
func CheckDestination(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("destination is a symlink: %s", path)
		}
		return fmt.Errorf("destination already exists: %s", path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("inspect destination: %w", err)
}

func validComponent(value string) bool {
	return value != "." && value != ".." && len(value) <= 100 && componentPattern.MatchString(value)
}
