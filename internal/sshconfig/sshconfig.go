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
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// maxIncludeDepth mirrors the nesting limit enforced by OpenSSH.
const maxIncludeDepth = 16

// envRef matches the ${NAME} environment references ssh accepts in paths.
var envRef = regexp.MustCompile(`\$\{[^}]+\}`)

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

type loader struct {
	home    string
	order   []*Host
	byAlias map[string]*Host
	parsing []string // files currently being parsed, outermost first
}

// parseFile parses one config file. block holds the hosts of the Host block
// the file was included from, so that directives appearing before the file's
// own first Host line are attributed to them.
func (l *loader) parseFile(path string, depth int, block []*Host) error {
	if depth > maxIncludeDepth {
		return fmt.Errorf("%s: too many nested Include directives", path)
	}
	if slices.Contains(l.parsing, path) {
		return nil // include cycle
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	l.parsing = append(l.parsing, path)
	defer func() { l.parsing = l.parsing[:len(l.parsing)-1] }()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for line := 1; scanner.Scan(); line++ {
		keyword, args := splitLine(scanner.Text())
		if keyword == "" {
			continue
		}

		switch keyword {
		case "host":
			block = block[:0:0]
			for _, pattern := range args {
				if !isAlias(pattern) {
					continue
				}
				block = append(block, l.host(pattern, path, line))
			}

		case "match":
			block = nil

		case "include":
			for _, arg := range args {
				for _, included := range l.includePaths(arg) {
					err := l.parseFile(included, depth+1, block)
					if err != nil && !errors.Is(err, fs.ErrNotExist) {
						return err
					}
				}
			}

		case "hostname":
			setFirst(block, args, func(h *Host) *string { return &h.HostName })
		case "user":
			setFirst(block, args, func(h *Host) *string { return &h.User })
		case "port":
			setFirst(block, args, func(h *Host) *string { return &h.Port })
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// host returns the entry for alias, creating it on first sight. An alias
// declared by several Host blocks shares one entry.
func (l *loader) host(alias, source string, line int) *Host {
	if h, ok := l.byAlias[alias]; ok {
		return h
	}
	h := &Host{Alias: alias, Source: source, Line: line}
	l.byAlias[alias] = h
	l.order = append(l.order, h)
	return h
}

// includePaths expands an Include argument into the files it names, in
// lexical order.
func (l *loader) includePaths(arg string) []string {
	path := envRef.ReplaceAllStringFunc(arg, func(ref string) string {
		return os.Getenv(ref[2 : len(ref)-1])
	})
	path = l.expandTilde(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(l.home, ".ssh", path)
	}

	matches, err := filepath.Glob(path)
	if err != nil {
		return nil // malformed pattern
	}
	slices.Sort(matches)
	return matches
}

func (l *loader) expandTilde(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	name, rest, _ := strings.Cut(path[1:], "/")
	if name == "" {
		return filepath.Join(l.home, rest)
	}
	if u, err := user.Lookup(name); err == nil {
		return filepath.Join(u.HomeDir, rest)
	}
	return path
}

// setFirst records a directive's value on every host of the block that does
// not have one yet: in ssh the first value obtained for a parameter wins.
func setFirst(block []*Host, args []string, field func(*Host) *string) {
	if len(args) == 0 {
		return
	}
	for _, h := range block {
		if f := field(h); *f == "" {
			*f = args[0]
		}
	}
}

// isAlias reports whether a Host pattern names one specific host, as opposed
// to a wildcard or negated pattern.
func isAlias(pattern string) bool {
	return pattern != "" && !strings.HasPrefix(pattern, "!") && !strings.ContainsAny(pattern, "*?")
}

// splitLine splits a config line into its lowercased keyword and arguments.
// It returns an empty keyword for blank lines and comments.
func splitLine(line string) (keyword string, args []string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", nil
	}

	// The keyword ends at whitespace or "=", and may be followed by optional
	// whitespace and exactly one "=".
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	keyword = strings.ToLower(line[:end])
	rest := strings.TrimLeft(line[end:], " \t")
	rest = strings.TrimPrefix(rest, "=")

	return keyword, splitArgs(rest)
}

// splitArgs splits whitespace-separated arguments, honouring double quotes
// and stopping at a trailing comment.
func splitArgs(s string) []string {
	var (
		args    []string
		current strings.Builder
		inArg   bool
		quoted  bool
	)
	flush := func() {
		if inArg {
			args = append(args, current.String())
			current.Reset()
			inArg = false
		}
	}

	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			inArg = true
		case quoted:
			current.WriteRune(r)
		case r == ' ' || r == '\t':
			flush()
		case r == '#' && !inArg:
			return args
		default:
			current.WriteRune(r)
			inArg = true
		}
	}
	flush()
	return args
}
