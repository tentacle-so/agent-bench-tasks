package dispatch

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitOrFail(t *testing.T, ch <-chan struct{}, d time.Duration, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(d):
		t.Fatalf("timeout waiting for %s", what)
	}
}

// A task queued (or running) before a Resize must finish before a later task of the same key starts.
func TestResizeKeepsKeyOrderWithRunningTask(t *testing.T) {
	for _, to := range []int{3, 2, 7} {
		t.Run(fmt.Sprintf("1to%d", to), func(t *testing.T) {
			p := New(Options{Workers: 1})
			var mu sync.Mutex
			var order []int
			gate, started, ran2 := make(chan struct{}), make(chan struct{}), make(chan struct{})
			if err := p.Submit("acct-1", func() {
				close(started)
				<-gate
				mu.Lock()
				order = append(order, 1)
				mu.Unlock()
			}); err != nil {
				t.Fatal(err)
			}
			waitOrFail(t, started, 2*time.Second, "first task to start")
			resized := make(chan error, 1)
			go func() { resized <- p.Resize(to) }()
			submitted := make(chan error, 1)
			go func() {
				time.Sleep(20 * time.Millisecond) // submit after the resize
				submitted <- p.Submit("acct-1", func() {
					mu.Lock()
					order = append(order, 2)
					mu.Unlock()
					close(ran2)
				})
			}()
			select {
			case <-ran2:
				t.Fatal("second task of the key ran while the first was still running")
			case <-time.After(250 * time.Millisecond):
			}
			close(gate)
			waitOrFail(t, ran2, 5*time.Second, "second task")
			if err := <-resized; err != nil {
				t.Fatal(err)
			}
			if err := <-submitted; err != nil {
				t.Fatal(err)
			}
			p.Close()
			mu.Lock()
			defer mu.Unlock()
			if len(order) != 2 || order[0] != 1 || order[1] != 2 {
				t.Fatalf("order %v, want [1 2]", order)
			}
			if p.Size() != to {
				t.Fatalf("size %d, want %d", p.Size(), to)
			}
		})
	}
}

// Shrinking must not reorder either: tasks queued on the old workers run before tasks submitted after the resize.
func TestShrinkKeepsQueuedOrder(t *testing.T) {
	p := New(Options{Workers: 4, QueueCap: 64})
	r := newRecorder()
	gate := make(chan struct{})
	const keys = 16
	// block every old worker so their queues fill up
	for w := 0; w < 4; w++ {
		for k := 0; ; k++ {
			key := fmt.Sprintf("blk-%d-%d", w, k)
			if p.WorkerFor(key) == w {
				p.Submit(key, func() { <-gate })
				break
			}
		}
	}
	for i := 0; i < 10; i++ {
		for k := 0; k < keys; k++ {
			key, v := fmt.Sprintf("k%02d", k), i
			p.Submit(key, func() { r.add(key, v) })
		}
	}
	resized := make(chan error, 1)
	go func() { resized <- p.Resize(1) }()
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(20 * time.Millisecond)
		for i := 10; i < 20; i++ {
			for k := 0; k < keys; k++ {
				key, v := fmt.Sprintf("k%02d", k), i
				p.Submit(key, func() { r.add(key, v) })
			}
		}
	}()
	time.Sleep(100 * time.Millisecond)
	close(gate)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("submissions after the resize did not complete")
	}
	if err := <-resized; err != nil {
		t.Fatal(err)
	}
	p.Close()
	r.mu.Lock()
	for k := range r.got {
		if len(k) > 3 && k[:3] == "blk" {
			delete(r.got, k)
		}
	}
	r.mu.Unlock()
	r.checkOrdered(t, keys, 20)
}

// Under continuous resizing (what the autoscaler does during a burst) tasks of a key never overlap and keep order.
func TestSameKeyNeverConcurrentAcrossResizes(t *testing.T) {
	p := New(Options{Workers: 2, QueueCap: 4})
	r := newRecorder()
	const keys, per = 8, 250
	var running [keys]atomic.Int32
	var overlaps atomic.Int32
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		sizes := []int{1, 4, 2, 5, 3}
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			p.Resize(sizes[i%len(sizes)])
			time.Sleep(300 * time.Microsecond)
		}
	}()
	for i := 0; i < per; i++ {
		for k := 0; k < keys; k++ {
			key, v, kk := fmt.Sprintf("k%d", k), i, k
			p.Submit(key, func() {
				if running[kk].Add(1) != 1 {
					overlaps.Add(1)
				}
				r.add(key, v)
				time.Sleep(5 * time.Microsecond)
				running[kk].Add(-1)
			})
		}
	}
	close(stop)
	<-stopped
	p.Close()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d overlapping executions of the same key", n)
	}
	r.checkOrdered(t, keys, per)
}

// Growing the pool must really add parallelism: keys owned by different workers run at the same time.
func TestResizeAddsParallelism(t *testing.T) {
	p := New(Options{Workers: 1})
	if err := p.Resize(4); err != nil {
		t.Fatal(err)
	}
	seen := map[int]string{}
	for i := 0; len(seen) < 4 && i < 10000; i++ {
		k := fmt.Sprintf("key-%d", i)
		if _, ok := seen[p.WorkerFor(k)]; !ok {
			seen[p.WorkerFor(k)] = k
		}
	}
	if len(seen) != 4 {
		t.Fatalf("keys map to %d workers after Resize(4)", len(seen))
	}
	gate := make(chan struct{})
	var started sync.WaitGroup
	started.Add(4)
	for _, k := range seen {
		p.Submit(k, func() { started.Done(); <-gate })
	}
	all := make(chan struct{})
	go func() { started.Wait(); close(all) }()
	select {
	case <-all:
	case <-time.After(3 * time.Second):
		t.Fatal("4 keys on 4 different workers did not run in parallel after Resize(4)")
	}
	close(gate)
	p.Close()
}

// Every task runs exactly once across several resizes and a close.
func TestExactlyOnceAcrossResizes(t *testing.T) {
	p := New(Options{Workers: 3, QueueCap: 2})
	const n = 600
	var counts [n]atomic.Int32
	for i := 0; i < n; i++ {
		i := i
		p.Submit(fmt.Sprint(i%37), func() { counts[i].Add(1) })
		switch i {
		case 100:
			p.Resize(6)
		case 250:
			p.Resize(1)
		case 400:
			p.Resize(2)
		}
	}
	p.Close()
	for i := range counts {
		if c := counts[i].Load(); c != 1 {
			t.Fatalf("task %d ran %d times", i, c)
		}
	}
	if s := p.Stats(); s.InFlight != 0 || s.Processed != n {
		t.Fatalf("stats %+v", s)
	}
}
