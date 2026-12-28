package hostlist

import (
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

var threeHosts = []sshconfig.Host{
	{Alias: "web", HostName: "10.0.0.1"},
	{Alias: "db", HostName: "db.internal"},
	{Alias: "cache", HostName: "cache.internal"},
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

var (
	enter        = tea.KeyPressMsg{Code: tea.KeyEnter}
	hideSelected = press('x')
	toggleHidden = tea.KeyPressMsg{Code: 'h', Mod: tea.ModShift, Text: "H"}
)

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
