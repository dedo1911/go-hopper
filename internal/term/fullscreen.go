package term

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// ErrNoPTY is returned by New where pseudo-terminals do not exist: Windows
// before 10 1809 / Server 2019. Use FullScreen there.
var ErrNoPTY = errors.New("tabs need Windows 10 1809 / Server 2019 or later")

// sshFailed is the exit code ssh uses for its own errors (as opposed to the
// exit code of the remote shell).
const sshFailed = 255

// FullScreen runs ssh directly on hopper's own console, for systems without
// pseudo-terminals. It implements tea.ExecCommand: the TUI is suspended until
// ssh exits.
type FullScreen struct {
	cmd *exec.Cmd
	in  io.Reader
	out io.Writer
}

// NewFullScreen prepares "ssh <alias>".
func NewFullScreen(alias, confPath string) *FullScreen {
	return &FullScreen{cmd: sshCommand(alias, confPath)}
}

// SetStdin implements tea.ExecCommand. ssh must get the console itself, not a
// wrapper (which os/exec would turn into a pipe): on Windows it asks for a
// password only when its stdin is the console.
func (f *FullScreen) SetStdin(r io.Reader) { f.in, f.cmd.Stdin = r, r }

// SetStdout implements tea.ExecCommand. ssh's own messages go to the terminal
// too, even if hopper's stderr is redirected.
func (f *FullScreen) SetStdout(w io.Writer) { f.out, f.cmd.Stdout, f.cmd.Stderr = w, w, w }

// SetStderr implements tea.ExecCommand; see SetStdout.
func (f *FullScreen) SetStderr(io.Writer) {}

// Run implements tea.ExecCommand. When ssh itself fails it waits for enter,
// because the TUI is about to cover the error message.
func (f *FullScreen) Run() error {
	err := f.cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == sshFailed {
		_, _ = fmt.Fprint(f.out, "\r\nPress enter to return to hopper ")
		waitEnter(f.in)
	}
	return err
}

// waitEnter reads until a CR or LF, whether the console is in line mode or
// was left in raw mode.
func waitEnter(r io.Reader) {
	buf := make([]byte, 256)
	for {
		n, err := r.Read(buf)
		if err != nil || bytes.ContainsAny(buf[:n], "\r\n") {
			return
		}
	}
}

// ExitText describes how ssh ended, given the error from waiting for it.
func ExitText(err error) string {
	var ee *exec.ExitError
	switch {
	case err == nil:
		return "connection closed"
	case errors.As(err, &ee):
		return fmt.Sprintf("ssh exited with code %d", ee.ExitCode())
	default:
		return err.Error()
	}
}
