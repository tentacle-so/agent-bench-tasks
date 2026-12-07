package ingest

import (
	"fmt"
	"io"
	"math/rand"
	"time"

	"example.com/ledgerd/internal/event"
)

// GenOptions drive Generate.
type GenOptions struct {
	Accounts int   // number of accounts
	Events   int   // events per account after the open (deposits and withdrawals)
	Seed     int64 // RNG seed
	// Interleave shuffles accounts between events (a realistic stream); false writes each account's events contiguously.
	Interleave bool
}

// Generate writes a valid, ordered event stream and returns the expected final balance per account.
// Withdrawals never exceed the running balance, so no event is rejected by a business rule.
func Generate(w io.Writer, o GenOptions) (map[string]int64, error) {
	rng := rand.New(rand.NewSource(o.Seed))
	base := time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)
	type st struct {
		id      string
		seq     uint64
		balance int64
		left    int
	}
	accts := make([]*st, o.Accounts)
	want := make(map[string]int64, o.Accounts)
	for i := range accts {
		accts[i] = &st{id: fmt.Sprintf("acc-%04d", i), left: o.Events}
		e := event.Event{Account: accts[i].id, Seq: 1, Kind: event.Open, Currency: "EUR", At: base}
		accts[i].seq = 1
		if _, err := fmt.Fprintf(w, "%s\n", event.Encode(e)); err != nil {
			return nil, err
		}
	}
	emit := func(a *st, n int) error {
		a.seq++
		a.left--
		e := event.Event{Account: a.id, Seq: a.seq, At: base.Add(time.Duration(n) * time.Second)}
		if a.balance > 0 && rng.Intn(3) == 0 {
			e.Kind, e.Amount = event.Withdraw, 1+rng.Int63n(a.balance)
			a.balance -= e.Amount
		} else {
			e.Kind, e.Amount = event.Deposit, 1+rng.Int63n(10000)
			a.balance += e.Amount
		}
		_, err := fmt.Fprintf(w, "%s\n", event.Encode(e))
		return err
	}
	n := 0
	if o.Interleave {
		live := append([]*st(nil), accts...)
		for len(live) > 0 {
			i := rng.Intn(len(live))
			if err := emit(live[i], n); err != nil {
				return nil, err
			}
			n++
			if live[i].left == 0 {
				live = append(live[:i], live[i+1:]...)
			}
		}
	} else {
		for _, a := range accts {
			for a.left > 0 {
				if err := emit(a, n); err != nil {
					return nil, err
				}
				n++
			}
		}
	}
	for _, a := range accts {
		want[a.id] = a.balance
	}
	return want, nil
}
