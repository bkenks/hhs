package hostlist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/bkenks/hhs/internal/hidden"
)

func TestHideRemovesHostAndPersists(t *testing.T) {
	m, _ := newTestModel(t, threeHosts)

	m = send(m, press('j'), hideSelected)

	wantListed(t, m, "web,cache")
	if got := selectedAlias(m); got != "cache" {
		t.Errorf("selected %q after hiding db, want the next host", got)
	}
	if !m.hidden.Contains("db") {
		t.Error("db was not recorded as hidden")
	}
	if view := m.View().Content; !strings.Contains(view, "db hidden") {
		t.Errorf("view does not confirm the host was hidden:\n%s", view)
	}

	// A fresh model over the same store starts with the host hidden.
	restarted := New(threeHosts, m.hidden)
	wantListed(t, restarted, "web,cache")
}

func TestHidingLastHostKeepsSelectionInRange(t *testing.T) {
	m, _ := newTestModel(t, threeHosts)

	m = send(m, press('j'), press('j'), hideSelected)

	wantListed(t, m, "web,db")
	if got := selectedAlias(m); got != "db" {
		t.Errorf("selected %q, want db", got)
	}

	m = send(m, hideSelected, hideSelected)
	wantListed(t, m, "")
	if view := m.View().Content; !strings.Contains(view, "show hidden (3)") {
		t.Errorf("empty list does not say how to show hidden hosts:\n%s", view)
	}
}

func TestShowHiddenAndUnhide(t *testing.T) {
	m, connected := newTestModel(t, threeHosts)
	m = send(m, press('j'), hideSelected) // hide db; cache is selected

	m = send(m, toggleHidden)
	wantListed(t, m, "web,db (hidden),cache")
	if got := selectedAlias(m); got != "cache" {
		t.Errorf("selected %q after showing hidden hosts, want the selection kept on cache", got)
	}
	if view := m.View().Content; !strings.Contains(view, "showing hidden") || !strings.Contains(view, "db.internal (hidden)") {
		t.Errorf("view does not mark hidden hosts:\n%s", view)
	}

	// A hidden host can still be connected to while it is shown.
	m = send(m, press('k'), enter)
	if got := strings.Join(*connected, ","); got != "db" {
		t.Errorf("connected to %q, want db", got)
	}

	m = send(m, hideSelected)
	wantListed(t, m, "web,db,cache")
	if m.hidden.Contains("db") {
		t.Error("db is still recorded as hidden")
	}

	// Hiding while hidden hosts are shown marks the host instead of
	// removing it.
	m = send(m, hideSelected)
	wantListed(t, m, "web,db (hidden),cache")

	m = send(m, toggleHidden)
	wantListed(t, m, "web,cache")
	if got := m.list.Title; got != title {
		t.Errorf("title = %q, want %q", got, title)
	}
}

func TestShowHiddenWithNothingHiddenDoesNothing(t *testing.T) {
	m, _ := newTestModel(t, threeHosts)

	m = send(m, toggleHidden)

	if m.showHidden {
		t.Error("switched to showing hidden hosts with none hidden")
	}
	wantListed(t, m, "web,db,cache")
}

func TestHideKeysTypeIntoFilter(t *testing.T) {
	m, _ := newTestModel(t, threeHosts)

	m = send(m, press('/'), hideSelected, toggleHidden)

	if got := m.list.FilterInput.Value(); got != "xH" {
		t.Errorf("filter input = %q, want the keys typed into it", got)
	}
	if m.hidden.Contains("web") || m.showHidden {
		t.Error("keys typed into the filter acted on the list")
	}
}

func TestHideWithFilterApplied(t *testing.T) {
	m, _ := newTestModel(t, threeHosts)
	m.list.SetFilterText("internal")
	wantListed(t, m, "db,cache")

	m = send(m, hideSelected)

	wantListed(t, m, "cache")
	if !m.hidden.Contains("db") {
		t.Error("db was not recorded as hidden")
	}
	if got := m.list.FilterState(); got != list.FilterApplied {
		t.Errorf("filter state = %v, want the filter kept", got)
	}
	if got := len(m.list.Items()); got != 2 {
		t.Errorf("%d hosts behind the filter, want 2", got)
	}
}

func TestHideFailureKeepsHost(t *testing.T) {
	// The store cannot save into a directory it may not write to.
	dir := filepath.Join(t.TempDir(), "readonly")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	store, err := hidden.Open(filepath.Join(dir, "hidden"))
	if err != nil {
		t.Fatal(err)
	}
	m := send(New(threeHosts, store), tea.WindowSizeMsg{Width: 120, Height: 24})

	m = send(m, hideSelected)

	wantListed(t, m, "web,db,cache")
	if store.Contains("web") {
		t.Error("web is recorded as hidden even though saving failed")
	}
	if view := m.View().Content; !strings.Contains(view, "Could not hide web") {
		t.Errorf("view does not report the failure:\n%s", view)
	}
}
