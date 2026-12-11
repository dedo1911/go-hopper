package term

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// newTestSession builds a session without starting ssh.
func newTestSession(cols, rows int) *Session {
	s := &Session{cols: cols, rows: rows}
	s.emu = s.newEmulator(cols, rows)
	return s
}

func (s *Session) feed(str string) {
	s.mu.Lock()
	_, _ = s.emu.WriteString(str)
	s.mu.Unlock()
}

func checkLines(t *testing.T, out string, w, h int) []string {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("got %d lines, want %d", len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Errorf("line %d: width %d, want %d: %q", i, got, w, ansi.Strip(l))
		}
	}
	return lines
}

func TestRenderWidthAndWideRunes(t *testing.T) {
	s := newTestSession(40, 6)
	defer s.Close()
	s.feed("\x1b[1;31mred\x1b[0m plain \x1b[38;2;1;2;3mrgb\x1b[0m\r\n")
	s.feed("wide: 日本語 ok\r\n")
	s.feed("emoji 🚀 x\r\n")
	s.feed(strings.Repeat("y", 40))
	for _, w := range []int{40, 30} {
		checkLines(t, s.Render(w, 6, true), w, 6)
	}
	plain := ansi.Strip(s.Render(40, 6, false))
	for _, want := range []string{"wide: 日本語 ok", "emoji 🚀 x", "red plain rgb"} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q in:\n%s", want, plain)
		}
	}
}

func TestScrollback(t *testing.T) {
	s := newTestSession(20, 5)
	defer s.Close()
	for i := 1; i <= 30; i++ {
		s.feed(fmt.Sprintf("line %d\r\n", i))
	}
	live := ansi.Strip(s.Render(20, 5, false))
	if !strings.Contains(live, "line 30") || strings.Contains(live, "line 20\n") {
		t.Fatalf("unexpected live view:\n%s", live)
	}
	_, total := s.ScrollPos()
	if total < 25 {
		t.Fatalf("scrollback too short: %d", total)
	}

	s.ScrollBy(10)
	lines := checkLines(t, s.Render(20, 5, false), 20, 5)
	if got := strings.TrimSpace(ansi.Strip(lines[0])); got != "line 17" {
		t.Fatalf("after scrolling 10, first line %q", got)
	}

	// new output must not move a scrolled-back view
	s.feed("line 31\r\nline 32\r\n")
	lines = checkLines(t, s.Render(20, 5, false), 20, 5)
	if got := strings.TrimSpace(ansi.Strip(lines[0])); got != "line 17" {
		t.Fatalf("view moved with new output, first line %q", got)
	}

	s.ScrollToTop()
	lines = checkLines(t, s.Render(20, 5, false), 20, 5)
	if got := strings.TrimSpace(ansi.Strip(lines[0])); got != "line 1" {
		t.Fatalf("top of history %q", got)
	}

	s.ScrollReset()
	if !strings.Contains(ansi.Strip(s.Render(20, 5, false)), "line 32") {
		t.Fatal("reset did not return to live output")
	}

	// full-screen programs have no scrollback
	s.feed("\x1b[?1049h")
	s.ScrollBy(5)
	if off, _ := s.ScrollPos(); off != 0 {
		t.Fatal("scrolled inside the alternate screen")
	}
}

func TestModesTracked(t *testing.T) {
	s := newTestSession(20, 5)
	defer s.Close()
	s.feed("\x1b[?1h\x1b[?2004h\x1b[?1002h\x1b[?1006h")
	m := s.Modes()
	if !m.AppCursor || !m.BracketedPaste || !m.MouseButton || !m.MouseSgr || !m.Mouse() {
		t.Fatalf("modes not tracked: %+v", m)
	}
	s.feed("\x1b[?1l\x1b[?1002l")
	if m := s.Modes(); m.AppCursor || m.Mouse() {
		t.Fatalf("modes not reset: %+v", m)
	}
}
