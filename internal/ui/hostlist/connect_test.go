package hostlist

import (
	"errors"
	"testing"
)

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
