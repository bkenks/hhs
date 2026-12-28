package sshconfig

import "strings"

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
