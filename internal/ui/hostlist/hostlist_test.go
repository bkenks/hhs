package hostlist

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/bkenks/hhs/internal/sshconfig"
)

var testHosts = []sshconfig.Host{
	{Alias: "web", HostName: "10.0.0.1", User: "deploy"},
	{Alias: "db", HostName: "db.internal"},
}

// newTestModel returns a sized model whose connect records the aliases it is
// asked to connect to instead of running ssh.
func newTestModel(hosts []sshconfig.Host) (Model, *[]string) {
	var connected []string
	m := New(hosts)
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
	m, connected := newTestModel(testHosts)

	m = send(m, enter)
	m = send(m, press('j'), enter)

	if got := strings.Join(*connected, ","); got != "web,db" {
		t.Errorf("connected to %q, want %q", got, "web,db")
	}
}

func TestEnterWhileTypingFilterDoesNotConnect(t *testing.T) {
	m, connected := newTestModel(testHosts)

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
	m, connected := newTestModel(nil)

	send(m, enter)

	if len(*connected) != 0 {
		t.Errorf("connected to %v", *connected)
	}
}

func TestSessionEndedShowsStatus(t *testing.T) {
	m, _ := newTestModel(testHosts)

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
