package sshconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# global
AddKeysToAgent yes

# web box
Host web web.example
    HostName 10.0.0.1
    User root
    # keep me
    IdentityFile ~/.ssh/a
    IdentityFile ~/.ssh/b

Host bastion-*
    User jump

Host db
  HostName db.internal
  ProxyCommand ssh -W %h:%p "bastion one"

# defaults
Host *
    ServerAliveInterval 30
`

func write(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	real := filepath.Join(dir, "real_config")
	if err := os.WriteFile(real, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config")
	if err := os.Symlink(real, link); err != nil {
		// e.g. Windows without developer mode: test on the file itself
		t.Logf("symlinks unavailable (%v), using a plain file", err)
		return real
	}
	return link
}

func TestHostsAndRoundTrip(t *testing.T) {
	p := write(t, sample)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	hosts := c.Hosts()
	if len(hosts) != 2 {
		t.Fatalf("want 2 hosts, got %d", len(hosts))
	}
	if hosts[0].Alias() != "web" || len(hosts[0].GetAll("identityfile")) != 2 {
		t.Fatalf("bad web host: %+v", hosts[0])
	}
	if got := hosts[1].Get("ProxyCommand"); got != `ssh -W %h:%p "bastion one"` {
		t.Fatalf("ProxyCommand not verbatim: %q", got)
	}
	// untouched save is byte-identical
	c.Files[0].dirty = true
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != sample {
		t.Fatalf("round trip changed file:\n%s", b)
	}
	if filepath.Base(p) == "config" {
		if fi, _ := os.Lstat(p); fi.Mode()&os.ModeSymlink == 0 {
			t.Fatal("symlink was replaced")
		}
	}
}

func TestUpdateAddDelete(t *testing.T) {
	p := write(t, sample)
	c, _ := Load(p)
	db := c.Hosts()[1]
	err := c.Update(db, []string{"db"}, []Option{
		{"HostName", "db2.internal"},
		{"ProxyCommand", "cloudflared access ssh --hostname %h"},
		{"Port", "2222"},
	})
	if err != nil {
		t.Fatal(err)
	}
	web := c.Hosts()[0]
	if err := c.Update(web, web.Patterns, []Option{{"HostName", "10.0.0.1"}, {"IdentityFile", "~/.ssh/c"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Add([]string{"new"}, []Option{{"HostName", "1.2.3.4"}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s := string(b)
	for _, want := range []string{
		"  ProxyCommand cloudflared access ssh --hostname %h\n",
		"  Port 2222\n",
		"    # keep me\n    IdentityFile ~/.ssh/c\n\n",
		"Host new\n    HostName 1.2.3.4\n\n# defaults\nHost *",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "User root") {
		t.Error("removed option still present")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(p), "real_config.bak")); err != nil {
		t.Error("backup not created")
	}

	c, _ = Load(p)
	if err := c.Delete(c.Hosts()[2]); err != nil {
		t.Fatal(err)
	}
	_ = c.Save()
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "Host new") {
		t.Error("delete failed")
	}
}
