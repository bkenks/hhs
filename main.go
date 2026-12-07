// Command hhs lists the hosts in your ssh config and connects to the one you
// pick, returning to the list when the session ends. Hosts you hide are
// remembered between runs.
package main

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/donderom/bubblon/v2"

	"github.com/bkenks/hhs/internal/hidden"
	"github.com/bkenks/hhs/internal/sshconfig"
	"github.com/bkenks/hhs/internal/ui/hostlist"
)

func main() {
	hosts, err := sshconfig.Load()
	if err != nil {
		log.Fatal("Could not read ssh config", "err", err)
	}

	hiddenPath, err := hidden.DefaultPath()
	if err != nil {
		log.Fatal("Could not locate hidden hosts", "err", err)
	}
	hiddenHosts, err := hidden.Open(hiddenPath)
	if err != nil {
		log.Fatal("Could not read hidden hosts", "err", err)
	}

	controller, err := bubblon.New(hostlist.New(hosts, hiddenHosts))
	if err != nil {
		log.Fatal("Could not start", "err", err)
	}

	final, err := tea.NewProgram(controller).Run()
	if err != nil {
		log.Fatal("Program failed", "err", err)
	}
	if c, ok := final.(bubblon.Controller); ok && c.Err != nil {
		log.Fatal(c.Err)
	}
}
