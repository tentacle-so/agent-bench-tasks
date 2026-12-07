package policy

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"example.com/gatepol/internal/conf"
)

func load(t *testing.T, src string) (*Policy, *conf.File) {
	t.Helper()
	f, err := conf.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Defaults(f.Defaults)
	if err != nil {
		t.Fatal(err)
	}
	return d, f
}

func TestParseRate(t *testing.T) {
	r, err := ParseRate("10/min")
	if err != nil || r.N != 10 || r.Per != time.Minute || r.String() != "10/min" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ := ParseRate("5/s"); r.PerSecond() != 5 {
		t.Fatal("5/s")
	}
	for _, bad := range []string{"10", "x/min", "0/min", "-1/s", "3/week"} {
		if _, err := ParseRate(bad); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

func TestDefaultsAndTenant(t *testing.T) {
	d, f := load(t, `
defaults {
  limit /export 10/min burst 2
  limit /api/** 600/min
  timeout 30s
  header x-served-by gatepol
}
tenant acme {
  limit /export 5/min
  limit /reports 1/s burst 3
  timeout 5s
  header X-Served-By -
  header x-tenant-tier gold
  allow 10.0.0.0/8
  deny /admin/**
  plan enterprise
}`)
	if l, ok := d.LimitFor("/export"); !ok || l.Rate.N != 10 || l.Burst != 2 {
		t.Fatalf("defaults /export: %+v", l)
	}
	if d.Headers["X-Served-By"] != "gatepol" {
		t.Fatalf("header names are canonicalised: %v", d.Headers)
	}
	a, err := Resolve(d, f.Tenant("acme"))
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := a.LimitFor("/export"); l.Rate.N != 5 || l.Burst != 2 {
		t.Fatalf("acme /export: %+v (burst is inherited)", l)
	}
	if l, _ := a.LimitFor("/reports"); l.Capacity() != 4 {
		t.Fatalf("acme /reports: %+v", l)
	}
	if l, _ := a.LimitFor("/api/v1/users"); l.Rate.N != 600 {
		t.Fatalf("acme inherits /api/**: %+v", l)
	}
	if a.Timeout != 5*time.Second || a.Plan != "enterprise" || a.Tenant != "acme" {
		t.Fatalf("acme %+v", a)
	}
	if _, ok := a.Headers["X-Served-By"]; ok || a.Headers["X-Tenant-Tier"] != "gold" {
		t.Fatalf("acme headers %v", a.Headers)
	}
	if !a.Allows(netip.MustParseAddr("10.1.2.3")) || a.Allows(netip.MustParseAddr("192.168.1.1")) {
		t.Fatal("allow list")
	}
	if pat, ok := a.IsDenied("/admin/users"); !ok || pat != "/admin/**" {
		t.Fatal("deny")
	}
	if !d.Allows(netip.MustParseAddr("192.168.1.1")) {
		t.Fatal("empty allow list allows everyone")
	}
}

func TestUnlimitAndErrors(t *testing.T) {
	d, f := load(t, `
defaults {
  limit /export 10/min
}
tenant free {
  unlimit /export
}
tenant broken {
  unlimit /nothing
}
tenant badburst {
  limit /x 1/s burst many
}
tenant badroute {
  limit export 1/s
}`)
	p, err := Resolve(d, f.Tenant("free"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.LimitFor("/export"); ok {
		t.Fatal("unlimit")
	}
	for _, name := range []string{"broken", "badburst", "badroute"} {
		_, err := Resolve(d, f.Tenant(name))
		if se, ok := err.(*StmtError); !ok || se.Stmt.Line == 0 {
			t.Errorf("%s: want *StmtError with a line, got %v", name, err)
		}
	}
}

func TestAllowSingleAddress(t *testing.T) {
	d, f := load(t, "tenant x {\n allow 203.0.113.7\n allow 2001:db8::/32\n}")
	p, err := Resolve(d, f.Tenant("x"))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Allows(netip.MustParseAddr("203.0.113.7")) || p.Allows(netip.MustParseAddr("203.0.113.8")) {
		t.Fatal("single address")
	}
	if !p.Allows(netip.MustParseAddr("2001:db8::1")) {
		t.Fatal("v6 prefix")
	}
}

func TestDescribe(t *testing.T) {
	d, f := load(t, "defaults {\n limit /b 1/s\n limit /a 2/min burst 1\n}\ntenant t {\n plan gold\n deny /x\n}")
	p, _ := Resolve(d, f.Tenant("t"))
	want := "tenant t\n  plan gold\n  timeout 15s\n  limit /a 2/min burst 1\n  limit /b 1/s\n  deny /x\n"
	if got := p.Describe(); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if !strings.HasPrefix(d.Describe(), "tenant (defaults)\n") {
		t.Fatal(d.Describe())
	}
}
