package term

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// TestHelperExit is not a test: it is the fake ssh run by TestFullScreen.
func TestHelperExit(t *testing.T) {
	if c := os.Getenv("HOPPER_TEST_EXIT"); c != "" {
		code, _ := strconv.Atoi(c)
		os.Exit(code)
	}
}

func TestFullScreen(t *testing.T) {
	for _, tc := range []struct {
		code   int
		prompt bool
		text   string
	}{
		{0, false, "connection closed"},
		{130, false, "ssh exited with code 130"}, // the remote shell's code
		{255, true, "ssh exited with code 255"},  // ssh's own failure
	} {
		f := NewFullScreen("web1", "")
		f.cmd = exec.Command(os.Args[0], "-test.run=^TestHelperExit$")
		f.cmd.Env = append(os.Environ(), "HOPPER_TEST_EXIT="+strconv.Itoa(tc.code))
		var out bytes.Buffer
		f.SetStdout(&out)
		f.in = strings.NewReader("x\r")
		err := f.Run()
		if got := ExitText(err); got != tc.text {
			t.Errorf("code %d: %q, want %q", tc.code, got, tc.text)
		}
		if got := strings.Contains(out.String(), "Press enter"); got != tc.prompt {
			t.Errorf("code %d: prompt %v, want %v", tc.code, got, tc.prompt)
		}
	}
	if got := ExitText(errors.New("boom")); got != "boom" {
		t.Errorf("got %q", got)
	}
}

// ssh must inherit the terminal directly: through a pipe it could not ask for
// a password on Windows, and its errors must not follow a redirected stderr.
func TestFullScreenStdio(t *testing.T) {
	f := NewFullScreen("web1", "")
	f.SetStdin(os.Stdin)
	f.SetStdout(os.Stdout)
	f.SetStderr(io.Discard)
	if f.cmd.Stdin != os.Stdin || f.cmd.Stdout != os.Stdout || f.cmd.Stderr != os.Stdout {
		t.Errorf("stdio = %v %v %v", f.cmd.Stdin, f.cmd.Stdout, f.cmd.Stderr)
	}
}

func TestSSHCommandArgs(t *testing.T) {
	got := strings.Join(sshCommand("web1", "cfg").Args, " ")
	if got != "ssh -F cfg web1" {
		t.Errorf("got %q", got)
	}
}
