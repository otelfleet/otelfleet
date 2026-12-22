package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
)

func links() []Link {
	return []Link{
		{Name: "UI", Value: "http://foo"},
		{Name: "Log", Value: "/tmp/bar"},
		{Name: "日本", Value: "http://baz"},
	}
}

func TestUpdate(t *testing.T) {
	for _, tc := range []struct {
		name         string
		msg          tea.Msg
		quits        bool
		serverExited bool
	}{
		{
			name:  "q quits",
			msg:   tea.KeyPressMsg{Code: 'q', Text: "q"},
			quits: true,
		},
		{
			name:  "ctrl+c quits",
			msg:   tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl},
			quits: true,
		},
		{
			name:         "server exit quits",
			msg:          exitedMsg{},
			quits:        true,
			serverExited: true,
		},
		{
			name: "other keys do not quit",
			msg:  tea.KeyPressMsg{Code: 'x', Text: "x"},
		},
	} {
		next, cmd := newModel(t.Context(), links(), make(chan struct{}), nil).Update(tc.msg)

		assert.Equal(t, tc.serverExited, next.(model).serverExited, tc.name)
		if !tc.quits {
			assert.Nil(t, cmd, tc.name)
			continue
		}
		if assert.NotNil(t, cmd, tc.name) {
			assert.IsType(t, tea.QuitMsg{}, cmd(), tc.name)
		}
	}
}

func TestInitQuitsOnServerExit(t *testing.T) {
	exited := make(chan struct{})
	close(exited)
	m := newModel(t.Context(), links(), exited, nil)

	next, cmd := m.Update(m.Init()())

	assert.True(t, next.(model).serverExited)
	if assert.NotNil(t, cmd) {
		assert.IsType(t, tea.QuitMsg{}, cmd())
	}
}

func TestView(t *testing.T) {
	content := newModel(t.Context(), links(), make(chan struct{}), nil).View().Content

	for _, l := range links() {
		assert.Contains(t, content, l.Name)
		assert.Contains(t, content, l.Value)
	}
}

func TestViewAlignsValues(t *testing.T) {
	content := newModel(t.Context(), links(), make(chan struct{}), nil).View().Content

	columns := map[int]bool{}
	for _, l := range links() {
		for _, line := range strings.Split(content, "\n") {
			if before, _, ok := strings.Cut(line, l.Value); ok {
				columns[lipgloss.Width(before)] = true
			}
		}
	}
	assert.Len(t, columns, 1)
}

type fakeAgents struct {
	connected int
	requested int
	addErr    error
	adds      int
	changed   chan struct{}
}

func (f *fakeAgents) Add(context.Context) error {
	f.adds++
	return f.addErr
}

func (f *fakeAgents) Count() (int, int) { return f.connected, f.requested }

func (f *fakeAgents) Changed() <-chan struct{} { return f.changed }

func newFakeAgents() *fakeAgents {
	return &fakeAgents{changed: make(chan struct{}, 1)}
}

func TestAgents(t *testing.T) {
	press := tea.KeyPressMsg{Code: 'a', Text: "a"}

	t.Run("a adds an agent", func(t *testing.T) {
		agents := newFakeAgents()

		_, cmd := newModel(t.Context(), links(), make(chan struct{}), agents).Update(press)

		if assert.NotNil(t, cmd) {
			assert.Equal(t, agentAddedMsg{}, cmd())
		}
		assert.Equal(t, 1, agents.adds)
	})

	t.Run("failed add shows the error until the next attempt", func(t *testing.T) {
		agents := newFakeAgents()
		agents.addErr = errors.New("boom")
		m := newModel(t.Context(), links(), make(chan struct{}), agents)

		next, cmd := m.Update(press)
		next, _ = next.Update(cmd())
		assert.Contains(t, next.(model).View().Content, "boom")

		next, _ = next.Update(press)
		assert.NotContains(t, next.(model).View().Content, "boom")
	})

	t.Run("change re-reads the count and re-arms", func(t *testing.T) {
		agents := newFakeAgents()
		agents.connected, agents.requested = 5, 6
		m := newModel(t.Context(), links(), make(chan struct{}), agents)

		next, cmd := m.Update(agentsChangedMsg{})

		assert.Contains(t, next.(model).View().Content, "5/6")
		agents.connected = 6
		agents.changed <- struct{}{}
		if assert.NotNil(t, cmd) {
			assert.Equal(t, agentsChangedMsg{}, cmd())
		}
		next, _ = next.Update(agentsChangedMsg{})
		content := next.(model).View().Content
		assert.NotContains(t, content, "5/6")
		assert.Contains(t, content, "6/6")
	})

	t.Run("view shows connected over requested when all are connected", func(t *testing.T) {
		agents := newFakeAgents()
		agents.connected, agents.requested = 5, 5
		next, _ := newModel(t.Context(), links(), make(chan struct{}), agents).Update(agentsChangedMsg{})

		content := next.(model).View().Content

		assert.Contains(t, content, "Agents")
		assert.Contains(t, content, "5/5")
	})

	t.Run("no row before the first request", func(t *testing.T) {
		content := newModel(t.Context(), links(), make(chan struct{}), newFakeAgents()).View().Content

		assert.NotContains(t, content, "Agents")
	})

	t.Run("help lists the binding", func(t *testing.T) {
		content := newModel(t.Context(), links(), make(chan struct{}), newFakeAgents()).View().Content

		assert.Contains(t, content, "add agent")
	})

	t.Run("nil agents disable the binding", func(t *testing.T) {
		m := newModel(t.Context(), links(), make(chan struct{}), nil)

		_, cmd := m.Update(press)

		assert.Nil(t, cmd)
		assert.NotContains(t, m.View().Content, "add agent")
	})
}
