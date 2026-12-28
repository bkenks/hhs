package hostlist

import "charm.land/bubbles/v2/key"

var (
	connectKey = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "connect"),
	)
	hideKey = key.NewBinding(
		key.WithKeys("x"),
		key.WithHelp("x", "hide"),
	)
	showHiddenKey = key.NewBinding(
		key.WithKeys("H"),
		key.WithHelp("H", "show hidden"),
	)
)
