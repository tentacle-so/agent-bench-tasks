package autoscale

import (
	"errors"
	"testing"
	"time"
)

type fakeTarget struct {
	size, depth int
	resizes     []int
	err         error
}

func (f *fakeTarget) Size() int  { return f.size }
func (f *fakeTarget) Depth() int { return f.depth }
func (f *fakeTarget) Resize(n int) error {
	if f.err != nil {
		return f.err
	}
	f.resizes = append(f.resizes, n)
	f.size = n
	return nil
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func policy() Policy {
	return Policy{Min: 1, Max: 6, UpPerWorker: 10, DownPerWorker: 2, Step: 2, Cooldown: time.Second}
}

func TestScaleUpAndCooldown(t *testing.T) {
	ft := &fakeTarget{size: 1, depth: 100}
	clk := &fakeClock{t: time.Unix(1000, 0)}
	c, err := New(ft, policy(), clk)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok, _ := c.Tick(); !ok || d.From != 1 || d.To != 3 {
		t.Fatalf("first tick: %v %v", d, ok)
	}
	if _, ok, _ := c.Tick(); ok {
		t.Fatal("cooldown must block a second change")
	}
	clk.advance(time.Second)
	c.Tick()
	clk.advance(time.Second)
	c.Tick() // capped at Max
	clk.advance(time.Second)
	if _, ok, _ := c.Tick(); ok {
		t.Fatal("at max: no change")
	}
	if got := ft.resizes; len(got) != 3 || got[0] != 3 || got[1] != 5 || got[2] != 6 {
		t.Fatalf("resizes %v", got)
	}
	if len(c.History()) != 3 {
		t.Fatalf("history %v", c.History())
	}
}

func TestScaleDown(t *testing.T) {
	ft := &fakeTarget{size: 6, depth: 3}
	clk := &fakeClock{t: time.Unix(0, 0)}
	c, _ := New(ft, policy(), clk)
	for i := 0; i < 5; i++ {
		c.Tick()
		clk.advance(2 * time.Second)
	}
	if ft.size != 1 {
		t.Fatalf("size %d, want min 1 (resizes %v)", ft.size, ft.resizes)
	}
}

func TestSteadyState(t *testing.T) {
	ft := &fakeTarget{size: 3, depth: 15} // 5 per worker: between Down (2) and Up (10)
	c, _ := New(ft, policy(), &fakeClock{})
	if _, ok, _ := c.Tick(); ok || len(ft.resizes) != 0 {
		t.Fatalf("resized in steady state: %v", ft.resizes)
	}
}

func TestBoundsCorrection(t *testing.T) {
	ft := &fakeTarget{size: 9, depth: 0}
	c, _ := New(ft, policy(), &fakeClock{})
	if d, ok, _ := c.Tick(); !ok || d.To != 6 || d.Reason != "above max" {
		t.Fatalf("%v %v", d, ok)
	}
}

func TestResizeErrorDoesNotStartCooldown(t *testing.T) {
	ft := &fakeTarget{size: 1, depth: 50, err: errors.New("closed")}
	clk := &fakeClock{t: time.Unix(5, 0)}
	c, _ := New(ft, policy(), clk)
	if _, _, err := c.Tick(); err == nil {
		t.Fatal("want error")
	}
	ft.err = nil
	if _, ok, _ := c.Tick(); !ok {
		t.Fatal("a failed resize must not start the cooldown")
	}
}

func TestPolicyValidate(t *testing.T) {
	bad := []Policy{
		{Min: 0, Max: 2, UpPerWorker: 1},
		{Min: 3, Max: 2, UpPerWorker: 1},
		{Min: 1, Max: 2, UpPerWorker: 0},
		{Min: 1, Max: 2, UpPerWorker: 4, DownPerWorker: 4},
	}
	for i, p := range bad {
		if _, err := New(&fakeTarget{}, p, nil); err == nil {
			t.Errorf("policy %d: want error", i)
		}
	}
	if err := DefaultPolicy().Validate(); err != nil {
		t.Fatal(err)
	}
}
