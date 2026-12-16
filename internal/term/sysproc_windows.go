//go:build windows

package term

import (
	"os/exec"
	"syscall"
)

// setCtty is a no-op on Windows: ConPTY attaches the console itself.
func setCtty(*exec.Cmd) {}

// TabsSupported reports whether ssh can run in a pseudo-terminal. ConPTY was
// added in Windows 10 1809 / Server 2019; calling it on older versions (e.g.
// Server 2016) panics, so it must be checked first.
func TabsSupported() bool {
	return syscall.NewLazyDLL("kernel32.dll").NewProc("CreatePseudoConsole").Find() == nil
}
