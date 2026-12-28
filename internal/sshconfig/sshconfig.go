// Package sshconfig lists the hosts defined in an OpenSSH client config.
//
// It is deliberately not a full ssh_config implementation: it only understands
// enough of the format to enumerate concrete Host aliases, following Include
// directives along the way. Connecting is left to ssh itself, which resolves
// the alias against the complete configuration.
//
// Known limitations: Include paths support "~" and ${ENV} expansion but not
// percent tokens, and the HostName/User/Port reported for a host are the
// values written in its own Host blocks, not the effective values after
// wildcard and Match blocks are applied.
package sshconfig

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
)

// Host is a concrete (non-wildcard) alias from a Host line.
type Host struct {
	Alias    string
	HostName string
	User     string
	Port     string

	// Source and Line locate the Host line that first declared the alias.
	Source string
	Line   int
}

// Target describes where the alias points, in [user@]host[:port] form.
func (h Host) Target() string {
	target := h.HostName
	if target == "" {
		target = h.Alias
	}
	if h.User != "" {
		target = h.User + "@" + target
	}
	if h.Port != "" {
		target += ":" + h.Port
	}
	return target
}

// Load lists the hosts in the current user's ~/.ssh/config.
func Load() ([]Host, error) {
	home, err := homeDir()
	if err != nil {
		return nil, err
	}
	return LoadFrom(filepath.Join(home, ".ssh", "config"), home)
}

// LoadFrom lists the hosts in the config at path. As with a user config in
// ssh, "~" and relative Include paths are resolved against home and
// home/.ssh respectively.
//
// Hosts are returned in the order they are first declared. A missing config
// file is an error; missing included files are skipped, as ssh does.
func LoadFrom(path, home string) ([]Host, error) {
	l := &loader{home: home, byAlias: map[string]*Host{}}
	if err := l.parseFile(path, 0, nil); err != nil {
		return nil, err
	}
	hosts := make([]Host, len(l.order))
	for i, h := range l.order {
		hosts[i] = *h
	}
	return hosts, nil
}

// homeDir prefers the account's home directory over $HOME because that is
// what ssh uses to find ~/.ssh/config.
func homeDir() (string, error) {
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		return u.HomeDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	return home, nil
}
