package hostlist

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
)

// sshFailure is the exit status ssh itself uses when it fails; any other
// status is that of the remote command or shell.
const sshFailure = 255

// sessionEndedMsg reports that an ssh session has finished and the terminal
// is back under the program's control.
type sessionEndedMsg struct {
	alias string
	err   error

	// stderr is the last line ssh wrote to stderr. That output scrolls away
	// when the list retakes the screen, so it is kept to explain a failure.
	stderr string
}

// connect suspends the program and runs ssh against alias in the terminal.
//
// The alias, not a resolved address, is passed along so that ssh applies the
// complete configuration for it.
func connect(alias string) tea.Cmd {
	stderr := &tailBuffer{limit: 4096}

	c := exec.Command("ssh", "--", alias)
	c.Stderr = io.MultiWriter(os.Stderr, stderr)
	// Capturing stderr goes through a pipe. Don't let a process that outlives
	// ssh while holding that pipe open keep us from returning to the list.
	c.WaitDelay = time.Second

	return tea.ExecProcess(c, func(err error) tea.Msg {
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil
		}
		return sessionEndedMsg{alias: alias, err: err, stderr: stderr.lastLine()}
	})
}

// failed reports whether ssh could not establish or keep the session, as
// opposed to the session ending on its own terms.
func (m sessionEndedMsg) failed() bool {
	if m.err == nil {
		return false
	}
	if exit, ok := errors.AsType[*exec.ExitError](m.err); ok {
		return exit.ExitCode() == sshFailure
	}
	return true // ssh could not be run at all
}

// status describes how the session ended, for display in the list.
func (m sessionEndedMsg) status() string {
	if m.err == nil {
		return "Disconnected from " + m.alias
	}

	exit, ok := errors.AsType[*exec.ExitError](m.err)
	if !ok {
		return fmt.Sprintf("%s: %v", m.alias, m.err)
	}
	if !m.failed() {
		// A non-zero status from the remote shell is unremarkable: it is
		// just the status of the last command run in the session.
		return fmt.Sprintf("Disconnected from %s (exit status %d)", m.alias, exit.ExitCode())
	}
	if m.stderr != "" {
		return fmt.Sprintf("%s: %s", m.alias, m.stderr)
	}
	return fmt.Sprintf("%s: ssh exited with status %d", m.alias, exit.ExitCode())
}
