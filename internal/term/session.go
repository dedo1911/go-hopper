// Package term runs the system ssh client inside a pseudo-terminal and keeps
// a virtual screen of its output (charmbracelet/x/vt), so it can be drawn
// inside the TUI, with scrollback.
//
// Using the real ssh binary means every ssh_config feature works exactly as
// in a normal shell: ProxyCommand, ProxyJump, ControlMaster, agent, keys,
// known_hosts, Include, Match exec, ...
package term

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	vt "charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/xpty"
)

// ptyBox lets the current pty be swapped atomically (it is an interface).
type ptyBox struct{ p xpty.Pty }

// ScrollbackLines is how many lines of history each session keeps.
const ScrollbackLines = 10000

// Modes are the terminal modes requested by the remote program that change
// how input must be encoded.
type Modes struct {
	AppCursor      bool // DECCKM: arrows send ESC O x
	BracketedPaste bool // 2004
	MouseX10       bool // 9: presses only
	MouseNormal    bool // 1000: press/release
	MouseButton    bool // 1002: + motion while a button is held
	MouseAny       bool // 1003: + all motion
	MouseSgr       bool // 1006: SGR encoding
}

// Mouse reports whether the program wants mouse events at all.
func (m Modes) Mouse() bool {
	return m.MouseX10 || m.MouseNormal || m.MouseButton || m.MouseAny
}

// Session is one ssh connection shown in a tab.
type Session struct {
	ID       int
	Alias    string
	ConfPath string

	// mu guards the fields below and the emulator. Never wait for it in
	// drain: the emulator blocks inside Write until its replies are read.
	mu      sync.Mutex
	emu     *vt.Emulator
	cmd     *exec.Cmd
	cols    int
	rows    int
	exited  bool
	exitErr error
	modes   Modes
	title   string
	scroll  int // lines scrolled back from the bottom
	lastSB  int // scrollback length at the last render
	closed  bool
	notify  chan<- int

	tail     []byte         // recent plain-text output, see appendTail
	hk       *HostKeyChange // parsed from tail once ssh has exited
	hkParsed bool

	ptmx atomic.Pointer[ptyBox] // current pty, nil when ssh is not running
}

// New starts "ssh <alias>" in a pty. Every output chunk sends s.ID to notify
// (non-blocking), so the UI knows when to redraw.
func New(id int, alias, confPath string, cols, rows int, notify chan<- int) (*Session, error) {
	s := &Session{ID: id, Alias: alias, notify: notify, ConfPath: confPath}
	s.cols, s.rows = max(cols, 2), max(rows, 2)
	s.emu = s.newEmulator(s.cols, s.rows)
	if err := s.start(); err != nil {
		_ = s.emu.Close()
		return nil, err
	}
	return s, nil
}

func (s *Session) newEmulator(cols, rows int) *vt.Emulator {
	emu := vt.NewEmulator(cols, rows)
	emu.SetScrollbackSize(ScrollbackLines)
	// Callbacks run inside emu.Write, i.e. with s.mu already held.
	emu.SetCallbacks(vt.Callbacks{
		Title:       func(t string) { s.title = t },
		EnableMode:  func(m ansi.Mode) { s.setMode(m, true) },
		DisableMode: func(m ansi.Mode) { s.setMode(m, false) },
	})
	go s.drain(emu)
	return emu
}

func (s *Session) setMode(m ansi.Mode, on bool) {
	switch m {
	case ansi.ModeCursorKeys:
		s.modes.AppCursor = on
	case ansi.ModeBracketedPaste:
		s.modes.BracketedPaste = on
	case ansi.ModeMouseX10:
		s.modes.MouseX10 = on
	case ansi.ModeMouseNormal:
		s.modes.MouseNormal = on
	case ansi.ModeMouseButtonEvent:
		s.modes.MouseButton = on
	case ansi.ModeMouseAnyEvent:
		s.modes.MouseAny = on
	case ansi.ModeMouseExtSgr:
		s.modes.MouseSgr = on
	}
}

