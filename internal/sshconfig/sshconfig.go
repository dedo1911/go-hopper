// Package sshconfig reads and edits OpenSSH client configuration files while
// preserving everything it does not touch (comments, ordering, Match blocks,
// global options, formatting of untouched lines).
package sshconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Option is a single "Key Value" directive.
type Option struct {
	Key   string
	Value string
}

// block is a Host/Match section of a file: lines [start, end).
type block struct {
	start, end int
	isHost     bool
	patterns   []string
}

// File is one config file (the main one or an Included one).
type File struct {
	Path   string // path as given (may be a symlink)
	Lines  []string
	blocks []block
	dirty  bool
}

// Host is a connectable Host block (at least one non-wildcard pattern).
type Host struct {
	File     *File
	Patterns []string
	Options  []Option
	index    int // block index in File
}

// Config is the whole parsed configuration.
type Config struct {
	MainPath string
	Files    []*File
}

// multiValued keys may legitimately appear several times in a block.
var multiValued = map[string]bool{
	"identityfile":    true,
	"certificatefile": true,
	"localforward":    true,
	"remoteforward":   true,
	"dynamicforward":  true,
	"sendenv":         true,
	"setenv":          true,
}

// IsMultiValued reports whether key can repeat inside a block.
func IsMultiValued(key string) bool { return multiValued[strings.ToLower(key)] }

// DefaultPath returns ~/.ssh/config.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "config"), nil
}

// Load parses path and every file it Includes (recursively, once each).
// A missing main file is treated as empty.
func Load(path string) (*Config, error) {
	c := &Config{MainPath: path}
	seen := map[string]bool{}
	if err := c.load(path, seen, true); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Config) load(path string, seen map[string]bool, main bool) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		real = path
	}
	if seen[real] {
		return nil
	}
	seen[real] = true

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && main {
			data = nil
		} else {
			return err
		}
	}
	f := &File{Path: path}
	if len(data) > 0 {
		f.Lines = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	f.reparse()
	c.Files = append(c.Files, f)

	for _, l := range f.Lines {
		k, v, ok := parseLine(l)
		if !ok || !strings.EqualFold(k, "include") {
			continue
		}
		for _, pat := range splitArgs(v) {
			for _, inc := range expandInclude(pat) {
				if err := c.load(inc, seen, false); err != nil {
					return fmt.Errorf("include %s: %w", inc, err)
				}
			}
		}
	}
	return nil
}

func expandInclude(pat string) []string {
	if strings.HasPrefix(pat, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			pat = filepath.Join(home, pat[2:])
		}
	}
	if !filepath.IsAbs(pat) {
		if home, err := os.UserHomeDir(); err == nil {
			pat = filepath.Join(home, ".ssh", pat)
		}
	}
	matches, _ := filepath.Glob(pat)
	sort.Strings(matches)
	return matches
}

// parseLine splits a directive into key and raw value. Comments and blank
// lines return ok=false.
func parseLine(line string) (key, value string, ok bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return "", "", false
	}
	i := strings.IndexAny(t, " \t=")
	if i < 0 {
		return t, "", true
	}
	key = t[:i]
	rest := strings.TrimLeft(t[i:], " \t")
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimLeft(rest[1:], " \t")
	}
	return key, rest, true
}

