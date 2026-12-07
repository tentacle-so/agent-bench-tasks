// Package route matches request paths against route patterns.
//
// A pattern is a slash-separated path. A segment "*" matches exactly one path segment; a final segment "**" matches
// zero or more segments. Everything else matches literally. Examples: "/export", "/api/*/items", "/api/**".
package route

import (
	"errors"
	"fmt"
	"strings"
)

func split(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// Validate reports a malformed pattern.
func Validate(pattern string) error {
	if !strings.HasPrefix(pattern, "/") {
		return fmt.Errorf("route %q: must start with /", pattern)
	}
	segs := split(pattern)
	for i, s := range segs {
		if s == "" {
			return fmt.Errorf("route %q: empty segment", pattern)
		}
		if s == "**" && i != len(segs)-1 {
			return errors.New("route " + pattern + ": ** is only allowed as the last segment")
		}
		if strings.Contains(s, "*") && s != "*" && s != "**" {
			return fmt.Errorf("route %q: wildcards must be whole segments", pattern)
		}
	}
	return nil
}

// Match reports whether path matches pattern. Query strings are ignored; a trailing slash is not significant.
func Match(pattern, path string) bool {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	ps, xs := split(pattern), split(path)
	for i, s := range ps {
		if s == "**" {
			return true
		}
		if i >= len(xs) {
			return false
		}
		if s != "*" && s != xs[i] {
			return false
		}
	}
	return len(ps) == len(xs)
}

// specificity orders matching patterns: more literal segments first, then patterns without "**", then fewer single
// wildcards, then the longer pattern.
type specificity struct{ literals, singles, rest, length int }

func spec(pattern string) specificity {
	var s specificity
	for _, seg := range split(pattern) {
		switch seg {
		case "*":
			s.singles++
		case "**":
			s.rest = 1
		default:
			s.literals++
		}
	}
	s.length = len(pattern)
	return s
}

func (a specificity) better(b specificity) bool {
	if a.literals != b.literals {
		return a.literals > b.literals
	}
	if a.rest != b.rest {
		return a.rest < b.rest
	}
	if a.singles != b.singles {
		return a.singles < b.singles
	}
	return a.length > b.length
}

// Best returns the most specific pattern matching path. Ties are broken by lexical order for determinism.
func Best(patterns []string, path string) (string, bool) {
	best, found := "", false
	var bs specificity
	for _, p := range patterns {
		if !Match(p, path) {
			continue
		}
		s := spec(p)
		if !found || s.better(bs) || (!bs.better(s) && p < best) {
			best, bs, found = p, s, true
		}
	}
	return best, found
}
