package tui

import (
	"context"
	"errors"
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

type exitedMsg struct{}

type keyMap struct {
	quit key.Binding
}

func (k keyMap) ShortHelp() []key.Binding  { return []key.Binding{k.quit} }
func (k keyMap) FullHelp() [][]key.Binding { return [][]key.Binding{{k.quit}} }

var keys = keyMap{
	quit: key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
}

var (
	titleStyle = lipgloss.NewStyle().Bold(true)
	nameStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	readyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
)

type model struct {
	links  []Link
	help   help.Model
	exited <-chan struct{}

	serverExited bool
}

func newModel(links []Link, exited <-chan struct{}) model {
	return model{links: links, help: help.New(), exited: exited}
}

func (m model) Init() tea.Cmd {
	return func() tea.Msg {
		<-m.exited
		return exitedMsg{}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case exitedMsg:
		m.serverExited = true
		return m, tea.Quit
	case tea.KeyPressMsg:
		if key.Matches(msg, keys.quit) {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	width := 0
	for _, l := range m.links {
		width = max(width, lipgloss.Width(l.Name))
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render("otelfleet testenv"))
	b.WriteString("  ")
	b.WriteString(readyStyle.Render("● ready"))
	b.WriteString("\n\n")
	for _, l := range m.links {
		b.WriteString(nameStyle.Render(l.Name + strings.Repeat(" ", width-lipgloss.Width(l.Name))))
		b.WriteString("  ")
		b.WriteString(l.Value)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(m.help.ShortHelpView(keys.ShortHelp()))

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func Run(ctx context.Context, links []Link, exited <-chan struct{}) error {
	final, err := tea.NewProgram(newModel(links, exited), tea.WithContext(ctx)).Run()
	if err != nil {
		return err
	}
	if final.(model).serverExited {
		return ErrExited
	}
	return nil
}
