package term

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const changedOutput = "@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@\r\n" +
	"@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\r\n" +
	"@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@\r\n" +
	"IT IS POSSIBLE THAT SOMEONE IS DOING SOMETHING NASTY!\r\n" +
	"Someone could be eavesdropping on you right now (man-in-the-middle attack)!\r\n" +
	"It is also possible that a host key has just been changed.\r\n" +
	"The fingerprint for the ED25519 key sent by the remote host is\r\n" +
	"SHA256:Kzh0q8H2tLVX0U5LY1Hrz6jAxZO9PCREo0vYfYPuFkQ.\r\n" +
	"Please contact your system administrator.\r\n" +
	"Add correct host key in /Users/me/.ssh/known_hosts to get rid of this message.\r\n" +
	"Offending ECDSA key in /Users/me/.ssh/known_hosts:5\r\n" +
	"Host key for 116.203.192.10 has changed and you have requested strict checking.\r\n" +
	"Host key verification failed.\r\n"

func TestParseHostKeyChange(t *testing.T) {
	hc := ParseHostKeyChange("some earlier output\r\n" + changedOutput)
	if hc == nil {
		t.Fatal("not detected")
	}
	want := HostKeyChange{
		Host: "116.203.192.10", File: "/Users/me/.ssh/known_hosts", Line: 5,
		KeyType: "ED25519", Fingerprint: "SHA256:Kzh0q8H2tLVX0U5LY1Hrz6jAxZO9PCREo0vYfYPuFkQ",
	}
	if *hc != want {
		t.Fatalf("got %+v\nwant %+v", *hc, want)
	}

	port := strings.ReplaceAll(changedOutput, "Host key for 116.203.192.10", "Host key for [example.com]:2222")
	port = strings.ReplaceAll(port, "/Users/me/.ssh/known_hosts:5", `C:\Users\me\.ssh\known_hosts:12`)
	hc = ParseHostKeyChange(port)
	if hc == nil || hc.Host != "[example.com]:2222" || hc.File != `C:\Users\me\.ssh\known_hosts` || hc.Line != 12 {
		t.Fatalf("port/windows variant: %+v", hc)
	}

	if ParseHostKeyChange("Permission denied (publickey).\r\n") != nil {
		t.Fatal("false positive")
	}
}

func TestRemoveOldKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}
	dir := t.TempDir()
	kh := filepath.Join(dir, "known_hosts")
	content := "other.example ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n" +
		"116.203.192.10 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n"
	if err := os.WriteFile(kh, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	hc := &HostKeyChange{Host: "116.203.192.10", File: kh, Line: 2}
	if err := hc.RemoveOldKey(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(kh)
	if strings.Contains(string(b), "116.203.192.10") || !strings.Contains(string(b), "other.example") {
		t.Fatalf("unexpected known_hosts:\n%s", b)
	}
	if _, err := os.Stat(kh + ".old"); err != nil {
		t.Fatal("no backup written")
	}
}
