package tui

import (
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
		next, cmd := newModel(links(), make(chan struct{})).Update(tc.msg)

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
	m := newModel(links(), exited)

	next, cmd := m.Update(m.Init()())

	assert.True(t, next.(model).serverExited)
	if assert.NotNil(t, cmd) {
		assert.IsType(t, tea.QuitMsg{}, cmd())
	}
}

func TestView(t *testing.T) {
	content := newModel(links(), make(chan struct{})).View().Content

	for _, l := range links() {
		assert.Contains(t, content, l.Name)
		assert.Contains(t, content, l.Value)
	}
}

func TestViewAlignsValues(t *testing.T) {
	content := newModel(links(), make(chan struct{})).View().Content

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
