package ingest

import (
	"bytes"
	"strings"
	"testing"

	"example.com/ledgerd/internal/dispatch"
	"example.com/ledgerd/internal/ledger"
	"example.com/ledgerd/internal/metrics"
)

func TestIngestFixedPool(t *testing.T) {
	var buf bytes.Buffer
	want, err := Generate(&buf, GenOptions{Accounts: 40, Events: 60, Seed: 7, Interleave: true})
	if err != nil {
		t.Fatal(err)
	}
	l := ledger.New(ledger.Options{})
	p := dispatch.New(dispatch.Options{Workers: 6, QueueCap: 16})
	reg := metrics.NewRegistry()
	in := &Ingester{Sub: p, App: l, Reg: reg}
	s, err := in.Run(&buf)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	if s.Submitted != 40*61 || s.Malformed != 0 {
		t.Fatalf("summary %+v", s)
	}
	if dl := in.Dead.List(); len(dl) != 0 {
		t.Fatalf("%d dead letters, first: %+v", len(dl), dl[0])
	}
	for id, bal := range want {
		a, ok := l.Get(id)
		if !ok || a.Balance != bal || a.Seq != 61 {
			t.Fatalf("%s: got %+v want balance %d seq 61", id, a, bal)
		}
	}
	if reg.Value("ledgerd_events_applied_total") != 40*61 {
		t.Fatalf("applied counter %d", reg.Value("ledgerd_events_applied_total"))
	}
}

func TestIngestDeadLetters(t *testing.T) {
	src := strings.Join([]string{
		`{"account":"a","seq":1,"kind":"open","currency":"EUR"}`,
		`{"account":"a","seq":2,"kind":"deposit","amount":10}`,
		`{"account":"a","seq":2,"kind":"deposit","amount":10}`,  // replay: dropped
		`{"account":"a","seq":4,"kind":"deposit","amount":10}`,  // gap
		`{"account":"a","seq":3,"kind":"withdraw","amount":99}`, // insufficient
		`{oops`,
	}, "\n")
	l := ledger.New(ledger.Options{})
	p := dispatch.New(dispatch.Options{Workers: 1})
	in := &Ingester{Sub: p, App: l}
	if _, err := in.Run(strings.NewReader(src)); err != nil {
		t.Fatal(err)
	}
	p.Close()
	if in.Dead.Count(SeqGap) != 1 || in.Dead.Count(Rule) != 1 || in.Dead.Count(Malformed) != 1 || in.Dead.Count(Duplicate) != 0 {
		t.Fatalf("dead letters %+v", in.Dead.List())
	}
	if in.Reg.Value("ledgerd_duplicates_total") != 1 {
		t.Fatal("duplicate not counted")
	}
	for _, dl := range in.Dead.List() {
		if dl.Reason == SeqGap && dl.Line != 4 {
			t.Fatalf("gap reported on line %d, want 4", dl.Line)
		}
	}
}
