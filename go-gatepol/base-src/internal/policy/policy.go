// Package policy turns configuration blocks into effective per-tenant policies.
//
// A tenant's policy is the defaults block with the tenant's statements applied on top, in order:
//
//	limit ROUTE RATE [burst N]  set the limit of ROUTE; an existing limit on the same route keeps its burst unless given
//	unlimit ROUTE               remove the limit of ROUTE
//	timeout D                   upstream timeout
//	header NAME VALUE           response header (VALUE "-" removes an inherited header)
//	allow CIDR                  restrict client addresses (allow lists from defaults and tenant are combined)
//	deny ROUTE                  block ROUTE for the tenant
//	plan NAME                   billing plan label
package policy

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"example.com/gatepol/internal/conf"
	"example.com/gatepol/internal/route"
)

// Policy is the effective policy of a tenant (or the defaults).
type Policy struct {
	Tenant  string
	Plan    string
	Timeout time.Duration
	Limits  map[string]*Limit // by route pattern
	Headers map[string]string
	Allow   []netip.Prefix
	Denied  map[string]bool // route patterns
}

// DefaultTimeout applies when no timeout statement is given.
const DefaultTimeout = 15 * time.Second

func empty() *Policy {
	return &Policy{Timeout: DefaultTimeout, Limits: map[string]*Limit{}, Headers: map[string]string{}, Denied: map[string]bool{}}
}

// Clone returns a copy of p that can be modified without affecting p.
func (p *Policy) Clone() *Policy {
	c := *p
	c.Limits = make(map[string]*Limit, len(p.Limits))
	for k, v := range p.Limits {
		c.Limits[k] = v
	}
	c.Headers = maps.Clone(p.Headers)
	c.Denied = maps.Clone(p.Denied)
	c.Allow = slices.Clone(p.Allow)
	return &c
}

// StmtError reports an invalid statement.
type StmtError struct {
	Stmt conf.Stmt
	Err  error
}

func (e *StmtError) Error() string {
	return fmt.Sprintf("line %d: %s: %v", e.Stmt.Line, e.Stmt.Keyword, e.Err)
}
func (e *StmtError) Unwrap() error { return e.Err }

// Defaults builds the defaults policy (b may be nil).
func Defaults(b *conf.Block) (*Policy, error) {
	p := empty()
	if b == nil {
		return p, nil
	}
	for _, s := range b.Stmts {
		if err := p.apply(s); err != nil {
			return nil, &StmtError{Stmt: s, Err: err}
		}
	}
	return p, nil
}

// Resolve builds the effective policy of a tenant from the defaults and the tenant's block.
func Resolve(defaults *Policy, b *conf.Block) (*Policy, error) {
	p := defaults.Clone()
	p.Tenant = b.Name
	for _, s := range b.Stmts {
		if err := p.apply(s); err != nil {
			return nil, &StmtError{Stmt: s, Err: err}
		}
	}
	return p, nil
}

func (p *Policy) apply(s conf.Stmt) error {
	a := s.Args
	switch s.Keyword {
	case "limit":
		if err := route.Validate(a[0]); err != nil {
			return err
		}
		r, err := ParseRate(a[1])
		if err != nil {
			return err
		}
		var burst *int
		if len(a) > 2 {
			if len(a) != 4 || a[2] != "burst" {
				return fmt.Errorf("want: limit ROUTE RATE [burst N]")
			}
			n, err := strconv.Atoi(a[3])
			if err != nil || n < 0 {
				return fmt.Errorf("burst %q: want a non-negative integer", a[3])
			}
			burst = &n
		}
		p.setLimit(a[0], r, burst)
	case "unlimit":
		if _, ok := p.Limits[a[0]]; !ok {
			return fmt.Errorf("no limit on %s to remove", a[0])
		}
		delete(p.Limits, a[0])
	case "timeout":
		d, err := time.ParseDuration(a[0])
		if err != nil || d <= 0 {
			return fmt.Errorf("timeout %q: want a positive duration", a[0])
		}
		p.Timeout = d
	case "header":
		name := httpHeaderName(a[0])
		if a[1] == "-" {
			delete(p.Headers, name)
		} else {
			p.Headers[name] = a[1]
		}
	case "allow":
		pfx, err := netip.ParsePrefix(a[0])
		if err != nil {
			addr, aerr := netip.ParseAddr(a[0])
			if aerr != nil {
				return fmt.Errorf("allow %q: want an address or CIDR", a[0])
			}
			pfx = netip.PrefixFrom(addr, addr.BitLen())
		}
		p.Allow = append(p.Allow, pfx.Masked())
	case "deny":
		if err := route.Validate(a[0]); err != nil {
			return err
		}
		p.Denied[a[0]] = true
	case "plan":
		p.Plan = a[0]
	default:
		return fmt.Errorf("unsupported statement")
	}
	return nil
}

// setLimit sets the limit of a route. Re-limiting a route that already has a limit (usually one inherited from the
// defaults) only changes what the statement specifies: the burst is kept unless given.
func (p *Policy) setLimit(pattern string, r Rate, burst *int) {
	if l, ok := p.Limits[pattern]; ok {
		l.Rate = r
		if burst != nil {
			l.Burst = *burst
		}
		return
	}
	l := &Limit{Route: pattern, Rate: r}
	if burst != nil {
		l.Burst = *burst
	}
	p.Limits[pattern] = l
}

func httpHeaderName(s string) string {
	parts := strings.Split(strings.ToLower(s), "-")
	for i, w := range parts {
		if w != "" {
			parts[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(parts, "-")
}

// LimitFor returns the limit that applies to a request path: the most specific matching route pattern.
func (p *Policy) LimitFor(path string) (Limit, bool) {
	pats := make([]string, 0, len(p.Limits))
	for k := range p.Limits {
		pats = append(pats, k)
	}
	best, ok := route.Best(pats, path)
	if !ok {
		return Limit{}, false
	}
	return *p.Limits[best], true
}

// IsDenied reports whether a deny statement matches path.
func (p *Policy) IsDenied(path string) (string, bool) {
	for pat := range p.Denied {
		if route.Match(pat, path) {
			return pat, true
		}
	}
	return "", false
}

// Allows reports whether the client address passes the allow list (an empty list allows everyone).
func (p *Policy) Allows(a netip.Addr) bool {
	if len(p.Allow) == 0 {
		return true
	}
	for _, pfx := range p.Allow {
		if pfx.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

// Describe renders the policy for humans (sorted, stable).
func (p *Policy) Describe() string {
	var b strings.Builder
	name := p.Tenant
	if name == "" {
		name = "(defaults)"
	}
	fmt.Fprintf(&b, "tenant %s\n", name)
	if p.Plan != "" {
		fmt.Fprintf(&b, "  plan %s\n", p.Plan)
	}
	fmt.Fprintf(&b, "  timeout %s\n", p.Timeout)
	keys := make([]string, 0, len(p.Limits))
	for k := range p.Limits {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "  limit %s\n", p.Limits[k])
	}
	hs := make([]string, 0, len(p.Headers))
	for k := range p.Headers {
		hs = append(hs, k)
	}
	sort.Strings(hs)
	for _, k := range hs {
		fmt.Fprintf(&b, "  header %s %q\n", k, p.Headers[k])
	}
	for _, a := range p.Allow {
		fmt.Fprintf(&b, "  allow %s\n", a)
	}
	ds := make([]string, 0, len(p.Denied))
	for k := range p.Denied {
		ds = append(ds, k)
	}
	sort.Strings(ds)
	for _, d := range ds {
		fmt.Fprintf(&b, "  deny %s\n", d)
	}
	return b.String()
}
