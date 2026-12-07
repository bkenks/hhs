// Package hidden remembers which ssh hosts the user has chosen to hide.
//
// The set is kept in a plain text file with one host alias per line, so it
// can be read, edited or synced by hand. Blank lines and lines starting with
// "#" are ignored when reading; the file is rewritten whenever the set
// changes.
package hidden

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Store is the persisted set of hidden host aliases.
type Store struct {
	path    string
	aliases map[string]struct{}
}

// DefaultPath returns where the hidden hosts are kept:
// $XDG_CONFIG_HOME/hhs/hidden, or ~/.config/hhs/hidden.
func DefaultPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate home directory: %w", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "hhs", "hidden"), nil
}

// Open loads the hidden hosts stored at path. A file that does not exist yet
// is an empty set; it is created the first time a host is hidden.
func Open(path string) (*Store, error) {
	s := &Store{path: path, aliases: map[string]struct{}{}}

	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		alias := strings.TrimSpace(scanner.Text())
		if alias == "" || strings.HasPrefix(alias, "#") {
			continue
		}
		s.aliases[alias] = struct{}{}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Contains reports whether alias is hidden.
func (s *Store) Contains(alias string) bool {
	_, ok := s.aliases[alias]
	return ok
}

// Set hides or unhides alias and saves the change. If saving fails the set
// is left as it was.
func (s *Store) Set(alias string, hide bool) error {
	if s.Contains(alias) == hide {
		return nil
	}

	s.toggle(alias)
	if err := s.save(); err != nil {
		s.toggle(alias)
		return err
	}
	return nil
}

func (s *Store) toggle(alias string) {
	if s.Contains(alias) {
		delete(s.aliases, alias)
	} else {
		s.aliases[alias] = struct{}{}
	}
}

// save replaces the file in one step so that a failed write cannot leave a
// truncated list behind.
func (s *Store) save() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".hidden-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed

	var content strings.Builder
	for _, alias := range slices.Sorted(maps.Keys(s.aliases)) {
		content.WriteString(alias)
		content.WriteByte('\n')
	}
	if _, err := tmp.WriteString(content.String()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
