package hostlist

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/bkenks/hhs/internal/hidden"
	"github.com/bkenks/hhs/internal/sshconfig"
)

var testHosts = []sshconfig.Host{
	{Alias: "web", HostName: "10.0.0.1", User: "deploy"},
	{Alias: "db", HostName: "db.internal"},
}

// newTestModel returns a sized model whose connect records the aliases it is
// asked to connect to instead of running ssh. Hidden hosts are stored in a
// temporary directory.
func newTestModel(t *testing.T, hosts []sshconfig.Host) (Model, *[]string) {
	t.Helper()
	store, err := hidden.Open(filepath.Join(t.TempDir(), "hidden"))
	if err != nil {
		t.Fatal(err)
	}

	var connected []string
	m := New(hosts, store)
	m.connect = func(alias string) tea.Cmd {
		connected = append(connected, alias)
		return nil
	}
	return send(m, tea.WindowSizeMsg{Width: 80, Height: 24}), &connected
}

func send(m Model, msgs ...tea.Msg) Model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func press(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

var enter = tea.KeyPressMsg{Code: tea.KeyEnter}

// exitError runs a command that exits with the given status to obtain a
// genuine *exec.ExitError.
func exitError(t *testing.T, status string) error {
	t.Helper()
	err := exec.Command("sh", "-c", "exit "+status).Run()
	if err == nil {
		t.Fatalf("exit %s: expected an error", status)
	}
	return err
}

func TestEnterConnectsToSelectedHost(t *testing.T) {
	m, connected := newTestModel(t, testHosts)

	m = send(m, enter)
	m = send(m, press('j'), enter)

	if got := strings.Join(*connected, ","); got != "web,db" {
		t.Errorf("connected to %q, want %q", got, "web,db")
	}
}

func TestEnterWhileTypingFilterDoesNotConnect(t *testing.T) {
	m, connected := newTestModel(t, testHosts)

	m = send(m, press('/'), press('w'))
	if !m.list.SettingFilter() {
		t.Fatal("expected the list to be editing its filter")
	}

	m = send(m, enter)
	if len(*connected) != 0 {
		t.Fatalf("enter while typing the filter connected to %v", *connected)
	}
	if got := m.list.FilterState(); got != list.FilterApplied {
		t.Fatalf("filter state = %v, want the filter applied", got)
	}

	send(m, enter)
	if len(*connected) != 1 {
		t.Errorf("enter with the filter applied connected to %v, want one host", *connected)
	}
}

func TestEnterOnEmptyListDoesNothing(t *testing.T) {
	m, connected := newTestModel(t, nil)

	send(m, enter)

	if len(*connected) != 0 {
		t.Errorf("connected to %v", *connected)
	}
}

func TestSessionEndedShowsStatus(t *testing.T) {
	m, _ := newTestModel(t, testHosts)

	m = send(m, sessionEndedMsg{alias: "web", err: exitError(t, "255"), stderr: "ssh: connect to host 10.0.0.1 port 22: Connection refused"})

	if view := m.View().Content; !strings.Contains(view, "Connection refused") {
		t.Errorf("view does not show why the session failed:\n%s", view)
	}
}

func TestSessionStatus(t *testing.T) {
	tests := []struct {
		name   string
		msg    sessionEndedMsg
		want   string
		failed bool
	}{
		{
			name: "clean exit",
			msg:  sessionEndedMsg{alias: "web"},
			want: "Disconnected from web",
		},
		{
			name: "remote shell status",
			msg:  sessionEndedMsg{alias: "web", err: exitError(t, "3"), stderr: "Connection to web closed."},
			want: "Disconnected from web (exit status 3)",
		},
		{
			name:   "ssh failure with reason",
			msg:    sessionEndedMsg{alias: "web", err: exitError(t, "255"), stderr: "ssh: Could not resolve hostname web"},
			want:   "web: ssh: Could not resolve hostname web",
			failed: true,
		},
		{
			name:   "ssh failure without reason",
			msg:    sessionEndedMsg{alias: "web", err: exitError(t, "255")},
			want:   "web: ssh exited with status 255",
			failed: true,
		},
		{
			name:   "ssh could not be run",
			msg:    sessionEndedMsg{alias: "web", err: errors.New("exec: \"ssh\": executable file not found in $PATH")},
			want:   "web: exec: \"ssh\": executable file not found in $PATH",
			failed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.msg.status(); got != tt.want {
				t.Errorf("status() = %q, want %q", got, tt.want)
			}
			if got := tt.msg.failed(); got != tt.failed {
				t.Errorf("failed() = %v, want %v", got, tt.failed)
			}
		})
	}
}

func TestItemFilterValue(t *testing.T) {
	tests := []struct {
		host sshconfig.Host
		want string
	}{
		{sshconfig.Host{Alias: "bare"}, "bare"},
		{sshconfig.Host{Alias: "web", HostName: "10.0.0.1", User: "deploy", Port: "2222"}, "web 10.0.0.1 deploy"},
	}
	for _, tt := range tests {
		if got := (item{host: tt.host}).FilterValue(); got != tt.want {
			t.Errorf("FilterValue() = %q, want %q", got, tt.want)
		}
	}
}

func TestTailBuffer(t *testing.T) {
	t.Run("last non-blank line without escapes or control characters", func(t *testing.T) {
		b := &tailBuffer{limit: 4096}
		b.Write([]byte("Warning: something\r\n"))
		b.Write([]byte("\x1b[31mssh: connect\a failed\x1b[0m\r\n\r\n"))

		if got, want := b.lastLine(), "ssh: connect failed"; got != want {
			t.Errorf("lastLine() = %q, want %q", got, want)
		}
	})

	t.Run("keeps only the tail", func(t *testing.T) {
		b := &tailBuffer{limit: 8}
		b.Write([]byte("first line\n"))
		b.Write([]byte("0123456789"))

		if got, want := b.lastLine(), "23456789"; got != want {
			t.Errorf("lastLine() = %q, want %q", got, want)
		}
	})

	t.Run("empty", func(t *testing.T) {
		if got := (&tailBuffer{limit: 8}).lastLine(); got != "" {
			t.Errorf("lastLine() = %q, want empty", got)
		}
	})
}

var threeHosts = []sshconfig.Host{
	{Alias: "web", HostName: "10.0.0.1"},
	{Alias: "db", HostName: "db.internal"},
	{Alias: "cache", HostName: "cache.internal"},
}

var (
	hideSelected = press('x')
	toggleHidden = tea.KeyPressMsg{Code: 'h', Mod: tea.ModShift, Text: "H"}
)

// listed returns what the list currently shows, one "alias" or
// "alias (hidden)" entry per host.
func listed(m Model) string {
	var out []string
	for _, it := range m.list.VisibleItems() {
		entry := it.(item).host.Alias
		if it.(item).hidden {
			entry += " (hidden)"
		}
		out = append(out, entry)
	}
	return strings.Join(out, ",")
}

func selectedAlias(m Model) string {
	selected, ok := m.list.SelectedItem().(item)
	if !ok {
		return ""
	}
	return selected.host.Alias
}

func wantListed(t *testing.T, m Model, want string) {
	t.Helper()
	if got := listed(m); got != want {
		t.Errorf("listed = %q, want %q", got, want)
	}
}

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