// drain forwards the emulator's replies (cursor position reports, device
// attributes, ...) to the remote program.
func (s *Session) drain(emu *vt.Emulator) {
	buf := make([]byte, 4096)
	for {
		n, err := emu.Read(buf)
		if n > 0 {
			if b := s.ptmx.Load(); b != nil {
				_, _ = b.p.Write(buf[:n])
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *Session) start() error {
	args := []string{}
	if s.ConfPath != "" {
		args = append(args, "-F", s.ConfPath)
	}
	args = append(args, s.Alias)
	cmd := exec.Command("ssh", args...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	s.mu.Lock()
	cols, rows := s.cols, s.rows
	s.mu.Unlock()
	// xpty uses a classic pty on Unix and ConPTY on Windows.
	p, err := xpty.NewPty(cols, rows)
	if err != nil {
		return err
	}
	setCtty(cmd)
	if err := p.Start(cmd); err != nil {
		_ = p.Close()
		return err
	}
	box := &ptyBox{p: p}
	s.mu.Lock()
	s.cmd = cmd
	s.exited, s.exitErr = false, nil
	s.tail, s.hk, s.hkParsed = nil, nil, false
	s.mu.Unlock()
	s.ptmx.Store(box)
	go s.readLoop(cmd, box)
	return nil
}

func (s *Session) readLoop(cmd *exec.Cmd, box *ptyBox) {
	ptmx := box.p
	// ConPTY never closes its output when the process ends: wait for the
	// process separately and close the pty to unblock the reads below.
	done := make(chan error, 1)
	go func() {
		err := xpty.WaitProcess(context.Background(), cmd)
		if runtime.GOOS == "windows" {
			_ = ptmx.Close()
		}
		done <- err
	}()
	buf := make([]byte, 32*1024)
	for {
		n, err := ptmx.Read(buf)
		if n > 0 {
			s.mu.Lock()
			_, _ = s.emu.Write(buf[:n])
			s.appendTail(buf[:n])
			s.mu.Unlock()
			s.ping()
		}
		if err != nil {
			break
		}
	}
	werr := <-done
	s.ptmx.CompareAndSwap(box, nil)
	_ = ptmx.Close()
	s.mu.Lock()
	s.exited = true
	s.exitErr = werr
	s.mu.Unlock()
	s.ping()
}

func (s *Session) ping() {
	select {
	case s.notify <- s.ID:
	default:
	}
}

// Write sends user input to ssh and jumps back to the live output.
func (s *Session) Write(p []byte) {
	if b := s.ptmx.Load(); b != nil {
		_, _ = b.p.Write(p)
	}
	s.ScrollReset()
}

// Resize changes both the pty window size and the virtual screen.
func (s *Session) Resize(cols, rows int) {
	cols, rows = max(cols, 2), max(rows, 2)
	s.mu.Lock()
	if cols == s.cols && rows == s.rows {
		s.mu.Unlock()
		return
	}
	s.cols, s.rows = cols, rows
	s.emu.Resize(cols, rows)
	s.mu.Unlock()
	if b := s.ptmx.Load(); b != nil {
		_ = b.p.Resize(cols, rows)
	}
}

// Exited reports whether ssh has terminated, with its status.
func (s *Session) Exited() (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.exited {
		return false, ""
	}
	var ee *exec.ExitError
	switch {
	case s.exitErr == nil:
		return true, "connection closed"
	case errors.As(s.exitErr, &ee):
		return true, fmt.Sprintf("ssh exited with code %d", ee.ExitCode())
	default:
		return true, s.exitErr.Error()
	}
}

// Restart reconnects an exited session in the same tab. The previous output
// stays in the scrollback.
func (s *Session) Restart() error {
	s.mu.Lock()
	if !s.exited || s.closed {
		s.mu.Unlock()
		return nil
	}
	// leave whatever full-screen state the old program left behind
	_, _ = s.emu.WriteString("\x1b[?1049l\x1b[!p\x1b[0m\r\n")
	s.modes, s.title, s.scroll = Modes{}, "", 0
	s.mu.Unlock()
	return s.start()
}

// Close kills ssh (SIGHUP, like closing a terminal window) and frees the
// emulator.
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	cmd, exited := s.cmd, s.exited
	s.mu.Unlock()
	if !exited && cmd != nil && cmd.Process != nil {
		if runtime.GOOS == "windows" {
			_ = cmd.Process.Kill()
		} else {
			_ = cmd.Process.Signal(syscall.SIGHUP)
		}
	}
	if b := s.ptmx.Swap(nil); b != nil {
		_ = b.p.Close()
	}
	_ = s.emu.Close()
}

// Title is the window title set by the remote program (may be empty).
func (s *Session) Title() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.title
}

// Modes returns the input-related modes requested by the remote program.
func (s *Session) Modes() Modes {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modes
}

// AltScreen reports whether a full-screen program (vim, less, htop, ...) is
// using the alternate screen, which has no scrollback.
func (s *Session) AltScreen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.IsAltScreen()
}

// ScrollBy moves the view n lines back in history (negative: forward).
func (s *Session) ScrollBy(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emu.IsAltScreen() {
		s.scroll = 0
		return
	}
	s.scroll = min(max(s.scroll+n, 0), s.emu.ScrollbackLen())
}

// ScrollToTop shows the oldest line of history.
func (s *Session) ScrollToTop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.emu.IsAltScreen() {
		s.scroll = s.emu.ScrollbackLen()
	}
}

