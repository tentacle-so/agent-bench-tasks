package ingest

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"example.com/ledgerd/internal/autoscale"
	"example.com/ledgerd/internal/dispatch"
	"example.com/ledgerd/internal/event"
	"example.com/ledgerd/internal/ledger"
)

type slowApplier struct {
	l *ledger.Ledger
	d time.Duration
}

func (s slowApplier) Apply(e event.Event) error {
	time.Sleep(s.d)
	return s.l.Apply(e)
}

func runAutoscaled(t *testing.T, accounts, events int, seed int64) {
	t.Helper()
	var buf bytes.Buffer
	want, err := Generate(&buf, GenOptions{Accounts: accounts, Events: events, Seed: seed, Interleave: true})
	if err != nil {
		t.Fatal(err)
	}
	l := ledger.New(ledger.Options{})
	p := dispatch.New(dispatch.Options{Workers: 1, QueueCap: 8})
	ctl, err := autoscale.New(p, autoscale.Policy{Min: 1, Max: 8, UpPerWorker: 6, DownPerWorker: 2, Step: 3, Cooldown: 0}, nil)
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			case <-time.After(500 * time.Microsecond):
				ctl.Tick()
			}
		}
	}()
	in := &Ingester{Sub: p, App: slowApplier{l: l, d: 20 * time.Microsecond}}
	if _, err := in.Run(&buf); err != nil {
		t.Fatal(err)
	}
	close(stop)
	wg.Wait()
	p.Close()
	if len(ctl.History()) == 0 {
		t.Fatal("test setup: the autoscaler never resized")
	}
	if n := in.Dead.Count(SeqGap); n != 0 {
		dl := in.Dead.List()
		t.Fatalf("%d seq_gap dead letters on an ordered stream (first: %+v; %d resizes)", n, dl[0], len(ctl.History()))
	}
	for id, bal := range want {
		a, ok := l.Get(id)
		if !ok || a.Balance != bal || a.Seq != uint64(events+1) {
			t.Fatalf("%s: got %+v, want balance %d seq %d", id, a, bal, events+1)
		}
	}
}

func TestIngestAutoscaledNoGaps(t *testing.T) {
	for _, seed := range []int64{1, 2, 3} {
		runAutoscaled(t, 30, 80, seed)
	}
}

func TestIngestAutoscaledManyAccounts(t *testing.T) {
	runAutoscaled(t, 200, 15, 9)
}
