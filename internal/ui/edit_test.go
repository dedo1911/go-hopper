package ui

import (
	"bufio"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dedo1911/go-hopper/internal/sshconfig"
)

// sharedConfig mirrors a common layout: a block of shared settings for
// several aliases, then one block per alias with its HostName.
const sharedConfig = `Host *
    ServerAliveInterval 30

Host solo
    HostName 10.1.1.1

# shared settings
Host app-main app-live app-vod
    User root
    Port 2222

Host app-main
    HostName 10.0.0.1

Host app-live
    HostName 10.0.0.2

Host app-vod
    HostName 10.0.0.3
`

func sshDump(t *testing.T, cfg, alias string) map[string]string {
	t.Helper()
	out, err := exec.Command("ssh", "-F", cfg, "-G", alias).Output()
	if err != nil {
		t.Fatalf("ssh -G %s: %v", alias, err)
	}
	m := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), " ")
		m[k] += v + "\n"
	}
	return m
}

// editField simulates the editor: open the form on h, replace one field,
// validate and save exactly as the UI does.
func editField(t *testing.T, cfg *sshconfig.Config, h *sshconfig.Host, key, value string) {
	t.Helper()
	f := newForm(cfg, h)
	found := false
	for i := range f.fields {
		if strings.EqualFold(f.fields[i].key, key) {
			f.fields[i].input.SetValue(value)
			found = true
		}
	}
	if !found {
		t.Fatalf("no field %s", key)
	}
	patterns, opts, err := f.result(cfg)
	if err != nil {
		t.Fatalf("form rejected the edit: %v", err)
	}
	if err := cfg.Update(h, patterns, opts); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
}

// pickSharedBlock finds a settings block without HostName whose aliases
// have their own blocks, and returns it with one of those aliases.
func pickSharedBlock(t *testing.T, cfg *sshconfig.Config) (*sshconfig.Host, string) {
	t.Helper()
	for _, h := range cfg.Hosts() {
		if h.HasHostName() || h.Get("Port") == "" {
			continue
		}
		for _, p := range h.Patterns {
			if cfg.Defined(p, h) {
				return h, p
			}
		}
	}
	t.Skip("no shared settings block (Host a b ... without HostName, with Port) in this config")
	return nil, ""
}

func findHost(t *testing.T, cfg *sshconfig.Config, patterns string) *sshconfig.Host {
	t.Helper()
	for _, h := range cfg.Hosts() {
		if strings.Join(h.Patterns, " ") == patterns {
			return h
		}
	}
	t.Fatalf("no block %q", patterns)
	return nil
}

// TestEditChildAndSharedBlock checks, against ssh itself, that editing a
// child block and a shared settings block changes exactly what it should.
// Set HOPPER_EDIT_CONFIG to run it on a copy of a real config that has a
// shared settings block (the original file is only read).
func TestEditChildAndSharedBlock(t *testing.T) {
	if _, err := exec.LookPath("ssh"); err != nil {
		t.Skip("ssh not available")
	}
	original := []byte(sharedConfig)
	if src := os.Getenv("HOPPER_EDIT_CONFIG"); src != "" {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		original = b
	}
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := sshconfig.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var aliases []string
	for _, h := range cfg.Hosts() {
		for _, p := range h.Patterns {
			if !strings.ContainsAny(p, "*?!") && !slices.Contains(aliases, p) {
				aliases = append(aliases, p)
			}
		}
	}
	before := map[string]map[string]string{}
	for _, a := range aliases {
		before[a] = sshDump(t, path, a)
	}

	shared, child := pickSharedBlock(t, cfg)
	sharedNames := strings.Join(shared.Patterns, " ")
	oldPort := shared.Get("Port")
	// aliases whose effective port comes from the shared block
	portFromShared := map[string]bool{}
	for _, p := range shared.Patterns {
		if in, ok := cfg.Effective(p, "Port", nil); ok && in.From != nil && in.From.Same(shared) {
			portFromShared[p] = true
		}
	}
	newPort := "2777"
	if oldPort == newPort {
		newPort = "2778"
	}

	// 1. child block: new HostName
	editField(t, cfg, findHost(t, cfg, child), "HostName", "10.9.9.9")
	// 2. shared block: new Port for its aliases
	cfg, _ = sshconfig.Load(path)
	editField(t, cfg, findHost(t, cfg, sharedNames), "Port", newPort)

	// exactly two lines of the file changed
	after, _ := os.ReadFile(path)
	oldL := strings.Split(string(original), "\n")
	newL := strings.Split(string(after), "\n")
	if len(oldL) != len(newL) {
		t.Fatalf("line count changed: %d -> %d\n%s", len(oldL), len(newL), after)
	}
	var changed []string
	for i := range oldL {
		if oldL[i] != newL[i] {
			changed = append(changed, strings.TrimSpace(oldL[i])+" -> "+strings.TrimSpace(newL[i]))
		}
	}
	if oldPort == "" || len(changed) != 2 {
		t.Fatalf("want 2 changed lines, got %d: %v", len(changed), changed)
	}
	t.Logf("changed lines: %v", changed)

	// ssh sees exactly the expected differences
	for _, a := range aliases {
		got := sshDump(t, path, a)
		var diff []string
		for _, k := range slices.Sorted(maps.Keys(got)) {
			if got[k] != before[a][k] {
				diff = append(diff, k+"="+strings.TrimSpace(got[k]))
			}
		}
		var want []string
		if a == child {
			want = append(want, "hostname=10.9.9.9")
		}
		if portFromShared[a] {
			want = append(want, "port="+newPort)
		}
		if !slices.Equal(diff, want) {
			t.Errorf("%s: ssh -G changed %v, want %v", a, diff, want)
		} else if len(diff) > 0 {
			t.Logf("%s: %v", a, diff)
		}
	}
}
