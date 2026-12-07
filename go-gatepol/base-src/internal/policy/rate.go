package policy

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Rate is N requests per Per.
type Rate struct {
	N   int
	Per time.Duration
}

var units = map[string]time.Duration{"s": time.Second, "sec": time.Second, "min": time.Minute, "m": time.Minute, "h": time.Hour, "hour": time.Hour}

// ParseRate parses "10/min", "5/s", "1000/h".
func ParseRate(s string) (Rate, error) {
	n, u, ok := strings.Cut(s, "/")
	if !ok {
		return Rate{}, fmt.Errorf("rate %q: want N/unit", s)
	}
	v, err := strconv.Atoi(n)
	if err != nil || v <= 0 {
		return Rate{}, fmt.Errorf("rate %q: count must be a positive integer", s)
	}
	per, ok := units[u]
	if !ok {
		return Rate{}, fmt.Errorf("rate %q: unknown unit %q", s, u)
	}
	return Rate{N: v, Per: per}, nil
}

func (r Rate) String() string {
	switch r.Per {
	case time.Second:
		return fmt.Sprintf("%d/s", r.N)
	case time.Minute:
		return fmt.Sprintf("%d/min", r.N)
	case time.Hour:
		return fmt.Sprintf("%d/h", r.N)
	}
	return fmt.Sprintf("%d/%s", r.N, r.Per)
}

// PerSecond is the refill rate in tokens per second.
func (r Rate) PerSecond() float64 { return float64(r.N) / r.Per.Seconds() }

// Limit is a rate limit on a route pattern.
type Limit struct {
	Route string
	Rate  Rate
	Burst int // extra requests allowed on top of Rate.N when the bucket is full
}

func (l Limit) String() string {
	s := l.Route + " " + l.Rate.String()
	if l.Burst > 0 {
		s += fmt.Sprintf(" burst %d", l.Burst)
	}
	return s
}

// Capacity is the bucket size: Rate.N + Burst.
func (l Limit) Capacity() int { return l.Rate.N + l.Burst }
