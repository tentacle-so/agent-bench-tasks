// Package dispatch runs tasks on a pool of workers with per-key ordering: all tasks submitted with the same key run
// one at a time, in submission order, because a key always maps to the same worker queue.
package dispatch

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sync"
	"sync/atomic"
)

var (
	ErrClosed = errors.New("dispatch: pool closed")
	ErrFull   = errors.New("dispatch: queue full")
)

// Task is a unit of work.
type Task func()

type item struct {
	key string
	run Task
}

type worker struct {
	id int
	q  chan item
}

// Options configure a Pool.
type Options struct {
	Workers  int // initial number of workers (default 1)
	QueueCap int // per-worker queue capacity (default 256)
	// OnPanic is called (on the worker goroutine) when a task panics; the worker keeps running.
	OnPanic func(key string, v any)
}

// Stats is a point-in-time view of the pool.
type Stats struct {
	Workers    int
	Queued     int    // tasks waiting in the current workers' queues
	InFlight   int64  // tasks submitted and not finished (queued + running, all generations)
	Processed  uint64 // tasks finished (including panicked ones)
	Panics     uint64
	Generation uint64 // incremented by every effective Resize
}

// Pool is a keyed worker pool. It is safe for concurrent use.
type Pool struct {
	mu      sync.RWMutex
	workers []*worker
	closed  bool
	gen     uint64
	qcap    int
	onPanic func(string, any)
	wg      sync.WaitGroup

	inflight  atomic.Int64
	processed atomic.Uint64
	panics    atomic.Uint64
}

// New starts a pool.
func New(o Options) *Pool {
	if o.Workers < 1 {
		o.Workers = 1
	}
	if o.QueueCap < 1 {
		o.QueueCap = 256
	}
	p := &Pool{qcap: o.QueueCap, onPanic: o.OnPanic}
	p.workers = p.spawn(o.Workers)
	return p
}

func (p *Pool) spawn(n int) []*worker {
	ws := make([]*worker, n)
	for i := range ws {
		w := &worker{id: i, q: make(chan item, p.qcap)}
		ws[i] = w
		p.wg.Add(1)
		go p.run(w)
	}
	return ws
}

func (p *Pool) run(w *worker) {
	defer p.wg.Done()
	for it := range w.q {
		p.exec(it)
	}
}

func (p *Pool) exec(it item) {
	defer func() {
		if v := recover(); v != nil {
			p.panics.Add(1)
			if p.onPanic != nil {
				p.onPanic(it.key, v)
			}
		}
		p.processed.Add(1)
		p.inflight.Add(-1)
	}()
	it.run()
}

func shard(key string, n int) int {
	h := fnv.New32a()
	h.Write([]byte(key))
	return int(h.Sum32() % uint32(n))
}

// WorkerFor reports the index of the worker that currently owns key.
func (p *Pool) WorkerFor(key string) int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return shard(key, len(p.workers))
}

// Submit queues t on the worker that owns key, blocking while that worker's queue is full.
func (p *Pool) Submit(key string, t Task) error {
	if t == nil {
		return errors.New("dispatch: nil task")
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return ErrClosed
	}
	w := p.workers[shard(key, len(p.workers))]
	p.inflight.Add(1)
	w.q <- item{key: key, run: t}
	return nil
}

// TrySubmit is Submit without blocking: it returns ErrFull when the owning worker's queue is full.
func (p *Pool) TrySubmit(key string, t Task) error {
	if t == nil {
		return errors.New("dispatch: nil task")
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return ErrClosed
	}
	w := p.workers[shard(key, len(p.workers))]
	p.inflight.Add(1)
	select {
	case w.q <- item{key: key, run: t}:
		return nil
	default:
		p.inflight.Add(-1)
		return ErrFull
	}
}

// Resize changes the number of workers. Keys are re-sharded over the new workers; tasks already queued on the
// previous workers are still executed (those workers exit once their queue is empty).
func (p *Pool) Resize(n int) error {
	if n < 1 {
		return fmt.Errorf("dispatch: invalid size %d", n)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrClosed
	}
	if n == len(p.workers) {
		return nil
	}
	old := p.workers
	p.workers = p.spawn(n)
	p.gen++
	for _, w := range old {
		close(w.q)
	}
	return nil
}

// Size is the current number of workers.
func (p *Pool) Size() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.workers)
}

// Depth is the number of tasks submitted and not yet finished.
func (p *Pool) Depth() int { return int(p.inflight.Load()) }

// Stats returns a snapshot of the pool counters.
func (p *Pool) Stats() Stats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	s := Stats{Workers: len(p.workers), InFlight: p.inflight.Load(), Processed: p.processed.Load(), Panics: p.panics.Load(), Generation: p.gen}
	for _, w := range p.workers {
		s.Queued += len(w.q)
	}
	return s
}

// Close stops accepting tasks and waits until every queued task (of every generation) has run.
func (p *Pool) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		p.wg.Wait()
		return
	}
	p.closed = true
	for _, w := range p.workers {
		close(w.q)
	}
	p.mu.Unlock()
	p.wg.Wait()
}
