package hidden

import (
	"os"
	"path/filepath"
	"testing"
)

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s
}

func set(t *testing.T, s *Store, alias string, hide bool) {
	t.Helper()
	if err := s.Set(alias, hide); err != nil {
		t.Fatalf("Set(%q, %v): %v", alias, hide, err)
	}
}

func TestMissingFileIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hhs", "hidden")

	s := open(t, path)

	if s.Contains("web") {
		t.Error("empty store reports web as hidden")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("opening the store created the file")
	}
}

func TestSetPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hhs", "hidden")

	s := open(t, path)
	set(t, s, "web", true)
	set(t, s, "db", true)
	set(t, s, "web", true) // already hidden
	set(t, s, "cache", true)
	set(t, s, "cache", false)
	set(t, s, "never-hidden", false)

	if !s.Contains("web") || !s.Contains("db") || s.Contains("cache") {
		t.Errorf("after Set: web=%v db=%v cache=%v", s.Contains("web"), s.Contains("db"), s.Contains("cache"))
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "db\nweb\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}

	reopened := open(t, path)
	if !reopened.Contains("web") || !reopened.Contains("db") || reopened.Contains("cache") {
		t.Error("reopened store does not match what was saved")
	}

	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".hidden-*"))
	if len(leftovers) != 0 {
		t.Errorf("temporary files left behind: %v", leftovers)
	}
}

func TestOpenIgnoresCommentsAndBlankLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hidden")
	if err := os.WriteFile(path, []byte("# hosts I never use\n\n  web  \r\ndb\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := open(t, path)

	if !s.Contains("web") || !s.Contains("db") {
		t.Errorf("web=%v db=%v, want both hidden", s.Contains("web"), s.Contains("db"))
	}
	if s.Contains("# hosts I never use") {
		t.Error("comment was read as a host")
	}
}

func TestFailedSaveLeavesSetUnchanged(t *testing.T) {
	dir := t.TempDir()
	// A regular file where the store's directory should be makes saving fail.
	blocker := filepath.Join(dir, "hhs")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	s := open(t, filepath.Join(dir, "missing", "hidden"))
	s.path = filepath.Join(blocker, "hidden")

	if err := s.Set("web", true); err == nil {
		t.Fatal("Set succeeded, want an error")
	}
	if s.Contains("web") {
		t.Error("web is hidden even though saving failed")
	}
}

func TestDefaultPath(t *testing.T) {
	t.Run("XDG_CONFIG_HOME", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "/xdg")
		got, err := DefaultPath()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join("/xdg", "hhs", "hidden"); got != want {
			t.Errorf("DefaultPath() = %q, want %q", got, want)
		}
	})

	t.Run("falls back to ~/.config", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "/home/someone")
		got, err := DefaultPath()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join("/home/someone", ".config", "hhs", "hidden"); got != want {
			t.Errorf("DefaultPath() = %q, want %q", got, want)
		}
	})
}
