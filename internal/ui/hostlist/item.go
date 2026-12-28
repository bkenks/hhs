package hostlist

import (
	"strings"

	"github.com/bkenks/hhs/internal/sshconfig"
)

// item adapts a host to the list's default delegate.
type item struct {
	host   sshconfig.Host
	hidden bool
}

func (i item) Title() string { return i.host.Alias }

func (i item) Description() string {
	if i.hidden {
		return i.host.Target() + " (hidden)"
	}
	return i.host.Target()
}

// FilterValue starts with the alias so that the list's match highlighting,
// which is applied to the title, lines up.
func (i item) FilterValue() string {
	parts := []string{i.host.Alias}
	if i.host.HostName != "" {
		parts = append(parts, i.host.HostName)
	}
	if i.host.User != "" {
		parts = append(parts, i.host.User)
	}
	return strings.Join(parts, " ")
}
