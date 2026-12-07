package audit

import (
	"bytes"
	"testing"
	"time"
)

func TestRingKeepsLast(t *testing.T) {
	l := New(3)
	for i := 0; i < 5; i++ {
		l.Add(Entry{Tenant: "a", Status: 200 + i, At: time.Unix(int64(i), 0)})
	}
	r := l.Recent()
	if len(r) != 3 || r[0].Status != 202 || r[2].Status != 204 {
		t.Fatalf("recent %+v", r)
	}
	if l.Count("a", 0) != 5 || l.Count("a", 203) != 1 || l.Count("b", 0) != 0 {
		t.Fatal("counts must not wrap with the ring")
	}
}

func TestSummary(t *testing.T) {
	l := New(10)
	l.Add(Entry{Tenant: "b", Status: 429})
	l.Add(Entry{Tenant: "a", Status: 200})
	l.Add(Entry{Tenant: "b", Status: 200})
	var buf bytes.Buffer
	l.Summary(&buf)
	if buf.String() != "a total=1 200=1\nb total=2 200=1 429=1\n" {
		t.Fatalf("%q", buf.String())
	}
}
