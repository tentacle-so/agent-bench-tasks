package policy

import "testing"

const base = `
defaults {
  limit /export 10/min burst 2
  limit /api/** 600/min burst 50
}
tenant acme {
  limit /export 5/min
  limit /api/** 100/min burst 5
}
tenant beta {
  limit /export 30/min
}
tenant plain {
  plan free
}
`

func TestResolveDoesNotModifyDefaults(t *testing.T) {
	d, f := load(t, base)
	before := d.Describe()
	for _, name := range []string{"acme", "beta", "plain"} {
		if _, err := Resolve(d, f.Tenant(name)); err != nil {
			t.Fatal(err)
		}
		if got := d.Describe(); got != before {
			t.Fatalf("resolving %s changed the defaults:\n%s\nwas\n%s", name, got, before)
		}
	}
}

func TestResolvedTenantsAreIndependent(t *testing.T) {
	d, f := load(t, base)
	acme, _ := Resolve(d, f.Tenant("acme"))
	beta, _ := Resolve(d, f.Tenant("beta"))
	plain, _ := Resolve(d, f.Tenant("plain"))
	check := func(p *Policy, path string, n, b int) {
		t.Helper()
		l, ok := p.LimitFor(path)
		if !ok || l.Rate.N != n || l.Burst != b {
			t.Fatalf("%s %s: got %+v, want %d burst %d", p.Tenant, path, l, n, b)
		}
	}
	check(acme, "/export", 5, 2)
	check(acme, "/api/v1", 100, 5)
	check(beta, "/export", 30, 2)
	check(beta, "/api/v1", 600, 50)
	check(plain, "/export", 10, 2)
	check(plain, "/api/v1", 600, 50)
}

func TestCloneIsDeep(t *testing.T) {
	d, f := load(t, base)
	c := d.Clone()
	acme, _ := Resolve(c, f.Tenant("acme"))
	_ = acme
	if l, _ := d.LimitFor("/export"); l.Rate.N != 10 {
		t.Fatalf("resolving on a clone changed the original: %+v", l)
	}
	if l, _ := c.LimitFor("/export"); l.Rate.N != 10 {
		t.Fatalf("Resolve changed the policy it was given: %+v", l)
	}
}
