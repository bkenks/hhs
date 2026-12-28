package hostlist

import (
	"fmt"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// items returns the hosts to list given what is hidden and whether hidden
// hosts are being shown.
func (m Model) items() []list.Item {
	items := make([]list.Item, 0, len(m.hosts))
	for _, h := range m.hosts {
		isHidden := m.hidden.Contains(h.Alias)
		if isHidden && !m.showHidden {
			continue
		}
		items = append(items, item{host: h, hidden: isHidden})
	}
	return items
}

// hiddenCount is the number of configured hosts that are hidden.
func (m Model) hiddenCount() int {
	n := 0
	for _, h := range m.hosts {
		if m.hidden.Contains(h.Alias) {
			n++
		}
	}
	return n
}

// setHidden hides or unhides the selected host and updates the list to
// match.
func (m *Model) setHidden(selected item, hide bool) tea.Cmd {
	alias := selected.host.Alias
	if err := m.hidden.Set(alias, hide); err != nil {
		action := "hide"
		if !hide {
			action = "unhide"
		}
		return m.list.NewStatusMessage(errorStyle.Render(fmt.Sprintf("Could not %s %s: %v", action, alias, err)))
	}

	var cmd tea.Cmd
	switch {
	case m.showHidden:
		// The host stays listed; only its hidden marker changes.
		selected.hidden = hide
		cmd = m.list.SetItem(m.list.GlobalIndex(), selected)
	case m.list.FilterState() == list.Unfiltered:
		m.list.SetItems(m.items())
	default:
		// Take the host out of the filter results directly rather than
		// re-running the filter, which would blank the list in between.
		m.list.RemoveItem(m.list.GlobalIndex())
	}
	// Hiding the last host in the list leaves the cursor past the end.
	if last := len(m.list.VisibleItems()) - 1; m.list.Index() > last {
		m.list.Select(max(last, 0))
	}
	m.syncChrome()

	status := alias + " is no longer hidden"
	if hide {
		status = fmt.Sprintf("%s hidden · %s shows hidden hosts", alias, showHiddenKey.Help().Key)
	}
	return tea.Batch(cmd, m.list.NewStatusMessage(status))
}

// toggleShowHidden switches between listing only visible hosts and listing
// hidden ones as well.
func (m *Model) toggleShowHidden() tea.Cmd {
	if !m.showHidden && m.hiddenCount() == 0 {
		return nil
	}

	selected, _ := m.list.SelectedItem().(item)
	m.showHidden = !m.showHidden
	cmd := m.list.SetItems(m.items())
	m.selectAlias(selected.host.Alias)
	m.syncChrome()
	return cmd
}

// selectAlias keeps the cursor on the given host across a change of items,
// falling back to the top of the list when the host is no longer listed.
func (m *Model) selectAlias(alias string) {
	// With a filter in place the results are recomputed asynchronously, so
	// the host's new position is not known yet.
	if m.list.FilterState() == list.Unfiltered {
		for i, it := range m.list.Items() {
			if it.(item).host.Alias == alias {
				m.list.Select(i)
				return
			}
		}
	}
	m.list.ResetSelected()
}
