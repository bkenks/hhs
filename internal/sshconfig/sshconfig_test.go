package sshconfig

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeFiles creates a fake home directory holding the given files, keyed by
// path relative to the home.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for name, content := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func load(t *testing.T, files map[string]string) []Host {
	t.Helper()
	home := writeFiles(t, files)
	hosts, err := LoadFrom(filepath.Join(home, ".ssh", "config"), home)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	return hosts
}

func aliases(hosts []Host) []string {
	out := make([]string, len(hosts))
	for i, h := range hosts {
		out[i] = h.Alias
	}
	return out
}

func find(t *testing.T, hosts []Host, alias string) Host {
	t.Helper()
	for _, h := range hosts {
		if h.Alias == alias {
			return h
		}
	}
	t.Fatalf("host %q not found in %v", alias, aliases(hosts))
	return Host{}
}

func wantAliases(t *testing.T, hosts []Host, want ...string) {
	t.Helper()
	if got := aliases(hosts); !slices.Equal(got, want) {
		t.Errorf("aliases = %v, want %v", got, want)
	}
}

func TestHostsInFileOrder(t *testing.T) {
	hosts := load(t, map[string]string{".ssh/config": `
# a comment
Host web1
    HostName 10.0.0.1
    User deploy
    Port 2222

Host db
    HostName db.internal
`})

	wantAliases(t, hosts, "web1", "db")

	web := find(t, hosts, "web1")
	if web.HostName != "10.0.0.1" || web.User != "deploy" || web.Port != "2222" {
		t.Errorf("web1 = %+v", web)
	}
	if web.Line != 3 || filepath.Base(web.Source) != "config" {
		t.Errorf("web1 declared at %s:%d, want config:3", web.Source, web.Line)
	}
}

func TestWildcardAndNegatedPatternsAreSkipped(t *testing.T) {
	hosts := load(t, map[string]string{".ssh/config": `
Host *
    User everyone
Host *.example.com !bastion.example.com web?
    User nobody
Host real
`})

	wantAliases(t, hosts, "real")
	if got := find(t, hosts, "real").User; got != "" {
		t.Errorf("wildcard defaults leaked into real: User = %q", got)
	}
}

func TestMultipleAliasesShareABlock(t *testing.T) {
	hosts := load(t, map[string]string{".ssh/config": `
Host alpha beta *.wild
    HostName shared.example.com
`})

	wantAliases(t, hosts, "alpha", "beta")
	for _, h := range hosts {
		if h.HostName != "shared.example.com" {
			t.Errorf("%s HostName = %q", h.Alias, h.HostName)
		}
	}
}

func TestSyntaxVariants(t *testing.T) {
	hosts := load(t, map[string]string{".ssh/config": `
HOST=equals
	hostname = eq.example.com
  uSeR="quoted user"   # trailing comment
Host "quoted alias" plain # another comment
    Port=2200
`})

	wantAliases(t, hosts, "equals", "quoted alias", "plain")

	eq := find(t, hosts, "equals")
	if eq.HostName != "eq.example.com" || eq.User != "quoted user" {
		t.Errorf("equals = %+v", eq)
	}
	if got := find(t, hosts, "plain").Port; got != "2200" {
		t.Errorf("plain Port = %q", got)
	}
}

func TestRepeatedAliasKeepsFirstValues(t *testing.T) {
	hosts := load(t, map[string]string{".ssh/config": `
Host web
    HostName first.example.com
    HostName ignored.example.com
Host web other
    HostName second.example.com
    User deploy
`})

	wantAliases(t, hosts, "web", "other")

	web := find(t, hosts, "web")
	if web.HostName != "first.example.com" || web.User != "deploy" {
		t.Errorf("web = %+v", web)
	}
	if web.Line != 2 {
		t.Errorf("web Line = %d, want 2", web.Line)
	}
	if got := find(t, hosts, "other").HostName; got != "second.example.com" {
		t.Errorf("other HostName = %q", got)
	}
}

func TestMatchEndsHostBlock(t *testing.T) {
	hosts := load(t, map[string]string{".ssh/config": `
Host web
    HostName web.example.com
Match user root
    User matched
`})

	if got := find(t, hosts, "web").User; got != "" {
		t.Errorf("Match block leaked into web: User = %q", got)
	}
}

func TestIncludes(t *testing.T) {
	hosts := load(t, map[string]string{
		".ssh/config": `
Include config.d/*.conf missing.conf
Include ~/elsewhere/extra
Host main
`,
		".ssh/config.d/b.conf":    "Host from-b\n",
		".ssh/config.d/a.conf":    "Host from-a\n    Include nested\n",
		".ssh/config.d/skip.txt":  "Host not-included\n",
		".ssh/nested":             "Host from-nested\n",
		"elsewhere/extra":         "Host from-tilde\n",
		".ssh/config.d/zz.conf.x": "Host also-not-included\n",
	})

	wantAliases(t, hosts, "from-a", "from-nested", "from-b", "from-tilde", "main")

	if got := filepath.Base(find(t, hosts, "from-nested").Source); got != "nested" {
		t.Errorf("from-nested Source = %q", got)
	}
}

func TestAbsoluteAndEnvIncludes(t *testing.T) {
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "abs"), []byte("Host from-abs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "env"), []byte("Host from-env\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HHS_TEST_DIR", other)

	hosts := load(t, map[string]string{".ssh/config": "Include " + filepath.Join(other, "abs") + "\nInclude ${HHS_TEST_DIR}/env\n"})

	wantAliases(t, hosts, "from-abs", "from-env")
}

func TestIncludeInsideHostBlock(t *testing.T) {
	hosts := load(t, map[string]string{
		".ssh/config": `
Host outer
    Include fragment
    User after-include
Host later
`,
		".ssh/fragment": `
HostName from-fragment.example.com
Host inner
    User inner-user
`,
	})

	wantAliases(t, hosts, "outer", "inner", "later")

	outer := find(t, hosts, "outer")
	if outer.HostName != "from-fragment.example.com" {
		t.Errorf("outer HostName = %q, want the value from the included file", outer.HostName)
	}
	if outer.User != "after-include" {
		t.Errorf("outer User = %q, want the including block to resume after the Include", outer.User)
	}
	if got := find(t, hosts, "inner").User; got != "inner-user" {
		t.Errorf("inner User = %q", got)
	}
}

func TestIncludeCycleTerminates(t *testing.T) {
	hosts := load(t, map[string]string{
		".ssh/config": "Include config other\nHost main\n",
		".ssh/other":  "Include config other\nHost other\n",
	})

	wantAliases(t, hosts, "other", "main")
}

func TestMissingConfig(t *testing.T) {
	home := t.TempDir()
	_, err := LoadFrom(filepath.Join(home, ".ssh", "config"), home)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestTarget(t *testing.T) {
	tests := []struct {
		host Host
		want string
	}{
		{Host{Alias: "bare"}, "bare"},
		{Host{Alias: "a", HostName: "example.com"}, "example.com"},
		{Host{Alias: "a", User: "root"}, "root@a"},
		{Host{Alias: "a", HostName: "example.com", User: "root", Port: "2222"}, "root@example.com:2222"},
	}
	for _, tt := range tests {
		if got := tt.host.Target(); got != tt.want {
			t.Errorf("%+v.Target() = %q, want %q", tt.host, got, tt.want)
		}
	}
}
