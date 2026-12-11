package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dedo1911/go-hopper/internal/term"
)

func TestEncodeMouse(t *testing.T) {
	press := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
	release := tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft}
	motion := tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}
	wheel := tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown, Ctrl: true}

	sgr := term.Modes{MouseNormal: true, MouseSgr: true}
	drag := term.Modes{MouseNormal: true, MouseButton: true, MouseSgr: true}
	x10 := term.Modes{MouseNormal: true}
	cases := []struct {
		name string
		e    tea.MouseMsg
		mode term.Modes
		held bool
		want string
	}{
		{"sgr press", press, sgr, false, "\x1b[<0;5;3M"},
		{"sgr release", release, sgr, false, "\x1b[<0;5;3m"},
		{"sgr wheel ctrl", wheel, sgr, false, "\x1b[<81;5;3M"},
		{"motion ignored in 1000", motion, sgr, true, ""},
		{"drag in 1002", motion, drag, true, "\x1b[<32;5;3M"},
		{"x10 press", press, x10, false, "\x1b[M %#"},
		{"x10 release", release, x10, false, "\x1b[M#%#"},
	}
	for _, c := range cases {
		if got := string(encodeMouse(c.e, 4, 2, c.mode, c.held)); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestMouseSidebarAndForm(t *testing.T) {
	m, _ := testModel(t)
	m.View()
	click := func(x, y int) {
		m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	}
	click(3, sidebarListY+1)
	if h := m.selectedHost(); h == nil || h.Alias() != "db-prod" {
		t.Fatalf("click did not select db-prod")
	}
	m.Update(tea.MouseMsg{X: 3, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp})
	if m.cursor != 0 {
		t.Fatal("wheel did not move the selection")
	}
	click(3, 1)
	if !m.filtering {
		t.Fatal("click on filter did not start filtering")
	}
	m.handleKey(key("esc"))

	m.handleKey(key("e"))
	m.View()
	click(m.sidebarWidth()+5, formFieldsY+3)
	if m.form.focus != 3 {
		t.Fatalf("click focused field %d, want 3", m.form.focus)
	}
}
