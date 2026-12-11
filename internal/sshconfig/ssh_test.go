package sshconfig

import (
	"bufio"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// sshG returns the configuration ssh would use for alias, as printed by
// "ssh -G" (no connection is made). Keys are lowercase.
func sshG(t *testing.T, cfgPath, alias string) map[string]string {
	t.Helper()
	out, err := exec.Command("ssh", "-F", cfgPath, "-G", alias).Output()
	if err != nil {
		t.Fatalf("ssh -G %s: %v", alias, err)
	}
	m := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), " ")
		if _, seen := m[k]; !seen { // repeated keys (identityfile): keep the first
			m[k] = v
		}
	}
	return m
}

// checkAgainstSSH compares hopper's effective values with ssh's own for every
// concrete alias in the config.
func checkAgainstSSH(t *testing.T, cfgPath string) {
	t.Helper()
	c, err := Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	me, _ := user.Current()
	seen := map[string]bool{}
	for _, h := range c.Hosts() {
		for _, alias := range h.Patterns {
			if isWildcard(alias) || seen[alias] {
				continue
			}
			seen[alias] = true
			g := sshG(t, cfgPath, alias)
			want := map[string]string{
				"hostname":  c.EffectiveValue(alias, "HostName"),
				"user":      c.EffectiveValue(alias, "User"),
				"port":      c.EffectiveValue(alias, "Port"),
				"proxyjump": c.EffectiveValue(alias, "ProxyJump"),
			}
			// ssh's defaults when nothing is configured
			if want["hostname"] == "" {
				want["hostname"] = strings.ToLower(alias)
			}
			if want["user"] == "" && me != nil {
				want["user"] = me.Username
			}
			if want["port"] == "" {
				want["port"] = "22"
			}
			for k, v := range want {
				got := g[k]
				if k == "hostname" {
					got, v = strings.ToLower(got), strings.ToLower(v)
				}
				if k == "proxyjump" && v == "" {
					continue // ssh omits it when unset
				}
				if got != v {
					t.Errorf("%s: %s = %q in hopper, %q in ssh -G", alias, k, v, got)
				}
			}
		}
	}
	t.Logf("%d aliases match ssh -G", len(seen))
}

func TestEffectiveMatchesSSH(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("ssh not available")
	}
	p := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(p, []byte(sharedSample), 0o600); err != nil {
		t.Fatal(err)
	}
	checkAgainstSSH(t, p)

	// Optionally check a real config, read only:
	//   HOPPER_SSH_CONFIG=~/.ssh/config go test ./internal/sshconfig -run MatchesSSH -v
	if real := os.Getenv("HOPPER_SSH_CONFIG"); real != "" {
		t.Run("real", func(t *testing.T) { checkAgainstSSH(t, real) })
	}
}
