package ui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/dedo1911/go-hopper/internal/term"
)

const doubleClick = 400 * time.Millisecond

// Screen layout (see View):
//
//	sidebar: y=0 border, y=1 filter, y=2 separator, y>=3 hosts
//	main:    y=0 tab bar, y=1 border, y>=2 panel content
//	form:    content line 0 file, 1 blank, >=2 fields
const (
	sidebarListY = 3
	panelY       = 2
	formFieldsY  = panelY + 2
)

func (m *Model) handleMouse(e tea.MouseMsg) tea.Cmd {
	if !m.mouse || m.confirm != nil {
		return nil
	}
	if m.showHelp {
		if e.Action == tea.MouseActionPress {
			m.showHelp = false
		}
		return nil
	}
	bodyH := m.h - 1
	if e.Y >= bodyH {
		return nil // status bar
	}
	sw := m.sidebarWidth()
	if e.X < sw {
		return m.mouseSidebar(e, bodyH)
	}
	if e.Y == 0 {
		return m.mouseTabs(e)
	}
	if m.focus == focusForm && m.form != nil {
		m.mouseForm(e)
		return nil
	}
	return m.mouseTerm(e, sw, bodyH)
}

func (m *Model) mouseSidebar(e tea.MouseMsg, bodyH int) tea.Cmd {
	if m.focus == focusForm {
		return nil
	}
	switch e.Button {
	case tea.MouseButtonWheelUp:
		m.cursor = max(m.cursor-1, 0)
		return nil
	case tea.MouseButtonWheelDown:
		m.cursor = min(m.cursor+1, max(len(m.visible)-1, 0))
		return nil
	}
	if e.Action != tea.MouseActionPress || e.Button != tea.MouseButtonLeft {
		return nil
	}
	m.focus = focusSidebar
	if e.Y == 1 {
		m.filtering = true
		return m.filter.Focus()
	}
	if m.filtering {
		m.filtering = false
		m.filter.Blur()
	}
	if e.Y < sidebarListY || e.Y >= bodyH-1 {
		return nil
	}
	idx := m.offset + e.Y - sidebarListY
	if idx < 0 || idx >= len(m.visible) {
		return nil
	}
	now := time.Now()
	double := idx == m.lastIdx && idx == m.cursor && now.Sub(m.lastClick) < doubleClick
	m.cursor, m.lastIdx, m.lastClick = idx, idx, now
	if double {
		m.lastClick = time.Time{}
		return m.switchOrConnect(m.selectedHost())
	}
	return nil
}

func (m *Model) mouseTabs(e tea.MouseMsg) tea.Cmd {
	if e.Action != tea.MouseActionPress || m.focus == focusForm {
		return nil
	}
	for i, r := range m.tabX {
		if e.X < r[0] || e.X >= r[1] || i >= len(m.sessions) {
			continue
		}
		switch e.Button {
		case tea.MouseButtonLeft:
			m.active = i
			m.focus = focusTerm
		case tea.MouseButtonMiddle:
			m.active = i
			m.closeActive()
		}
		return nil
	}
	switch e.Button {
	case tea.MouseButtonWheelUp:
		m.moveTab(-1)
	case tea.MouseButtonWheelDown:
		m.moveTab(1)
	}
	return nil
}

func (m *Model) mouseForm(e tea.MouseMsg) {
	f := m.form
	switch e.Button {
	case tea.MouseButtonWheelUp:
		f.setFocus(max(f.focus-1, 0))
		return
	case tea.MouseButtonWheelDown:
		f.setFocus(min(f.focus+1, len(f.fields)-1))
		return
	}
	if e.Action != tea.MouseActionPress || e.Button != tea.MouseButtonLeft {
		return
	}
	idx := f.offset + e.Y - formFieldsY
	if idx >= 0 && idx < len(f.fields) && idx < f.offset+f.listH {
		f.setFocus(idx)
	}
}

func (m *Model) mouseTerm(e tea.MouseMsg, sw, bodyH int) tea.Cmd {
	s := m.activeSession()
	if s == nil {
		return nil
	}
	if e.Action == tea.MouseActionPress && !tea.MouseEvent(e).IsWheel() {
		m.focus = focusTerm
		m.prefix = false
	}
	if dead, _ := s.Exited(); dead {
		return nil
	}
	cols, rows := m.termSize()
	x := min(max(e.X-sw-1, 0), cols-1)
	y := min(max(e.Y-panelY, 0), rows-1)

	modes := s.Modes()
	wheel := tea.MouseEvent(e).IsWheel()
	if modes.Mouse() {
		if b := encodeMouse(e, x, y, modes, m.mouseBtn); b != nil {
			s.Write(b)
		}
		switch e.Action {
		case tea.MouseActionPress:
			if !wheel {
				m.mouseBtn = true
			}
		case tea.MouseActionRelease:
			m.mouseBtn = false
		}
		return nil
	}
	if !wheel {
		return nil
	}
	if s.AltScreen() {
		// Full-screen programs that don't use the mouse (less, man, ...)
		// still scroll with the wheel: send arrow keys like most terminals.
		key := tea.KeyMsg{Type: tea.KeyUp}
		if e.Button == tea.MouseButtonWheelDown {
			key.Type = tea.KeyDown
		}
		b := keyBytes(key, modes.AppCursor, false)
		for range 3 {
			s.Write(b)
		}
		return nil
	}
	// Otherwise the wheel scrolls through the history.
	switch e.Button {
	case tea.MouseButtonWheelUp:
		s.ScrollBy(3)
	case tea.MouseButtonWheelDown:
		s.ScrollBy(-3)
	}
	return nil
}

// encodeMouse builds the xterm mouse report for e at cell (x, y), in SGR
// (1006) format when requested, otherwise in the legacy X10 format.
func encodeMouse(e tea.MouseMsg, x, y int, mode term.Modes, held bool) []byte {
	var b int
	switch e.Button {
	case tea.MouseButtonLeft:
		b = 0
	case tea.MouseButtonMiddle:
		b = 1
	case tea.MouseButtonRight:
		b = 2
	case tea.MouseButtonWheelUp:
		b = 64
	case tea.MouseButtonWheelDown:
		b = 65
	case tea.MouseButtonNone:
		b = 3
	default:
		return nil
	}
	switch e.Action {
	case tea.MouseActionMotion:
		// 1003 reports every motion, 1002 only while a button is held.
		if !mode.MouseAny && !(mode.MouseButton && held) {
			return nil
		}
		b += 32
	case tea.MouseActionRelease:
		if mode.MouseX10 && !mode.MouseNormal && !mode.MouseButton && !mode.MouseAny {
			return nil // X10 mode reports presses only
		}
	}
	if e.Shift {
		b += 4
	}
	if e.Alt {
		b += 8
	}
	if e.Ctrl {
		b += 16
	}
	if mode.MouseSgr {
		final := 'M'
		if e.Action == tea.MouseActionRelease {
			final = 'm'
		}
		return fmt.Appendf(nil, "\x1b[<%d;%d;%d%c", b, x+1, y+1, final)
	}
	if e.Action == tea.MouseActionRelease {
		b = 3 | (b & (4 | 8 | 16))
	}
	if x > 222 || y > 222 {
		return nil // not representable in X10 encoding
	}
	return []byte{0x1b, '[', 'M', byte(32 + b), byte(33 + x), byte(33 + y)}
}
