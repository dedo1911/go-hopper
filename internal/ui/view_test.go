package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const testConfig = `Host web1
    HostName 10.0.0.1
    User root

Host db-prod
    HostName db.internal
    ProxyCommand ssh -W %h:%p bastion

Host *
    ServerAliveInterval 30
`

func testModel(t *testing.T) (*Model, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // never touch the real settings
	p := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(p, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := New(p, true, true)
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return m, p
}

func checkSize(t *testing.T, name string, m *Model) {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	if len(lines) != m.h {
		t.Errorf("%s: %d lines, want %d", name, len(lines), m.h)
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != m.w {
			t.Errorf("%s: line %d width %d, want %d: %q", name, i, w, m.w, ansi.Strip(l))
		}
	}
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestViewSizes(t *testing.T) {
	m, _ := testModel(t)
	checkSize(t, "welcome", m)

	m.handleKey(key("/db"))
	if !m.filtering || m.filter.Value() != "db" || len(m.visible) != 1 {
		t.Fatalf("multi-rune filter failed: filtering=%v value=%q visible=%d", m.filtering, m.filter.Value(), len(m.visible))
	}
	checkSize(t, "filter", m)
	m.handleKey(key("esc"))

	m.handleKey(key("?"))
	checkSize(t, "help", m)
	m.handleKey(key("x"))

	m.handleKey(key("e"))
	if m.focus != focusForm {
		t.Fatal("form not opened")
	}
	checkSize(t, "form", m)
	m.handleKey(key("esc"))

	m.Update(tea.WindowSizeMsg{Width: 61, Height: 17})
	checkSize(t, "small", m)
}

func TestFormEditSaves(t *testing.T) {
	m, p := testModel(t)
	m.handleKey(key("j")) // db-prod
	m.handleKey(key("e"))
	// move to User field and type
	m.handleKey(key("tab"))
	m.handleKey(key("tab"))
	m.handleKey(key("admin"))
	m.handleKey(key("ctrl+s"))
	if m.form != nil {
		t.Fatalf("form still open: %s", m.form.err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.Contains(s, "Host db-prod\n    HostName db.internal\n    ProxyCommand ssh -W %h:%p bastion\n    User admin\n") {
		t.Fatalf("unexpected config:\n%s", s)
	}

	// new host lands before "Host *"
	m.handleKey(key("n"))
	m.handleKey(key("new1"))
	m.handleKey(key("tab"))
	m.handleKey(key("1.2.3.4"))
	m.handleKey(key("ctrl+s"))
	b, _ = os.ReadFile(p)
	if !strings.Contains(string(b), "Host new1\n    HostName 1.2.3.4\n\nHost *") {
		t.Fatalf("new host misplaced:\n%s", b)
	}
	if h := m.selectedHost(); h == nil || h.Alias() != "new1" {
		t.Fatal("new host not selected")
	}

	// duplicate alias is refused
	m.handleKey(key("n"))
	m.handleKey(key("web1"))
	m.handleKey(key("ctrl+s"))
	if m.form == nil || !strings.Contains(m.form.err, "already exists") {
		t.Fatal("duplicate alias accepted")
	}
}

// Without pseudo-terminals (Windows Server 2016) connecting must not open a
// tab, and the TUI must resume with the result.
func TestConnectWithoutTabs(t *testing.T) {
	m, _ := testModel(t)
	m.noTabs = true
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil {
		t.Fatal("enter did nothing")
	}
	if len(m.sessions) != 0 || m.focus != focusSidebar {
		t.Fatalf("a tab was opened: %d sessions, focus %v", len(m.sessions), m.focus)
	}
	m.Update(fullScreenDoneMsg{alias: "web1"})
	if m.status != "web1: connection closed" || m.statusErr {
		t.Errorf("status %q (error %v)", m.status, m.statusErr)
	}
	checkSize(t, "after full screen", m)
}
