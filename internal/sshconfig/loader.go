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
