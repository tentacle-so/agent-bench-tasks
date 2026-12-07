package ledger

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"example.com/ledgerd/internal/event"
)

func ev(acc string, seq uint64, k event.Kind, amt int64, ref string) event.Event {
	e := event.Event{Account: acc, Seq: seq, Kind: k, Amount: amt, Ref: ref}
	if k == event.Open {
		e.Currency = "EUR"
	}
	return e
}

func mustApply(t *testing.T, l *Ledger, es ...event.Event) {
	t.Helper()
	for _, e := range es {
		if err := l.Apply(e); err != nil {
			t.Fatalf("apply %s: %v", e, err)
		}
	}
}

func TestDepositWithdraw(t *testing.T) {
	l := New(Options{})
	mustApply(t, l, ev("a", 1, event.Open, 0, ""), ev("a", 2, event.Deposit, 1000, ""), ev("a", 3, event.Withdraw, 300, ""))
	a, _ := l.Get("a")
	if a.Balance != 700 || a.Seq != 3 {
		t.Fatalf("got %+v", a)
	}
	err := l.Apply(ev("a", 4, event.Withdraw, 701, ""))
	if !errors.Is(err, ErrInsufficient) {
		t.Fatalf("want insufficient, got %v", err)
	}
	a, _ = l.Get("a")
	if a.Seq != 4 || a.Rejected != 1 || a.Balance != 700 {
		t.Fatalf("rule rejection must consume the seq and keep the balance: %+v", a)
	}
}

func TestOverdraft(t *testing.T) {
	l := New(Options{Overdraft: 500})
	mustApply(t, l, ev("a", 1, event.Open, 0, ""), ev("a", 2, event.Withdraw, 500, ""))
	if err := l.Apply(ev("a", 3, event.Withdraw, 1, "")); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("got %v", err)
	}
}

func TestSequenceRules(t *testing.T) {
	l := New(Options{})
	mustApply(t, l, ev("a", 1, event.Open, 0, ""), ev("a", 2, event.Deposit, 10, ""))
	err := l.Apply(ev("a", 4, event.Deposit, 10, ""))
	var se *SeqError
	if !errors.As(err, &se) || !errors.Is(err, ErrSeqGap) || se.Want != 3 || se.Got != 4 {
		t.Fatalf("want gap 3/4, got %v", err)
	}
	if err := l.Apply(ev("a", 2, event.Deposit, 10, "")); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("want duplicate, got %v", err)
	}
	if err := l.Apply(ev("a", 1, event.Open, 0, "")); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("re-open: want duplicate, got %v", err)
	}
	if err := l.Apply(ev("zz", 2, event.Deposit, 10, "")); !errors.Is(err, ErrSeqGap) {
		t.Fatalf("unknown account: want gap, got %v", err)
	}
	a, _ := l.Get("a")
	if a.Balance != 10 || a.Seq != 2 {
		t.Fatalf("gaps and duplicates must not change state: %+v", a)
	}
	s := l.Stats()
	if s.Applied != 2 || s.Gaps != 2 || s.Duplicates != 2 {
		t.Fatalf("stats %+v", s)
	}
}

func TestHolds(t *testing.T) {
	l := New(Options{})
	mustApply(t, l,
		ev("a", 1, event.Open, 0, ""),
		ev("a", 2, event.Deposit, 1000, ""),
		ev("a", 3, event.Hold, 600, "h1"),
	)
	if err := l.Apply(ev("a", 4, event.Withdraw, 500, "")); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("hold must reduce available: %v", err)
	}
	mustApply(t, l, ev("a", 5, event.Capture, 200, "h1"))
	a, _ := l.Get("a")
	if a.Balance != 800 || a.Held() != 0 || a.Available() != 800 {
		t.Fatalf("partial capture closes the hold: %+v", a)
	}
	mustApply(t, l, ev("a", 6, event.Hold, 100, "h2"), ev("a", 7, event.Release, 0, "h2"))
	if err := l.Apply(ev("a", 8, event.Release, 0, "h2")); !errors.Is(err, ErrUnknownHold) {
		t.Fatalf("double release: %v", err)
	}
}

func TestClose(t *testing.T) {
	l := New(Options{})
	mustApply(t, l, ev("a", 1, event.Open, 0, ""), ev("a", 2, event.Deposit, 5, ""))
	if err := l.Apply(ev("a", 3, event.Close, 0, "")); !errors.Is(err, ErrNonZeroBalance) {
		t.Fatalf("got %v", err)
	}
	mustApply(t, l, ev("a", 4, event.Withdraw, 5, ""), ev("a", 5, event.Close, 0, ""))
	if err := l.Apply(ev("a", 6, event.Deposit, 1, "")); !errors.Is(err, ErrAccountClosed) {
		t.Fatalf("got %v", err)
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	l := New(Options{})
	mustApply(t, l,
		ev("b", 1, event.Open, 0, ""), ev("b", 2, event.Deposit, 42, ""), ev("b", 3, event.Hold, 2, "x"),
		ev("a", 1, event.Open, 0, ""),
	)
	var buf bytes.Buffer
	if err := l.WriteSnapshot(&buf, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	l2, err := ReadSnapshot(&buf, Options{})
	if err != nil {
		t.Fatal(err)
	}
	accts := l2.Accounts()
	if len(accts) != 2 || accts[0].ID != "a" || accts[1].Balance != 42 || accts[1].Holds["x"] != 2 {
		t.Fatalf("restored %+v", accts)
	}
	mustApply(t, l2, ev("b", 4, event.Release, 0, "x"))
	if _, err := ReadSnapshot(bytes.NewBufferString(`{"version":9}`), Options{}); err == nil {
		t.Fatal("want version error")
	}
}
