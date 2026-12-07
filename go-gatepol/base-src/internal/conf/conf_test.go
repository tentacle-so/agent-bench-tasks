package conf

import (
	"errors"
	"strings"
	"testing"
)

const sample = `
# edge gateway
defaults {
  limit /export 10/min burst 2
  limit /api/** 600/min
  timeout 30s
  header X-Served-By "gatepol \"edge\""
}

tenant acme {
  limit /export 5/min   # contract limit
  allow 10.0.0.0/8
}
tenant "beta corp" {
  timeout 10s
}
`

func TestParseSample(t *testing.T) {
	f, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if f.Defaults == nil || len(f.Defaults.Stmts) != 4 {
		t.Fatalf("defaults: %+v", f.Defaults)
	}
	h := f.Defaults.Stmts[3]
	if h.Keyword != "header" || h.Args[1] != `gatepol "edge"` || h.Line != 7 {
		t.Fatalf("header stmt %+v", h)
	}
	if len(f.Tenants) != 2 || f.Tenants[0].Name != "acme" || f.Tenants[1].Name != "beta corp" {
		t.Fatalf("tenants %+v", f.Tenants)
	}
	if b := f.Tenant("beta corp"); b == nil || b.Stmts[0].Args[0] != "10s" {
		t.Fatalf("Tenant lookup: %+v", b)
	}
	if f.Tenant("nope") != nil {
		t.Fatal("unknown tenant must be nil")
	}
	l := f.Tenants[0].Stmts[0]
	if strings.Join(l.Args, " ") != "/export 5/min" {
		t.Fatalf("comment not stripped: %v", l.Args)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"unknown block":    "server {\n}",
		"two defaults":     "defaults {\n}\ndefaults {\n}",
		"dup tenant":       "tenant a {\n}\ntenant a {\n}",
		"unknown stmt":     "tenant a {\n  frobnicate x\n}",
		"arity":            "tenant a {\n  timeout\n}",
		"too many":         "tenant a {\n  limit /x 1/s burst 2 extra\n}",
		"unterminated":     "tenant a {\n  header X \"abc\n}",
		"bad escape":       "tenant a {\n  header X \"a\\nb\"\n}",
		"eof in block":     "tenant a {\n  timeout 1s\n",
		"missing brace":    "tenant a\n  timeout 1s\n}",
		"two stmts a line": "tenant a { timeout 1s { }",
	}
	for name, src := range cases {
		_, err := Parse(src)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: want *SyntaxError, got %v", name, err)
		}
	}
}

func TestParseErrorPosition(t *testing.T) {
	_, err := Parse("defaults {\n  timeout 1s\n  bogus 1\n}")
	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 3 || se.Col != 3 {
		t.Fatalf("got %v", err)
	}
}

func TestEmptyAndCommentsOnly(t *testing.T) {
	f, err := Parse("# nothing here\n\n   \n")
	if err != nil || f.Defaults != nil || len(f.Tenants) != 0 {
		t.Fatalf("%+v %v", f, err)
	}
}
