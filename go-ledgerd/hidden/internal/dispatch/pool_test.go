package dispatch

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// recorder collects, per key, the values of tasks in execution order.
type recorder struct {
	mu  sync.Mutex
	got map[string][]int
}

func newRecorder() *recorder { return &recorder{got: map[string][]int{}} }

func (r *recorder) add(k string, v int) {
	r.mu.Lock()
	r.got[k] = append(r.got[k], v)
	r.mu.Unlock()
}

func (r *recorder) checkOrdered(t *testing.T, keys, per int) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.got) != keys {
		t.Fatalf("got %d keys, want %d", len(r.got), keys)
	}
	for k, vs := range r.got {
		if len(vs) != per {
			t.Fatalf("key %s: %d tasks ran, want %d", k, len(vs), per)
		}
		for i, v := range vs {
			if v != i {
				t.Fatalf("key %s: position %d ran task %d (order %v)", k, i, v, vs)
			}
		}
	}
}

func TestPerKeyOrderFixedSize(t *testing.T) {
	p := New(Options{Workers: 4, QueueCap: 8})
	r := newRecorder()
	const keys, per = 20, 50
	for i := 0; i < per; i++ {
		for k := 0; k < keys; k++ {
			key, v := fmt.Sprintf("k%02d", k), i
			if err := p.Submit(key, func() { r.add(key, v) }); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.Close()
	r.checkOrdered(t, keys, per)
	if s := p.Stats(); s.Processed != keys*per || s.InFlight != 0 {
		t.Fatalf("stats %+v", s)
	}
}

func TestSameKeyNeverConcurrent(t *testing.T) {
	p := New(Options{Workers: 3})
	var running, maxRunning atomic.Int32
	for i := 0; i < 200; i++ {
		p.Submit("same", func() {
			n := running.Add(1)
			for {
				m := maxRunning.Load()
				if n <= m || maxRunning.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(10 * time.Microsecond)
			running.Add(-1)
		})
	}
	p.Close()
	if maxRunning.Load() != 1 {
		t.Fatalf("tasks of one key ran concurrently (max %d)", maxRunning.Load())
	}
}

func TestCloseDrainsAndRejects(t *testing.T) {
	p := New(Options{Workers: 2})
	var n atomic.Int32
	for i := 0; i < 100; i++ {
		p.Submit(fmt.Sprint(i), func() { time.Sleep(50 * time.Microsecond); n.Add(1) })
	}
	p.Close()
	if n.Load() != 100 {
		t.Fatalf("ran %d of 100", n.Load())
	}
	if err := p.Submit("x", func() {}); !errors.Is(err, ErrClosed) {
		t.Fatalf("submit after close: %v", err)
	}
	if err := p.Resize(3); !errors.Is(err, ErrClosed) {
		t.Fatalf("resize after close: %v", err)
	}
	p.Close() // idempotent
}

func TestPanicIsRecovered(t *testing.T) {
	var gotKey string
	var mu sync.Mutex
	p := New(Options{Workers: 1, OnPanic: func(k string, v any) { mu.Lock(); gotKey = k; mu.Unlock() }})
	var after atomic.Bool
	p.Submit("boom", func() { panic("x") })
	p.Submit("boom", func() { after.Store(true) })
	p.Close()
	if !after.Load() || gotKey != "boom" || p.Stats().Panics != 1 {
		t.Fatalf("after=%v key=%q stats=%+v", after.Load(), gotKey, p.Stats())
	}
}

func TestTrySubmitFull(t *testing.T) {
	p := New(Options{Workers: 1, QueueCap: 1})
	block := make(chan struct{})
	started := make(chan struct{})
	p.Submit("a", func() { close(started); <-block })
	<-started
	if err := p.TrySubmit("a", func() {}); err != nil {
		t.Fatalf("first queued task: %v", err)
	}
	if err := p.TrySubmit("a", func() {}); !errors.Is(err, ErrFull) {
		t.Fatalf("want ErrFull, got %v", err)
	}
	if d := p.Depth(); d != 2 {
		t.Fatalf("depth %d, want 2 (one running, one queued)", d)
	}
	close(block)
	p.Close()
}

func TestResizeChangesSize(t *testing.T) {
	p := New(Options{Workers: 2})
	if err := p.Resize(0); err == nil {
		t.Fatal("want error for size 0")
	}
	if err := p.Resize(5); err != nil {
		t.Fatal(err)
	}
	if p.Size() != 5 || p.Stats().Generation != 1 {
		t.Fatalf("size %d stats %+v", p.Size(), p.Stats())
	}
	p.Resize(5) // no-op
	if p.Stats().Generation != 1 {
		t.Fatal("same-size resize must be a no-op")
	}
	var n atomic.Int32
	for i := 0; i < 50; i++ {
		p.Submit(fmt.Sprint(i), func() { n.Add(1) })
	}
	p.Resize(1)
	for i := 0; i < 50; i++ {
		p.Submit(fmt.Sprint(i), func() { n.Add(1) })
	}
	p.Close()
	if n.Load() != 100 {
		t.Fatalf("ran %d of 100 across resizes", n.Load())
	}
}

func TestWorkerForStable(t *testing.T) {
	p := New(Options{Workers: 7})
	defer p.Close()
	for i := 0; i < 100; i++ {
		k := fmt.Sprintf("acct-%d", i)
		if a, b := p.WorkerFor(k), p.WorkerFor(k); a != b || a < 0 || a >= 7 {
			t.Fatalf("WorkerFor(%s) = %d, %d", k, a, b)
		}
	}
}
