// Package hostlist is the screen listing ssh hosts. Pressing enter on a host
// hands the terminal to ssh and returns to the list when the session ends.
// Hosts can be hidden from the list, and hidden hosts revealed again.
package hostlist

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/bkenks/hhs/internal/hidden"
	"github.com/bkenks/hhs/internal/sshconfig"
)

const (
	title = "SSH Hosts"

	// statusLifetime is how long a status message stays on screen.
	statusLifetime = 8 * time.Second
)

var (
	frameStyle = lipgloss.NewStyle().Margin(1, 2)
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.BrightRed)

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

// Model is the host list screen.
type Model struct {
	list list.Model

	hosts      []sshconfig.Host
	hidden     *hidden.Store
	showHidden bool // whether hidden hosts are listed too

	// connect starts a session with the given alias. It is a field so tests
	// can avoid launching ssh.
	connect func(alias string) tea.Cmd
}

var _ tea.Model = Model{}

// New creates the host list screen. Hosts in the hidden store are left out
// of the list until the user asks to see them.
func New(hosts []sshconfig.Host, hiddenHosts *hidden.Store) Model {
	m := Model{hosts: hosts, hidden: hiddenHosts, connect: connect}

	m.list = list.New(m.items(), list.NewDefaultDelegate(), 0, 0)
	m.list.SetStatusBarItemName("host", "hosts")
	m.list.StatusMessageLifetime = statusLifetime
	m.syncChrome()

	return m
}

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

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		w, h := frameStyle.GetFrameSize()
		m.list.SetSize(msg.Width-w, msg.Height-h)

	case tea.KeyPressMsg:
		// While the filter is being typed every key belongs to the list:
		// enter applies the filter and letters are part of the search.
		if m.list.SettingFilter() {
			break
		}
		switch {
		case key.Matches(msg, connectKey):
			selected, ok := m.list.SelectedItem().(item)
			if !ok {
				return m, nil
			}
			return m, m.connect(selected.host.Alias)

		case key.Matches(msg, hideKey):
			selected, ok := m.list.SelectedItem().(item)
			if !ok {
				return m, nil
			}
			return m, m.setHidden(selected, !selected.hidden)

		case key.Matches(msg, showHiddenKey):
			return m, m.toggleShowHidden()
		}

	case sessionEndedMsg:
		status := msg.status()
		if msg.failed() {
			status = errorStyle.Render(status)
		}
		return m, m.list.NewStatusMessage(status)
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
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

// syncChrome brings the title and key help in line with the current state.
func (m *Model) syncChrome() {
	hide, toggle := hideKey, showHiddenKey
	listed := len(m.list.Items())

	m.list.Title = title
	if m.showHidden {
		m.list.Title = title + " (showing hidden)"
		hide.SetHelp(hide.Help().Key, "hide/unhide")
		toggle.SetHelp(toggle.Help().Key, "hide hidden")
	} else {
		n := m.hiddenCount()
		toggle.SetHelp(toggle.Help().Key, fmt.Sprintf("show hidden (%d)", n))
		toggle.SetEnabled(n > 0)
	}
	connect := connectKey
	connect.SetEnabled(listed > 0)
	hide.SetEnabled(listed > 0)

	short := []key.Binding{connect, hide}
	if listed == 0 {
		// Nothing to move through, so there is room to say where the hosts
		// went.
		short = append(short, toggle)
	}
	m.list.AdditionalShortHelpKeys = func() []key.Binding { return short }
	m.list.AdditionalFullHelpKeys = func() []key.Binding { return []key.Binding{connect, hide, toggle} }
}

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(frameStyle.Render(m.list.View()))
	v.AltScreen = true
	return v
}
