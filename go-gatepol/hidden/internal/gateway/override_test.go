package gateway

import (
	"strings"
	"testing"
	"time"
)

const issueConf = `
defaults {
  limit /export 10/min burst 2
  limit /api/** 600/min burst 50
  timeout 30s
}
tenant acme {
  limit /export 5/min
  allow 10.0.0.0/8
  plan enterprise
}
tenant beta {
  timeout 10s
  plan standard
}
`

func mustLoad(t *testing.T, src string) *Engine {
	t.Helper()
	e, err := Load(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// burst counts how many back-to-back requests (same instant) are allowed before the first 429.
func burst(e *Engine, tenant, path string, at time.Time) (int, Decision) {
	for i := 0; i < 1000; i++ {
		d := e.Decide(Request{Tenant: tenant, Method: "GET", Path: path, At: at})
		if !d.Allow {
			return i, d
		}
	}
	return 1000, Decision{}
}

func TestOtherTenantKeepsDefaultLimit(t *testing.T) {
	e := mustLoad(t, issueConf)
	n, d := burst(e, "beta", "/export", t0)
	if n != 12 {
		t.Fatalf("beta got %d requests through on /export, want 12 (default 10/min burst 2); 429 reason: %s", n, d.Reason)
	}
	if !strings.Contains(d.Reason, "10/min burst 2") {
		t.Fatalf("beta 429 reason %q", d.Reason)
	}
}

func TestOverrideStillApplies(t *testing.T) {
	e := mustLoad(t, issueConf)
	n, d := burst(e, "acme", "/export", t0)
	if n != 7 || !strings.Contains(d.Reason, "5/min burst 2") {
		t.Fatalf("acme: %d through, reason %q (want 7: 5/min with the inherited burst 2)", n, d.Reason)
	}
}

func TestDefaultsAndAnonymousUnchanged(t *testing.T) {
	e := mustLoad(t, issueConf)
	if l, ok := e.Policy("").LimitFor("/export"); !ok || l.Rate.N != 10 || l.Burst != 2 {
		t.Fatalf("defaults /export after load: %+v", l)
	}
	n, _ := burst(e, "someone-else", "/export", t0)
	if n != 12 {
		t.Fatalf("anonymous: %d through, want 12", n)
	}
}

func TestSampleConfigAnonymousAPI(t *testing.T) {
	e := loadSample(t, Options{})
	d := e.Decide(req("nobody", "/api/v1/items", "", t0))
	if !d.Allow || d.Limit == nil || d.Limit.Rate.N != 600 || d.Limit.Burst != 50 {
		t.Fatalf("anonymous /api/** must be the default 600/min burst 50, got %+v", d.Limit)
	}
	if s := e.Explain("", "/api/x"); !strings.Contains(s, "limited by /api/** 600/min burst 50") {
		t.Fatalf("explain defaults:\n%s", s)
	}
}

// Every tenant's effective policy must not depend on which other tenants are configured, or in which order.
func TestTenantOrderIndependent(t *testing.T) {
	defaults := "defaults {\n  limit /export 10/min burst 2\n  limit /api/** 600/min burst 50\n  header X-A a\n}\n"
	tenants := map[string]string{
		"acme":  "tenant acme {\n  limit /export 5/min\n  limit /api/** 100/min burst 0\n}\n",
		"beta":  "tenant beta {\n  timeout 10s\n}\n",
		"gamma": "tenant gamma {\n  limit /export 20/min burst 0\n  header X-A -\n}\n",
		"delta": "tenant delta {\n  limit /export 1/s\n  unlimit /api/**\n}\n",
	}
	alone := map[string]string{}
	for name, block := range tenants {
		alone[name] = mustLoad(t, defaults+block).Explain(name, "/export")
	}
	orders := [][]string{
		{"acme", "beta", "gamma", "delta"},
		{"delta", "gamma", "beta", "acme"},
		{"gamma", "acme", "delta", "beta"},
		{"beta", "delta", "acme", "gamma"},
	}
	for _, o := range orders {
		src := defaults
		for _, n := range o {
			src += tenants[n]
		}
		e := mustLoad(t, src)
		for _, n := range o {
			if got := e.Explain(n, "/export"); got != alone[n] {
				t.Fatalf("order %v: tenant %s\n%s\nwant (tenant configured alone)\n%s", o, n, got, alone[n])
			}
		}
		if got := e.Explain("", "/export"); !strings.Contains(got, "limit /export 10/min burst 2") || !strings.Contains(got, "limit /api/** 600/min burst 50") {
			t.Fatalf("order %v: defaults changed:\n%s", o, got)
		}
	}
}

func TestReloadDoesNotCompound(t *testing.T) {
	e := mustLoad(t, issueConf)
	for i := 0; i < 3; i++ {
		if err := e.Reload(issueConf); err != nil {
			t.Fatal(err)
		}
	}
	changed := strings.Replace(issueConf, "limit /export 5/min", "limit /export 3/min burst 1", 1)
	if err := e.Reload(changed); err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Hour)
	if n, d := burst(e, "beta", "/export", at); n != 12 {
		t.Fatalf("beta after reloads: %d through (%s)", n, d.Reason)
	}
	if n, _ := burst(e, "acme", "/export", at); n != 4 {
		t.Fatalf("acme after reload to 3/min burst 1: %d through, want 4", n)
	}
}

func TestPolicyCopyIsIndependent(t *testing.T) {
	e := mustLoad(t, issueConf)
	p := e.Policy("beta")
	before := e.Explain("beta", "/export")
	p.Timeout = time.Nanosecond
	p.Headers["X-Mutated"] = "1"
	if got := e.Explain("beta", "/export"); got != before {
		t.Fatalf("mutating Policy() copy changed the engine:\n%s\nvs\n%s", got, before)
	}
}
