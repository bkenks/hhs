// Package hostlist is the screen listing ssh hosts. Pressing enter on a host
// hands the terminal to ssh and returns to the list when the session ends.
package hostlist

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/bkenks/hhs/internal/sshconfig"
)

// statusLifetime is how long the outcome of a session stays on screen.
const statusLifetime = 8 * time.Second

var (
	frameStyle = lipgloss.NewStyle().Margin(1, 2)
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.BrightRed)

	connectKey = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "connect"),
	)
)

// item adapts a host to the list's default delegate.
type item struct {
	host sshconfig.Host
}

func (i item) Title() string       { return i.host.Alias }
func (i item) Description() string { return i.host.Target() }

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

	// connect starts a session with the given alias. It is a field so tests
	// can avoid launching ssh.
	connect func(alias string) tea.Cmd
}

var _ tea.Model = Model{}

// New creates the host list screen.
func New(hosts []sshconfig.Host) Model {
	items := make([]list.Item, len(hosts))
	for i, h := range hosts {
		items[i] = item{host: h}
	}

	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "SSH Hosts"
	l.SetStatusBarItemName("host", "hosts")
	l.StatusMessageLifetime = statusLifetime
	bindings := func() []key.Binding { return []key.Binding{connectKey} }
	l.AdditionalShortHelpKeys = bindings
	l.AdditionalFullHelpKeys = bindings

	return Model{list: l, connect: connect}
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
		// While the filter is being typed, enter belongs to the list: it
		// applies the filter rather than connecting.
		if key.Matches(msg, connectKey) && !m.list.SettingFilter() {
			selected, ok := m.list.SelectedItem().(item)
			if !ok {
				return m, nil
			}
			return m, m.connect(selected.host.Alias)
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
