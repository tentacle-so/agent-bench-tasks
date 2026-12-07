// Package autoscale sizes a worker pool from its backlog.
//
// Every tick the controller reads the pool's depth (tasks not yet finished) and size. When the backlog per worker is
// above Policy.UpPerWorker it grows the pool by Step (up to Max); when it is below Policy.DownPerWorker it shrinks it by
// Step (down to Min). After a change it waits Cooldown before changing again, so a burst does not make the pool flap.
package autoscale

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Target is what the controller scales (dispatch.Pool satisfies it).
type Target interface {
	Size() int
	Depth() int
	Resize(n int) error
}

// Clock abstracts time for tests.
type Clock interface{ Now() time.Time }

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// Policy is the scaling policy.
type Policy struct {
	Min, Max      int
	UpPerWorker   float64       // grow when depth/size > UpPerWorker
	DownPerWorker float64       // shrink when depth/size < DownPerWorker
	Step          int           // workers added/removed per decision (default 1)
	Cooldown      time.Duration // minimum time between two changes
}

// Validate reports an inconsistent policy.
func (p Policy) Validate() error {
	switch {
	case p.Min < 1:
		return errors.New("autoscale: Min must be >= 1")
	case p.Max < p.Min:
		return errors.New("autoscale: Max must be >= Min")
	case p.UpPerWorker <= 0:
		return errors.New("autoscale: UpPerWorker must be > 0")
	case p.DownPerWorker < 0 || p.DownPerWorker >= p.UpPerWorker:
		return errors.New("autoscale: need 0 <= DownPerWorker < UpPerWorker")
	case p.Step < 0:
		return errors.New("autoscale: Step must be >= 0")
	}
	return nil
}

// DefaultPolicy suits ledgerd's batch imports.
func DefaultPolicy() Policy {
	return Policy{Min: 1, Max: 16, UpPerWorker: 64, DownPerWorker: 4, Step: 2, Cooldown: 200 * time.Millisecond}
}

// Decision records one evaluation that changed the size.
type Decision struct {
	At       time.Time
	From, To int
	Depth    int
	Reason   string
}

func (d Decision) String() string {
	return fmt.Sprintf("%s %d->%d depth=%d (%s)", d.At.Format("15:04:05.000"), d.From, d.To, d.Depth, d.Reason)
}

// Controller applies a Policy to a Target.
type Controller struct {
	t      Target
	p      Policy
	clk    Clock
	mu     sync.Mutex
	last   time.Time
	hist   []Decision
	maxLog int
}

// New returns a controller; clk may be nil (wall clock).
func New(t Target, p Policy, clk Clock) (*Controller, error) {
	if p.Step == 0 {
		p.Step = 1
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if clk == nil {
		clk = realClock{}
	}
	return &Controller{t: t, p: p, clk: clk, maxLog: 256}, nil
}

// Tick evaluates the policy once. It returns the decision and true when the size changed.
func (c *Controller) Tick() (Decision, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clk.Now()
	size, depth := c.t.Size(), c.t.Depth()
	target, reason := c.desired(size, depth)
	if target == size {
		return Decision{}, false, nil
	}
	if !c.last.IsZero() && now.Sub(c.last) < c.p.Cooldown {
		return Decision{}, false, nil
	}
	if err := c.t.Resize(target); err != nil {
		return Decision{}, false, err
	}
	d := Decision{At: now, From: size, To: target, Depth: depth, Reason: reason}
	c.last = now
	c.hist = append(c.hist, d)
	if len(c.hist) > c.maxLog {
		c.hist = c.hist[len(c.hist)-c.maxLog:]
	}
	return d, true, nil
}

func (c *Controller) desired(size, depth int) (int, string) {
	if size < c.p.Min {
		return c.p.Min, "below min"
	}
	if size > c.p.Max {
		return c.p.Max, "above max"
	}
	per := float64(depth) / float64(size)
	switch {
	case per > c.p.UpPerWorker && size < c.p.Max:
		return min(size+c.p.Step, c.p.Max), fmt.Sprintf("backlog %.1f/worker > %.1f", per, c.p.UpPerWorker)
	case per < c.p.DownPerWorker && size > c.p.Min:
		return max(size-c.p.Step, c.p.Min), fmt.Sprintf("backlog %.1f/worker < %.1f", per, c.p.DownPerWorker)
	}
	return size, ""
}

// History returns the recent decisions (oldest first).
func (c *Controller) History() []Decision {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Decision(nil), c.hist...)
}

// Run ticks every interval until ctx is done. Errors other than a closed target are passed to onErr (may be nil);
// Run returns when the target reports it is closed.
func (c *Controller) Run(ctx context.Context, interval time.Duration, isClosed func(error) bool, onErr func(error)) {
	tk := time.NewTicker(interval)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
			if _, _, err := c.Tick(); err != nil {
				if isClosed != nil && isClosed(err) {
					return
				}
				if onErr != nil {
					onErr(err)
				}
			}
		}
	}
}
