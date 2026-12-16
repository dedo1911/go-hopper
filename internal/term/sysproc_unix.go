//go:build !windows

package term

import (
	"os/exec"
	"syscall"
)

// setCtty makes the pty the controlling terminal of a new session for cmd,
// so that ssh asks for passwords and passphrases (via /dev/tty) inside the
// tab instead of on hopper's own terminal, and job control signals work.
func setCtty(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
}

// TabsSupported reports whether ssh can run in a pseudo-terminal.
func TabsSupported() bool { return true }
