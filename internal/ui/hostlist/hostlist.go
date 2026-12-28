// Package hostlist is the screen listing ssh hosts. Pressing enter on a host
// hands the terminal to ssh and returns to the list when the session ends.
// Hosts can be hidden from the list, and hidden hosts revealed again.
package hostlist

import (
	"fmt"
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
)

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

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(frameStyle.Render(m.list.View()))
	v.AltScreen = true
	return v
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
