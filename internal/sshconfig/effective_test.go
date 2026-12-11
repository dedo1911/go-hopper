package sshconfig

import (
	"os"
	"path/filepath"
	"testing"
)

const sharedSample = `Host *
    ServerAliveInterval 30

Host app-main app-live app-vod
    User root
    Port 2222

Host app-main
    HostName 10.0.0.1

Host app-live
    HostName 10.0.0.2
    User admin

Host *.lan !nas.lan
    User lanuser
`

func TestEffective(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(p, []byte(sharedSample), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	hosts := c.Hosts()
	if len(hosts) != 3 {
		t.Fatalf("want 3 hosts, got %d", len(hosts))
	}
	shared, main := hosts[0], hosts[1]
	if shared.HasHostName() || !main.HasHostName() {
		t.Fatal("HasHostName wrong")
	}
	cases := []struct{ alias, key, want string }{
		{"app-main", "HostName", "10.0.0.1"},
		{"app-main", "User", "root"}, // from the shared block
		{"app-live", "User", "root"}, // shared block comes first: first value wins
		{"app-vod", "Port", "2222"},
		{"app-vod", "HostName", ""},
		{"app-main", "ServerAliveInterval", "30"}, // Host *
		{"box.lan", "User", "lanuser"},
		{"nas.lan", "User", ""}, // negated
	}
	for _, tc := range cases {
		if got := c.EffectiveValue(tc.alias, tc.key); got != tc.want {
			t.Errorf("%s %s = %q, want %q", tc.alias, tc.key, got, tc.want)
		}
	}
	// inherited value for the child block, skipping the child itself
	in, ok := c.Effective("app-main", "User", main)
	if !ok || in.Value != "root" || !in.From.Same(shared) {
		t.Fatalf("inherited: %+v", in)
	}
	live := hosts[2]
	if in, ok := c.ShadowedBy(live, "User"); !ok || in.Value != "root" || !in.From.Same(shared) {
		t.Fatalf("User in app-live should be shadowed by the shared block: %+v", in)
	}
	if _, ok := c.ShadowedBy(live, "HostName"); ok {
		t.Fatal("HostName of app-live is not shadowed")
	}
	if in, ok := c.ShadowedBy(live, "ServerAliveInterval"); !ok || in.From == nil || in.From.Patterns[0] != "*" {
		t.Fatalf("Host * comes first: %+v", in)
	}
	if !c.Defined("app-main", shared) || c.Defined("app-vod", shared) {
		t.Fatal("Defined wrong")
	}
}

func TestGlob(t *testing.T) {
	for _, tc := range []struct {
		p, s string
		ok   bool
	}{
		{"*", "x", true}, {"web-?", "web-1", true}, {"web-?", "web-10", false},
		{"*.example.com", "a.example.com", true}, {"*.example.com", "example.com", false},
		{"a*b*c", "aXXbYYc", true}, {"a*b*c", "aXXbYY", false},
	} {
		if got := globMatch(tc.p, tc.s); got != tc.ok {
			t.Errorf("globMatch(%q,%q)=%v", tc.p, tc.s, got)
		}
	}
}
