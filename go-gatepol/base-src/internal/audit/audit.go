// Package audit keeps the most recent gateway decisions in a ring buffer.
package audit

import (
	"fmt"
	"io"
	"sort"
	"sync"
	"time"
)

// Entry is one decision.
type Entry struct {
	At     time.Time
	Tenant string
	Method string
	Path   string
	Status int
	Reason string
}

func (e Entry) String() string {
	return fmt.Sprintf("%s %s %s %s %d %s", e.At.UTC().Format(time.RFC3339), e.Tenant, e.Method, e.Path, e.Status, e.Reason)
}

// Log is a fixed-size ring of entries plus per-tenant status counters that never wrap.
type Log struct {
	mu     sync.Mutex
	ring   []Entry
	next   int
	full   bool
	counts map[string]map[int]int
}

// New returns a log keeping the last n entries (n >= 1).
func New(n int) *Log {
	if n < 1 {
		n = 1
	}
	return &Log{ring: make([]Entry, n), counts: map[string]map[int]int{}}
}

// Add records an entry.
func (l *Log) Add(e Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ring[l.next] = e
	l.next = (l.next + 1) % len(l.ring)
	if l.next == 0 {
		l.full = true
	}
	m := l.counts[e.Tenant]
	if m == nil {
		m = map[int]int{}
		l.counts[e.Tenant] = m
	}
	m[e.Status]++
}

// Recent returns the kept entries, oldest first.
func (l *Log) Recent() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.full {
		return append([]Entry(nil), l.ring[:l.next]...)
	}
	out := make([]Entry, 0, len(l.ring))
	out = append(out, l.ring[l.next:]...)
	return append(out, l.ring[:l.next]...)
}

// Count returns how many decisions of a tenant had the given status (all statuses when status is 0).
func (l *Log) Count(tenant string, status int) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for s, c := range l.counts[tenant] {
		if status == 0 || s == status {
			n += c
		}
	}
	return n
}

// Summary writes one line per tenant: "tenant total=N 200=a 403=b 429=c", tenants sorted.
func (l *Log) Summary(w io.Writer) error {
	l.mu.Lock()
	tenants := make([]string, 0, len(l.counts))
	for t := range l.counts {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	lines := make([]string, 0, len(tenants))
	for _, t := range tenants {
		m := l.counts[t]
		codes := make([]int, 0, len(m))
		total := 0
		for c, n := range m {
			codes = append(codes, c)
			total += n
		}
		sort.Ints(codes)
		s := fmt.Sprintf("%s total=%d", t, total)
		for _, c := range codes {
			s += fmt.Sprintf(" %d=%d", c, m[c])
		}
		lines = append(lines, s)
	}
	l.mu.Unlock()
	for _, s := range lines {
		if _, err := fmt.Fprintln(w, s); err != nil {
			return err
		}
	}
	return nil
}
