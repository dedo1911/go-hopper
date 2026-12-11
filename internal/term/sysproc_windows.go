//go:build windows

package term

import "os/exec"

// setCtty is a no-op on Windows: ConPTY attaches the console itself.
func setCtty(*exec.Cmd) {}