// ScrollReset goes back to the live output.
func (s *Session) ScrollReset() {
	s.mu.Lock()
	s.scroll = 0
	s.mu.Unlock()
}

// ScrollPos returns how many lines the view is scrolled back and the
// history length.
func (s *Session) ScrollPos() (offset, total int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scroll, s.emu.ScrollbackLen()
}

// Render draws the visible part of the terminal (the live screen, or the
// history when scrolled back) as width x height lines of ANSI text. When
// showCursor is true the cursor cell is drawn in reverse video.
func (s *Session) Render(width, height int, showCursor bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	emu := s.emu

	sb := 0
	if emu.IsAltScreen() {
		s.scroll = 0
	} else {
		sb = emu.ScrollbackLen()
	}
	// Keep the view still while new output pushes lines into history.
	if s.scroll > 0 && sb > s.lastSB {
		s.scroll += sb - s.lastSB
	}
	s.lastSB = sb
	s.scroll = min(s.scroll, sb)

	cur := emu.CursorPosition()
	curVisible := showCursor && s.scroll == 0 && !emu.CursorHidden()
	top := sb - s.scroll // first visible line, counting history then screen

	var out strings.Builder
	for row := range height {
		if row > 0 {
			out.WriteByte('\n')
		}
		li := top + row
		screenY := li - sb
		var last uv.Style
		first := true
		lineW := 0
		for x := 0; lineW < width; x++ {
			var c *uv.Cell
			if li < sb {
				c = emu.ScrollbackCellAt(x, li)
			} else if x < s.cols {
				c = emu.CellAt(x, screenY)
			}
			if c == nil {
				break
			}
			if c.Width == 0 {
				continue // trailing half of a wide cell
			}
			if lineW+c.Width > width {
				break
			}
			st := c.Style
			if curVisible && screenY == cur.Y && x == cur.X {
				st.Attrs ^= uv.AttrReverse
			}
			if first || !st.Equal(&last) {
				out.WriteString(ansi.ResetStyle)
				if !st.IsZero() {
					out.WriteString(st.String())
				}
				last, first = st, false
			}
			if c.Content == "" {
				out.WriteString(strings.Repeat(" ", c.Width))
			} else {
				out.WriteString(c.Content)
			}
			lineW += c.Width
		}
		out.WriteString(ansi.ResetStyle)
		if lineW < width {
			out.WriteString(strings.Repeat(" ", width-lineW))
		}
	}
	return out.String()
}
