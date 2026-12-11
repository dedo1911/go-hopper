package sshconfig

import (
	"strings"
)

// HasHostName reports whether the block itself sets HostName. Blocks without
// it usually hold settings shared by several aliases ("Host a b c" followed
// by "Host a / HostName ..." blocks), so they are shown as such.
func (h *Host) HasHostName() bool {
	return h.Get("HostName") != ""
}

// Same reports whether h and o are the same block.
func (h *Host) Same(o *Host) bool {
	return h != nil && o != nil && h.File == o.File && h.index == o.index
}

// Inherited is a value that applies to an alias from some block.
type Inherited struct {
	Value string
	From  *Host // nil for global options outside any Host block
}

// Effective returns the value ssh would use for key when connecting to
// alias, considering every Host block whose patterns match (ssh keeps the
// first value it finds) and global options before the first block. Blocks
// equal to except are skipped. Match blocks cannot be evaluated here and are
// ignored.
func (c *Config) Effective(alias, key string, except *Host) (Inherited, bool) {
	for _, f := range c.Files {
		// options at the top of a file, before any Host/Match line
		end := len(f.Lines)
		if len(f.blocks) > 0 {
			end = f.blocks[0].start
		}
		for _, l := range f.Lines[:end] {
			if k, v, ok := parseLine(l); ok && strings.EqualFold(k, key) {
				return Inherited{Value: strings.TrimSpace(v)}, true
			}
		}
		for i, b := range f.blocks {
			if !b.isHost || !matchHost(alias, b.patterns) {
				continue
			}
			if except != nil && except.File == f && except.index == i {
				continue
			}
			for _, l := range f.Lines[b.start+1 : b.end] {
				if k, v, ok := parseLine(l); ok && strings.EqualFold(k, key) {
					h := &Host{File: f, Patterns: append([]string(nil), b.patterns...), index: i}
					return Inherited{Value: strings.TrimSpace(v), From: h}, true
				}
			}
		}
	}
	return Inherited{}, false
}

// EffectiveValue is Effective without provenance.
func (c *Config) EffectiveValue(alias, key string) string {
	v, _ := c.Effective(alias, key, nil)
	return v.Value
}

// Defined reports whether a block other than except is about alias with a
// HostName of its own, i.e. alias is connectable through another entry.
func (c *Config) Defined(alias string, except *Host) bool {
	for _, h := range c.Hosts() {
		if h.Same(except) || !h.HasHostName() {
			continue
		}
		for _, p := range h.Patterns {
			if p == alias {
				return true
			}
		}
	}
	return false
}

// matchHost applies ssh's Host matching: the name must match at least one
// pattern and no negated (!) pattern.
func matchHost(name string, patterns []string) bool {
	matched := false
	for _, p := range patterns {
		neg := strings.HasPrefix(p, "!")
		if neg {
			p = p[1:]
		}
		if !globMatch(strings.ToLower(p), strings.ToLower(name)) {
			continue
		}
		if neg {
			return false
		}
		matched = true
	}
	return matched
}

// globMatch matches ssh wildcards: * (any run) and ? (one character).
func globMatch(pattern, s string) bool {
	p, n := []rune(pattern), []rune(s)
	pi, ni := 0, 0
	star, mark := -1, 0
	for ni < len(n) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == n[ni]):
			pi++
			ni++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ni
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ni = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// ShadowedBy reports whether ssh would ignore key in block h when connecting
// to its alias, because an earlier matching block (or a global option)
// already sets it: ssh keeps the first value it finds.
func (c *Config) ShadowedBy(h *Host, key string) (Inherited, bool) {
	alias := h.Alias()
	for _, f := range c.Files {
		end := len(f.Lines)
		if len(f.blocks) > 0 {
			end = f.blocks[0].start
		}
		for _, l := range f.Lines[:end] {
			if k, v, ok := parseLine(l); ok && strings.EqualFold(k, key) {
				return Inherited{Value: strings.TrimSpace(v)}, true
			}
		}
		for i, b := range f.blocks {
			if f == h.File && i == h.index {
				return Inherited{}, false // reached h: nothing earlier sets key
			}
			if !b.isHost || !matchHost(alias, b.patterns) {
				continue
			}
			for _, l := range f.Lines[b.start+1 : b.end] {
				if k, v, ok := parseLine(l); ok && strings.EqualFold(k, key) {
					from := &Host{File: f, Patterns: append([]string(nil), b.patterns...), index: i}
					return Inherited{Value: strings.TrimSpace(v), From: from}, true
				}
			}
		}
	}
	return Inherited{}, false
}
