// Package gateway decides, for each request, whether the edge gateway lets it through.
//
// Decision order: tenant lookup (unknown tenants use the defaults policy, as tenant "anonymous", unless
// Options.RejectUnknown) → client address allow list (403) → deny rules (403) → rate limit of the most specific
// limited route (429) → allowed (200, with the policy's headers and rate-limit headers).
package gateway

import (
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"sync"
	"time"

	"example.com/gatepol/internal/audit"
	"example.com/gatepol/internal/conf"
	"example.com/gatepol/internal/policy"
	"example.com/gatepol/internal/ratelimit"
)

// Anonymous is the tenant name used for requests without a known tenant.
const Anonymous = "anonymous"

// Request is what the gateway sees of a request.
type Request struct {
	Tenant string
	Method string
	Path   string
	Addr   netip.Addr
	At     time.Time
}

// Decision is the gateway's answer.
type Decision struct {
	Allow      bool
	Status     int
	Reason     string
	Tenant     string // effective tenant (Anonymous for unknown tenants)
	Limit      *policy.Limit
	Remaining  int
	RetryAfter time.Duration
	Timeout    time.Duration
	Headers    map[string]string
}

// Options configure an Engine.
type Options struct {
	RejectUnknown bool          // 401 for unknown tenants instead of the defaults policy
	AuditSize     int           // decisions kept by the audit log (default 1000)
	IdleBuckets   time.Duration // forget rate-limit buckets idle this long (default 10m)
}

// Engine holds the loaded policies. Decide is safe for concurrent use with Reload.
type Engine struct {
	mu       sync.RWMutex
	opt      Options
	defaults *policy.Policy
	tenants  map[string]*policy.Policy
	order    []string
	version  int
	lim      *ratelimit.Limiter
	audit    *audit.Log
}

// Load parses src and builds an engine.
func Load(src string, opt Options) (*Engine, error) {
	if opt.AuditSize <= 0 {
		opt.AuditSize = 1000
	}
	e := &Engine{opt: opt, lim: ratelimit.New(opt.IdleBuckets), audit: audit.New(opt.AuditSize)}
	if err := e.Reload(src); err != nil {
		return nil, err
	}
	return e, nil
}

func build(src string) (*policy.Policy, map[string]*policy.Policy, []string, error) {
	f, err := conf.Parse(src)
	if err != nil {
		return nil, nil, nil, err
	}
	d, err := policy.Defaults(f.Defaults)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("defaults: %w", err)
	}
	ts := make(map[string]*policy.Policy, len(f.Tenants))
	order := make([]string, 0, len(f.Tenants))
	for _, b := range f.Tenants {
		p, err := policy.Resolve(d, b)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("tenant %s: %w", b.Name, err)
		}
		ts[b.Name] = p
		order = append(order, b.Name)
	}
	return d, ts, order, nil
}

// Reload replaces the policies atomically. On error the previous policies stay in force. Rate-limit buckets survive a
// reload unless their limit changed.
func (e *Engine) Reload(src string) error {
	d, ts, order, err := build(src)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.defaults, e.tenants, e.order = d, ts, order
	e.version++
	e.mu.Unlock()
	return nil
}

// Version counts successful loads.
func (e *Engine) Version() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.version
}

// Tenants lists the configured tenants in file order.
func (e *Engine) Tenants() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]string(nil), e.order...)
}

// Policy returns a copy of the effective policy of a tenant (the defaults for "" or an unknown tenant).
func (e *Engine) Policy(tenant string) *policy.Policy {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if p, ok := e.tenants[tenant]; ok {
		return p.Clone()
	}
	return e.defaults.Clone()
}

// Audit returns the audit log.
func (e *Engine) Audit() *audit.Log { return e.audit }

// Decide evaluates one request.
func (e *Engine) Decide(r Request) Decision {
	e.mu.RLock()
	p, known := e.tenants[r.Tenant]
	if !known {
		p = e.defaults
	}
	e.mu.RUnlock()

	d := Decision{Tenant: r.Tenant, Timeout: p.Timeout}
	if !known {
		d.Tenant = Anonymous
	}
	switch {
	case !known && e.opt.RejectUnknown:
		d.Status, d.Reason = 401, fmt.Sprintf("unknown tenant %q", r.Tenant)
	case r.Addr.IsValid() && !p.Allows(r.Addr):
		d.Status, d.Reason = 403, "client address "+r.Addr.String()+" not allowed"
	default:
		if pat, denied := p.IsDenied(r.Path); denied {
			d.Status, d.Reason = 403, "route denied by "+pat
			break
		}
		l, limited := p.LimitFor(r.Path)
		if !limited {
			d.Allow, d.Status, d.Reason = true, 200, "no limit"
			break
		}
		lc := l
		d.Limit = &lc
		res := e.lim.Take(d.Tenant, l, r.At)
		d.Remaining, d.RetryAfter = res.Remaining, res.RetryAfter
		if !res.Allowed {
			d.Status = 429
			d.Reason = fmt.Sprintf("rate limit %s burst %d exceeded on %s (retry in %s)", l.Rate, l.Burst, l.Route, res.RetryAfter)
			break
		}
		d.Allow, d.Status, d.Reason = true, 200, "within "+l.String()
	}
	if d.Allow {
		d.Headers = make(map[string]string, len(p.Headers)+2)
		for k, v := range p.Headers {
			d.Headers[k] = v
		}
		if d.Limit != nil {
			d.Headers["X-Ratelimit-Limit"] = strconv.Itoa(d.Limit.Capacity())
			d.Headers["X-Ratelimit-Remaining"] = strconv.Itoa(d.Remaining)
		}
	} else if d.Status == 429 {
		d.Headers = map[string]string{"Retry-After": strconv.Itoa(int((d.RetryAfter + time.Second - 1) / time.Second))}
	}
	e.audit.Add(audit.Entry{At: r.At, Tenant: d.Tenant, Method: r.Method, Path: r.Path, Status: d.Status, Reason: d.Reason})
	return d
}

// Explain describes the effective policy of a tenant and, if path is not empty, which rules apply to it.
func (e *Engine) Explain(tenant, path string) string {
	p := e.Policy(tenant)
	s := p.Describe()
	if path == "" {
		return s
	}
	s += "path " + path + ":\n"
	if pat, ok := p.IsDenied(path); ok {
		return s + "  denied by " + pat + "\n"
	}
	if l, ok := p.LimitFor(path); ok {
		return s + fmt.Sprintf("  limited by %s (bucket %d)\n", l, l.Capacity())
	}
	return s + "  no limit\n"
}

// SortedHeaders renders headers as "K: V" lines in key order (for logs and tests).
func SortedHeaders(h map[string]string) []string {
	out := make([]string, 0, len(h))
	for k, v := range h {
		out = append(out, k+": "+v)
	}
	sort.Strings(out)
	return out
}
