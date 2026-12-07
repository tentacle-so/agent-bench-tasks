package metrics

import (
	"bytes"
	"testing"
)

func TestNameSortsLabels(t *testing.T) {
	if got := Name("x", "b", "2", "a", "1"); got != `x{a="1",b="2"}` {
		t.Fatalf("got %s", got)
	}
	if got := Name("plain"); got != "plain" {
		t.Fatalf("got %s", got)
	}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	r.Counter("b_total").Add(3)
	r.Counter("b_total").Inc()
	r.Gauge("a_workers").Set(7)
	if r.Value("b_total") != 4 || r.Value("a_workers") != 7 || r.Value("nope") != 0 {
		t.Fatal("values")
	}
	var buf bytes.Buffer
	r.WriteText(&buf)
	if buf.String() != "a_workers 7\nb_total 4\n" {
		t.Fatalf("dump %q", buf.String())
	}
}
