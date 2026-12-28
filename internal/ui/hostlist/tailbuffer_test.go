package hostlist

import "testing"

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