// splitArgs splits a value on whitespace honouring double quotes.
func splitArgs(v string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	for _, r := range v {
		switch {
		case r == '"':
			inQ = !inQ
		case (r == ' ' || r == '\t') && !inQ:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// Values are kept verbatim (quotes included) both when reading and writing:
// many directives take the rest of the line as-is (ProxyCommand,
// LocalCommand, RemoteCommand, LocalForward "port host:port", ...), and
// adding or stripping quotes would change their meaning.

func (f *File) reparse() {
	f.blocks = nil
	for i, l := range f.Lines {
		k, v, ok := parseLine(l)
		if !ok {
			continue
		}
		lk := strings.ToLower(k)
		if lk != "host" && lk != "match" {
			continue
		}
		if n := len(f.blocks); n > 0 {
			f.blocks[n-1].end = i
		}
		b := block{start: i, end: len(f.Lines), isHost: lk == "host"}
		if b.isHost {
			b.patterns = splitArgs(v)
		}
		f.blocks = append(f.blocks, b)
	}
}

func isWildcard(p string) bool {
	return strings.HasPrefix(p, "!") || strings.ContainsAny(p, "*?")
}

// Hosts returns every connectable host block, in file order.
func (c *Config) Hosts() []*Host {
	var out []*Host
	for _, f := range c.Files {
		for i, b := range f.blocks {
			if !b.isHost {
				continue
			}
			concrete := false
			for _, p := range b.patterns {
				if !isWildcard(p) {
					concrete = true
				}
			}
			if !concrete {
				continue
			}
			h := &Host{File: f, Patterns: append([]string(nil), b.patterns...), index: i}
			for _, l := range f.Lines[b.start+1 : b.end] {
				if k, v, ok := parseLine(l); ok {
					h.Options = append(h.Options, Option{Key: k, Value: strings.TrimSpace(v)})
				}
			}
			out = append(out, h)
		}
	}
	return out
}

// Alias is the name used to connect (first non-wildcard pattern).
func (h *Host) Alias() string {
	for _, p := range h.Patterns {
		if !isWildcard(p) {
			return p
		}
	}
	return ""
}

// Get returns the first value of key (case-insensitive).
func (h *Host) Get(key string) string {
	for _, o := range h.Options {
		if strings.EqualFold(o.Key, key) {
			return o.Value
		}
	}
	return ""
}

// GetAll returns every value of key.
func (h *Host) GetAll(key string) []string {
	var out []string
	for _, o := range h.Options {
		if strings.EqualFold(o.Key, key) {
			out = append(out, o.Value)
		}
	}
	return out
}

// HasAlias reports whether some connectable host already uses name.
func (c *Config) HasAlias(name string, except *Host) bool {
	for _, h := range c.Hosts() {
		if except != nil && h.File == except.File && h.index == except.index {
			continue
		}
		for _, p := range h.Patterns {
			if p == name {
				return true
			}
		}
	}
	return false
}

// Update rewrites host h with the given patterns and options. Options are
// matched by key: existing lines are edited in place, lines whose key is
// absent from opts are removed, new keys are appended at the end of the
// block. Comments inside the block are kept.
func (c *Config) Update(h *Host, patterns []string, opts []Option) error {
	f := h.File
	if h.index >= len(f.blocks) {
		return fmt.Errorf("host block not found")
	}
	b := f.blocks[h.index]
	body := f.Lines[b.start+1 : b.end]

	// Group new values by key, keeping first-seen order.
	want := map[string][]Option{}
	var order []string
	for _, o := range opts {
		lk := strings.ToLower(o.Key)
		if _, ok := want[lk]; !ok {
			order = append(order, lk)
		}
		want[lk] = append(want[lk], o)
	}

	indent := "    "
	for _, l := range body {
		if _, _, ok := parseLine(l); ok {
			indent = l[:len(l)-len(strings.TrimLeft(l, " \t"))]
			break
		}
	}

	// Blank lines and comments after the last directive usually introduce the
	// next block ("# defaults\nHost *"): keep them after this block.
	trail := 0
	for i, l := range body {
		if _, _, ok := parseLine(l); ok {
			trail = i + 1
		}
	}
	core, tail := body[:trail], body[trail:]

	var newBody []string
	written := map[string]bool{}
	for _, l := range core {
		k, _, ok := parseLine(l)
		if !ok {
			newBody = append(newBody, l)
			continue
		}
		lk := strings.ToLower(k)
		if written[lk] {
			continue // all values of this key already emitted
		}
		vals, keep := want[lk]
		if !keep {
			continue // removed
		}
		ind := l[:len(l)-len(strings.TrimLeft(l, " \t"))]
		for _, o := range vals {
			newBody = append(newBody, ind+k+" "+strings.TrimSpace(o.Value))
		}
		written[lk] = true
	}
	for _, lk := range order {
		if written[lk] {
			continue
		}
		for _, o := range want[lk] {
			newBody = append(newBody, indent+o.Key+" "+strings.TrimSpace(o.Value))
		}
	}

	header := f.Lines[b.start]
	hk, _, _ := parseLine(header)
	hind := header[:len(header)-len(strings.TrimLeft(header, " \t"))]
	newHeader := hind + hk + " " + strings.Join(patterns, " ")

	var lines []string
	lines = append(lines, f.Lines[:b.start]...)
	lines = append(lines, newHeader)
	lines = append(lines, newBody...)
	lines = append(lines, tail...)
	lines = append(lines, f.Lines[b.end:]...)
	f.Lines = lines
	f.dirty = true
	f.reparse()
	return nil
}

// Add creates a new host in the main config file. It is inserted before the
// first catch-all block ("Host *" or "Match all"), so that its options keep
// precedence over the defaults (ssh uses the first value it finds).
func (c *Config) Add(patterns []string, opts []Option) error {
	f := c.Files[0]
	var blk []string
	blk = append(blk, "Host "+strings.Join(patterns, " "))
	for _, o := range opts {
		blk = append(blk, "    "+o.Key+" "+strings.TrimSpace(o.Value))
	}
	blk = append(blk, "")

	at := len(f.Lines)
	for _, b := range f.blocks {
		k, v, _ := parseLine(f.Lines[b.start])
		if (b.isHost && strings.TrimSpace(v) == "*") ||
			(strings.EqualFold(k, "match") && strings.EqualFold(strings.TrimSpace(v), "all")) {
			at = b.start
			break
		}
	}
	// keep comment lines directly above the catch-all attached to it
	for at > 0 && at < len(f.Lines) && strings.HasPrefix(strings.TrimSpace(f.Lines[at-1]), "#") {
		at--
	}

	var lines []string
	lines = append(lines, f.Lines[:at]...)
	if at > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
		lines = append(lines, "")
	}
	if at == len(f.Lines) {
		blk = blk[:len(blk)-1] // no trailing blank at EOF
	}
	lines = append(lines, blk...)
	lines = append(lines, f.Lines[at:]...)
	f.Lines = lines
	f.dirty = true
	f.reparse()
	return nil
}

// Delete removes host h (its header and body lines).
func (c *Config) Delete(h *Host) error {
	f := h.File
	if h.index >= len(f.blocks) {
		return fmt.Errorf("host block not found")
	}
	b := f.blocks[h.index]
	// Remove header and directives; comments introducing the next block stay.
	end := b.start + 1
	for i := b.start + 1; i < b.end; i++ {
		if _, _, ok := parseLine(f.Lines[i]); ok {
			end = i + 1
		}
	}
	for end < b.end && strings.TrimSpace(f.Lines[end]) == "" {
		end++
	}
	lines := append([]string(nil), f.Lines[:b.start]...)
	lines = append(lines, f.Lines[end:]...)
	f.Lines = lines
	f.dirty = true
	f.reparse()
	return nil
}

// Save writes every modified file. Symlinks are followed (the target file is
// replaced atomically, the link stays), permissions are preserved and a
// one-time ".bak" copy of the previous content is kept next to the target.
func (c *Config) Save() error {
	for _, f := range c.Files {
		if !f.dirty {
			continue
		}
		if err := f.save(); err != nil {
			return err
		}
		f.dirty = false
	}
	return nil
}

var backedUp = map[string]bool{}

func (f *File) save() error {
	target, err := filepath.EvalSymlinks(f.Path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		target = f.Path
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(target); err == nil {
		mode = st.Mode().Perm()
		if !backedUp[target] {
			if old, err := os.ReadFile(target); err == nil {
				_ = os.WriteFile(target+".bak", old, mode)
			}
			backedUp[target] = true
		}
	}

	content := strings.Join(f.Lines, "\n") + "\n"
	tmp, err := os.CreateTemp(filepath.Dir(target), ".hopper-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}
