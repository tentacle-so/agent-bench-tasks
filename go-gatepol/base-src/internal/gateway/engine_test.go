package gateway

import (
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)

func loadSample(t *testing.T, opt Options) *Engine {
	t.Helper()
	b, err := os.ReadFile("../../testdata/gw.conf")
	if err != nil {
		t.Fatal(err)
	}
	e, err := Load(string(b), opt)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func req(tenant, path, addr string, at time.Time) Request {
	r := Request{Tenant: tenant, Method: "GET", Path: path, At: at}
	if addr != "" {
		r.Addr = netip.MustParseAddr(addr)
	}
	return r
}

func TestAllowListAndDeny(t *testing.T) {
	e := loadSample(t, Options{})
	if d := e.Decide(req("internal", "/api/x", "10.2.3.4", t0)); !d.Allow || d.Reason != "no limit" {
		t.Fatalf("internal from 10/8: %+v", d)
	}
	if d := e.Decide(req("internal", "/api/x", "8.8.8.8", t0)); d.Status != 403 || !strings.Contains(d.Reason, "not allowed") {
		t.Fatalf("internal from outside: %+v", d)
	}
	if d := e.Decide(req("partner-x", "/admin/users", "", t0)); d.Status != 403 || d.Reason != "route denied by /admin/**" {
		t.Fatalf("deny: %+v", d)
	}
}

func TestRateLimitPartner(t *testing.T) {
	e := loadSample(t, Options{})
	allowed := 0
	for i := 0; i < 200; i++ {
		if e.Decide(req("partner-x", "/api/v1/items", "", t0)).Allow {
			allowed++
		}
	}
	if allowed != 170 { // 120/min + inherited burst 50
		t.Fatalf("allowed %d, want 170", allowed)
	}
	d := e.Decide(req("partner-x", "/api/v1/items", "", t0))
	if d.Status != 429 || d.Reason != "rate limit 120/min burst 50 exceeded on /api/** (retry in 500ms)" || d.Headers["Retry-After"] != "1" {
		t.Fatalf("429: %+v", d)
	}
	if d := e.Decide(req("partner-x", "/api/v1/items", "", t0.Add(time.Second))); !d.Allow {
		t.Fatalf("refilled after 1s: %+v", d)
	}
}

func TestHeaders(t *testing.T) {
	e := loadSample(t, Options{})
	d := e.Decide(req("partner-x", "/login", "", t0))
	got := strings.Join(SortedHeaders(d.Headers), "|")
	if got != "X-Partner: x|X-Ratelimit-Limit: 5|X-Ratelimit-Remaining: 4|X-Served-By: gatepol edge" {
		t.Fatalf("headers %s", got)
	}
}

func TestUnknownTenant(t *testing.T) {
	e := loadSample(t, Options{})
	d := e.Decide(req("who", "/login", "", t0))
	if !d.Allow || d.Tenant != Anonymous || d.Limit == nil || d.Limit.Rate.N != 5 {
		t.Fatalf("anonymous: %+v", d)
	}
	strict := loadSample(t, Options{RejectUnknown: true})
	if d := strict.Decide(req("who", "/login", "", t0)); d.Status != 401 {
		t.Fatalf("strict: %+v", d)
	}
}

func TestReloadKeepsOldOnError(t *testing.T) {
	e := loadSample(t, Options{})
	if err := e.Reload("tenant x {\n limit /a nope\n}"); err == nil {
		t.Fatal("want error")
	}
	if e.Version() != 1 || len(e.Tenants()) != 2 {
		t.Fatalf("version %d tenants %v", e.Version(), e.Tenants())
	}
	if err := e.Reload("tenant only {\n timeout 1s\n}"); err != nil {
		t.Fatal(err)
	}
	if e.Version() != 2 || e.Tenants()[0] != "only" || e.Policy("only").Timeout != time.Second {
		t.Fatal("reload")
	}
}

func TestExplain(t *testing.T) {
	e := loadSample(t, Options{})
	s := e.Explain("partner-x", "/api/v2/things")
	if !strings.Contains(s, "limited by /api/** 120/min burst 50 (bucket 170)") || !strings.HasPrefix(s, "tenant partner-x\n  plan partner\n") {
		t.Fatalf("explain:\n%s", s)
	}
	if s := e.Explain("internal", "/api/x"); !strings.HasSuffix(s, "  no limit\n") {
		t.Fatalf("explain:\n%s", s)
	}
}

func TestAuditCounts(t *testing.T) {
	e := loadSample(t, Options{AuditSize: 4})
	for i := 0; i < 7; i++ {
		e.Decide(req("partner-x", "/login", "", t0))
	}
	if e.Audit().Count("partner-x", 200) != 5 || e.Audit().Count("partner-x", 429) != 2 || len(e.Audit().Recent()) != 4 {
		t.Fatalf("audit %+v", e.Audit().Recent())
	}
}
