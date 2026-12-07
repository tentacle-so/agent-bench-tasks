package ratelimit

import (
	"testing"
	"time"

	"example.com/gatepol/internal/policy"
)

var t0 = time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)

func lim(route string, n int, per time.Duration, burst int) policy.Limit {
	return policy.Limit{Route: route, Rate: policy.Rate{N: n, Per: per}, Burst: burst}
}

func TestBurstThenReject(t *testing.T) {
	l := New(0)
	x := lim("/export", 10, time.Minute, 2)
	for i := 0; i < 12; i++ {
		if r := l.Take("acme", x, t0); !r.Allowed {
			t.Fatalf("request %d rejected", i+1)
		}
	}
	r := l.Take("acme", x, t0)
	if r.Allowed || r.RetryAfter != 6*time.Second {
		t.Fatalf("13th: %+v (want rejected, retry after 6s)", r)
	}
}

func TestRefill(t *testing.T) {
	l := New(0)
	x := lim("/a", 2, time.Second, 0)
	l.Take("t", x, t0)
	l.Take("t", x, t0)
	if l.Take("t", x, t0).Allowed {
		t.Fatal("bucket should be empty")
	}
	if !l.Take("t", x, t0.Add(500*time.Millisecond)).Allowed {
		t.Fatal("one token after 0.5s at 2/s")
	}
	if got := l.Peek("t", x, t0.Add(10*time.Second)); got != 2 {
		t.Fatalf("peek after 10s = %d, want capacity 2", got)
	}
}

func TestBucketsAreIndependent(t *testing.T) {
	l := New(0)
	x := lim("/export", 1, time.Minute, 0)
	if !l.Take("a", x, t0).Allowed || !l.Take("b", x, t0).Allowed {
		t.Fatal("different tenants share a bucket")
	}
	y := lim("/other", 1, time.Minute, 0)
	if !l.Take("a", y, t0).Allowed {
		t.Fatal("different routes share a bucket")
	}
	if got := l.Keys(); len(got) != 3 || got[0] != "a /export" {
		t.Fatalf("keys %v", got)
	}
}

func TestLimitChangeResetsBucket(t *testing.T) {
	l := New(0)
	x := lim("/export", 1, time.Minute, 0)
	l.Take("a", x, t0)
	if l.Take("a", x, t0).Allowed {
		t.Fatal("should be empty")
	}
	x2 := lim("/export", 5, time.Minute, 0)
	if !l.Take("a", x2, t0).Allowed {
		t.Fatal("a new limit must start with a full bucket")
	}
}

func TestSweepAndReset(t *testing.T) {
	l := New(time.Minute)
	x := lim("/x", 1, time.Second, 0)
	l.Take("a", x, t0)
	l.Take("b", x, t0.Add(50*time.Second))
	if n := l.Sweep(t0.Add(90 * time.Second)); n != 1 {
		t.Fatalf("swept %d", n)
	}
	l.Take("c", x, t0)
	l.Reset("b")
	if got := l.Keys(); len(got) != 1 || got[0] != "c /x" {
		t.Fatalf("keys %v", got)
	}
	l.Reset("")
	if len(l.Keys()) != 0 {
		t.Fatal("reset all")
	}
}

func TestOutOfOrderTimestamps(t *testing.T) {
	l := New(0)
	x := lim("/x", 1, time.Second, 0)
	l.Take("a", x, t0.Add(time.Second))
	if l.Take("a", x, t0).Allowed { // an older timestamp must not refill
		t.Fatal("refilled from an older timestamp")
	}
}
