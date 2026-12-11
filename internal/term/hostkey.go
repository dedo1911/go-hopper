package term

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// tailSize is how much recent output (ANSI stripped) a session keeps to
// diagnose why ssh exited.
const tailSize = 16 * 1024

// HostKeyChange describes a "REMOTE HOST IDENTIFICATION HAS CHANGED" failure.
type HostKeyChange struct {
	Host        string // as ssh names it: "1.2.3.4" or "[host]:2222"
	File        string // known_hosts file holding the old key
	Line        int    // line of the offending key in File
	KeyType     string // type of the new key, e.g. ED25519
	Fingerprint string // fingerprint of the new key, e.g. SHA256:...
}

var (
	reChanged     = regexp.MustCompile(`REMOTE HOST IDENTIFICATION HAS CHANGED`)
	reHostChanged = regexp.MustCompile(`Host key for (\S+) has changed`)
	reOffending   = regexp.MustCompile(`Offending \S+ key in (.+?):(\d+)\s*\n`)
	reFingerprint = regexp.MustCompile(`fingerprint for the (\S+) key sent by the remote host is\s*\n?\s*(\S+?)\.?\s*\n`)
)

// ParseHostKeyChange looks for ssh's changed-host-key error in output.
func ParseHostKeyChange(output string) *HostKeyChange {
	out := strings.ReplaceAll(output, "\r\n", "\n")
	out = strings.ReplaceAll(out, "\r", "\n")
	if !reChanged.MatchString(out) {
		return nil
	}
	// use the last report, in case the tab was reconnected several times
	last := reChanged.FindAllStringIndex(out, -1)
	out = out[last[len(last)-1][0]:]

	hc := &HostKeyChange{}
	if m := reHostChanged.FindStringSubmatch(out); m != nil {
		hc.Host = m[1]
	}
	if m := reOffending.FindStringSubmatch(out); m != nil {
		hc.File = strings.TrimSpace(m[1])
		_, _ = fmt.Sscan(m[2], &hc.Line)
	}
	if m := reFingerprint.FindStringSubmatch(out); m != nil {
		hc.KeyType, hc.Fingerprint = m[1], m[2]
	}
	if hc.Host == "" || hc.File == "" {
		return nil
	}
	return hc
}

// RemoveOldKey deletes every key recorded for the host from the known_hosts
// file with "ssh-keygen -R", which also handles hashed host names and
// non-standard ports, and keeps a copy of the file as <file>.old.
func (hc *HostKeyChange) RemoveOldKey() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ssh-keygen", "-R", hc.Host, "-f", hc.File).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ssh-keygen -R %s: %s", hc.Host, msg)
	}
	return nil
}

// appendTail keeps the last tailSize bytes of plain-text output.
func (s *Session) appendTail(p []byte) {
	s.tail = append(s.tail, ansi.Strip(string(p))...)
	if len(s.tail) > tailSize {
		s.tail = append(s.tail[:0:0], s.tail[len(s.tail)-tailSize:]...)
	}
}

// HostKeyChange reports, once ssh has exited, whether it refused to connect
// because the server's host key changed.
func (s *Session) HostKeyChange() *HostKeyChange {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.exited {
		return nil
	}
	if !s.hkParsed {
		s.hk = ParseHostKeyChange(string(s.tail))
		s.hkParsed = true
	}
	return s.hk
}
