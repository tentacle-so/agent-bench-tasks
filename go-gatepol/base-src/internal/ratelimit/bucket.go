// Package ratelimit implements token buckets keyed by (tenant, route pattern).
//
// A bucket for limit "N/per burst B" holds up to N+B tokens and refills continuously at N tokens per period. A request
// takes one token; when the bucket is empty the request is rejected and RetryAfter tells when the next token arrives.
// Time is passed in explicitly (the request timestamp) so replays of access logs behave like the live traffic did.
package ratelimit

import (
	"math"
	"sort"
	"sync"
	"time"

	"example.com/gatepol/internal/policy"
)

type bucket struct {
	tokens   float64
	last     time.Time
	capacity float64
	refill   float64 // tokens per second
	sig      string  // limit signature; a changed limit resets the bucket
}

func signature(l policy.Limit) string { return l.String() }

func (b *bucket) advance(now time.Time) {
	if now.After(b.last) {
		b.tokens = math.Min(b.capacity, b.tokens+now.Sub(b.last).Seconds()*b.refill)
		b.last = now
	}
}

// Result is the outcome of Take.
type Result struct {
	Allowed    bool
	Remaining  int           // whole tokens left after this request
	RetryAfter time.Duration // when rejected: time until one token is available
}

// Limiter holds the buckets. It is safe for concurrent use.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	idle    time.Duration
}

// New returns a limiter that forgets buckets idle for longer than idle (0 = 10 minutes).
func New(idle time.Duration) *Limiter {
	if idle <= 0 {
		idle = 10 * time.Minute
	}
	return &Limiter{buckets: map[string]*bucket{}, idle: idle}
}

func key(tenant, route string) string { return tenant + "\x00" + route }

// Take consumes one token from the (tenant, l.Route) bucket at time now.
func (lim *Limiter) Take(tenant string, l policy.Limit, now time.Time) Result {
	lim.mu.Lock()
	defer lim.mu.Unlock()
	k := key(tenant, l.Route)
	sig := signature(l)
	b, ok := lim.buckets[k]
	if !ok || b.sig != sig {
		b = &bucket{tokens: float64(l.Capacity()), last: now, capacity: float64(l.Capacity()), refill: l.Rate.PerSecond(), sig: sig}
		lim.buckets[k] = b
	}
	b.advance(now)
	if b.tokens >= 1 {
		b.tokens--
		return Result{Allowed: true, Remaining: int(b.tokens)}
	}
	need := (1 - b.tokens) / b.refill
	return Result{Allowed: false, RetryAfter: time.Duration(math.Ceil(need*1000-1e-6)) * time.Millisecond} // epsilon: float noise must not add 1ms
}

// Peek reports the whole tokens available in a bucket at time now without consuming (capacity if unknown).
func (lim *Limiter) Peek(tenant string, l policy.Limit, now time.Time) int {
	lim.mu.Lock()
	defer lim.mu.Unlock()
	b, ok := lim.buckets[key(tenant, l.Route)]
	if !ok || b.sig != signature(l) {
		return l.Capacity()
	}
	c := *b
	c.advance(now)
	return int(c.tokens)
}

// Sweep drops buckets idle since before now-idle and returns how many were dropped.
func (lim *Limiter) Sweep(now time.Time) int {
	lim.mu.Lock()
	defer lim.mu.Unlock()
	n := 0
	for k, b := range lim.buckets {
		if now.Sub(b.last) > lim.idle {
			delete(lim.buckets, k)
			n++
		}
	}
	return n
}

// Reset drops every bucket of a tenant (all tenants when tenant is "").
func (lim *Limiter) Reset(tenant string) {
	lim.mu.Lock()
	defer lim.mu.Unlock()
	for k := range lim.buckets {
		if tenant == "" || k[:indexNul(k)] == tenant {
			delete(lim.buckets, k)
		}
	}
}

func indexNul(k string) int {
	for i := 0; i < len(k); i++ {
		if k[i] == 0 {
			return i
		}
	}
	return len(k)
}

// Keys lists the live bucket keys as "tenant route", sorted (for debugging).
func (lim *Limiter) Keys() []string {
	lim.mu.Lock()
	defer lim.mu.Unlock()
	out := make([]string, 0, len(lim.buckets))
	for k := range lim.buckets {
		i := indexNul(k)
		out = append(out, k[:i]+" "+k[i+1:])
	}
	sort.Strings(out)
	return out
}
