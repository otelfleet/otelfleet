package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var ErrExited = errors.New("server exited")

type Link struct {
	Name  string
	Value string
}

// CreateTokenFunc returns the bootstrap token a new agent presents when it connects.
type CreateTokenFunc func(context.Context) (string, error)

type Agents interface {
	Add(ctx context.Context, createToken CreateTokenFunc) error
	Count() (connected, requested int)
	Changed() <-chan struct{}
}

type exitedMsg struct{}

type agentsChangedMsg struct{}

type agentAddedMsg struct{ err error }

type keyMap struct {
	add  key.Binding
	quit key.Binding
}

func (k keyMap) ShortHelp() []key.Binding  { return []key.Binding{k.add, k.quit} }
func (k keyMap) FullHelp() [][]key.Binding { return [][]key.Binding{{k.add, k.quit}} }

func newKeyMap(agents Agents) keyMap {
	add := key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add agent"))
	add.SetEnabled(agents != nil)
	return keyMap{
		add:  add,
		quit: key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

var (
	titleStyle = lipgloss.NewStyle().Bold(true)
	nameStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	readyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
)

type model struct {
	ctx    context.Context
	links  []Link
	help   help.Model
	keys   keyMap
	exited <-chan struct{}
	agents Agents
	// createToken supplies the token for agents added with the add binding.
	createToken CreateTokenFunc

	serverExited bool
	connected    int
	requested    int
	addErr       error
}

func newModel(ctx context.Context, links []Link, exited <-chan struct{}, agents Agents, createToken CreateTokenFunc) model {
	h := help.New()
	h.ShortSeparator = " · "
	return model{
		ctx:         ctx,
		links:       links,
		help:        h,
		keys:        newKeyMap(agents),
		exited:      exited,
		agents:      agents,
		createToken: createToken,
	}
}

func (m model) Init() tea.Cmd {
	waitExited := func() tea.Msg {
		<-m.exited
		return exitedMsg{}
	}
	if m.agents == nil {
		return waitExited
	}
	return tea.Batch(waitExited, m.waitAgentsChanged())
}

func (m model) waitAgentsChanged() tea.Cmd {
	return func() tea.Msg {
		<-m.agents.Changed()
		return agentsChangedMsg{}
	}
}

func (m model) addAgent() tea.Cmd {
	return func() tea.Msg {
		// currently only inherits the default token constructor.
		return agentAddedMsg{err: m.agents.Add(m.ctx, m.createToken)}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case exitedMsg:
		m.serverExited = true
		return m, tea.Quit
	case agentsChangedMsg:
		m.connected, m.requested = m.agents.Count()
		return m, m.waitAgentsChanged()
	case agentAddedMsg:
		m.addErr = msg.err
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, m.keys.quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.add):
			m.addErr = nil
			return m, m.addAgent()
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	rows := slices.Clone(m.links)
	if m.requested > 0 {
		rows = append(rows, Link{Name: "Agents", Value: fmt.Sprintf("%d/%d", m.connected, m.requested)})
	}
	width := 0
	for _, l := range rows {
		width = max(width, lipgloss.Width(l.Name))
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render("otelfleet testenv"))
	b.WriteString("  ")
	b.WriteString(readyStyle.Render("● ready"))
	b.WriteString("\n\n")
	for _, l := range rows {
		b.WriteString(nameStyle.Render(l.Name + strings.Repeat(" ", width-lipgloss.Width(l.Name))))
		b.WriteString("  ")
		b.WriteString(l.Value)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if m.addErr != nil {
		b.WriteString(errorStyle.Render(m.addErr.Error()))
		b.WriteString("\n")
	}
	b.WriteString(m.help.ShortHelpView(m.keys.ShortHelp()))

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

// Run shows the TUI until the user quits or exited closes. Agents added from the TUI connect with tokens from createToken.
func Run(ctx context.Context, links []Link, exited <-chan struct{}, agents Agents, createToken CreateTokenFunc) error {
	final, err := tea.NewProgram(newModel(ctx, links, exited, agents, createToken), tea.WithContext(ctx)).Run()
	if err != nil {
		return err
	}
	if final.(model).serverExited {
		return ErrExited
	}
	return nil
}
