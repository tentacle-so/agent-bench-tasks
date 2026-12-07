// Package ledger keeps account balances by applying per-account event streams.
//
// Each account has its own sequence: an event is applied only if its Seq is exactly one more than the last applied
// event of that account. Older or equal sequence numbers are duplicates (replays) and are ignored; larger ones mean an
// event is missing (or arrived early) and are rejected with ErrSeqGap without consuming the sequence number.
package ledger

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"example.com/ledgerd/internal/event"
)

var (
	ErrSeqGap         = errors.New("sequence gap")
	ErrDuplicate      = errors.New("duplicate event")
	ErrUnknownAccount = errors.New("unknown account")
	ErrAccountExists  = errors.New("account already open")
	ErrAccountClosed  = errors.New("account closed")
	ErrInsufficient   = errors.New("insufficient funds")
	ErrUnknownHold    = errors.New("unknown hold")
	ErrNonZeroBalance = errors.New("balance not zero")
)

// SeqError carries the expected and received sequence numbers. It matches ErrSeqGap or ErrDuplicate with errors.Is.
type SeqError struct {
	Account   string
	Want, Got uint64
}

func (e *SeqError) Error() string {
	kind := "sequence gap"
	if e.Got < e.Want {
		kind = "duplicate event"
	}
	return fmt.Sprintf("%s: account %s want seq %d, got %d", kind, e.Account, e.Want, e.Got)
}

func (e *SeqError) Is(target error) bool {
	if e.Got < e.Want {
		return target == ErrDuplicate
	}
	return target == ErrSeqGap
}

// RuleError is a business-rule rejection. The event's sequence number IS consumed (the event is recorded as rejected).
type RuleError struct {
	Event event.Event
	Err   error
}

func (e *RuleError) Error() string { return fmt.Sprintf("%s rejected: %v", e.Event, e.Err) }
func (e *RuleError) Unwrap() error { return e.Err }

// Account is a snapshot of one account's state.
type Account struct {
	ID       string           `json:"id"`
	Currency string           `json:"currency"`
	Balance  int64            `json:"balance"`
	Holds    map[string]int64 `json:"holds,omitempty"`
	Seq      uint64           `json:"seq"`
	Closed   bool             `json:"closed,omitempty"`
	Opened   time.Time        `json:"opened"`
	Rejected int              `json:"rejected,omitempty"`
}

// Held is the sum of open holds.
func (a Account) Held() int64 {
	var s int64
	for _, v := range a.Holds {
		s += v
	}
	return s
}

// Available is the balance minus open holds.
func (a Account) Available() int64 { return a.Balance - a.Held() }

func (a *Account) clone() Account {
	c := *a
	if a.Holds != nil {
		c.Holds = make(map[string]int64, len(a.Holds))
		for k, v := range a.Holds {
			c.Holds[k] = v
		}
	}
	return c
}

// Options configure a Ledger.
type Options struct {
	// Overdraft is how far below zero the available balance may go on a withdraw (minor units, >= 0).
	Overdraft int64
}

// Ledger is safe for concurrent use. Callers that need per-account ordering must deliver each account's events in
// order (ledgerd routes all events of an account to the same worker).
type Ledger struct {
	mu    sync.Mutex
	opt   Options
	accts map[string]*Account
	stats Stats
}

// Stats counts Apply outcomes.
type Stats struct {
	Applied, Duplicates, Gaps, Rejected int
}

func New(opt Options) *Ledger {
	return &Ledger{opt: opt, accts: map[string]*Account{}}
}

// Apply applies one event. It returns nil, a *SeqError (gap / duplicate) or a *RuleError.
func (l *Ledger) Apply(e event.Event) error {
	if err := e.Validate(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.accts[e.Account]
	if e.Kind == event.Open {
		if a != nil {
			l.stats.Duplicates++
			return &SeqError{Account: e.Account, Want: a.Seq + 1, Got: e.Seq}
		}
		l.accts[e.Account] = &Account{ID: e.Account, Currency: e.Currency, Seq: 1, Opened: e.At}
		l.stats.Applied++
		return nil
	}
	if a == nil {
		l.stats.Gaps++
		return &SeqError{Account: e.Account, Want: 1, Got: e.Seq}
	}
	if e.Seq != a.Seq+1 {
		se := &SeqError{Account: e.Account, Want: a.Seq + 1, Got: e.Seq}
		if errors.Is(se, ErrDuplicate) {
			l.stats.Duplicates++
		} else {
			l.stats.Gaps++
		}
		return se
	}
	a.Seq = e.Seq
	if err := l.applyRule(a, e); err != nil {
		a.Rejected++
		l.stats.Rejected++
		return &RuleError{Event: e, Err: err}
	}
	l.stats.Applied++
	return nil
}

func (l *Ledger) applyRule(a *Account, e event.Event) error {
	if a.Closed {
		return ErrAccountClosed
	}
	switch e.Kind {
	case event.Deposit:
		a.Balance += e.Amount
	case event.Withdraw:
		if a.Available()+l.opt.Overdraft < e.Amount {
			return ErrInsufficient
		}
		a.Balance -= e.Amount
	case event.Hold:
		if _, dup := a.Holds[e.Ref]; dup {
			return fmt.Errorf("hold %q already exists", e.Ref)
		}
		if a.Available() < e.Amount {
			return ErrInsufficient
		}
		if a.Holds == nil {
			a.Holds = map[string]int64{}
		}
		a.Holds[e.Ref] = e.Amount
	case event.Release:
		if _, ok := a.Holds[e.Ref]; !ok {
			return ErrUnknownHold
		}
		delete(a.Holds, e.Ref)
	case event.Capture:
		held, ok := a.Holds[e.Ref]
		if !ok {
			return ErrUnknownHold
		}
		amt := e.Amount
		if amt == 0 {
			amt = held
		}
		if amt > held {
			return fmt.Errorf("capture %d exceeds hold %d", amt, held)
		}
		delete(a.Holds, e.Ref)
		a.Balance -= amt
	case event.Close:
		if a.Balance != 0 || len(a.Holds) > 0 {
			return ErrNonZeroBalance
		}
		a.Closed = true
	default:
		return fmt.Errorf("unsupported kind %q", e.Kind)
	}
	return nil
}

// Get returns a copy of the account.
func (l *Ledger) Get(id string) (Account, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.accts[id]
	if !ok {
		return Account{}, false
	}
	return a.clone(), true
}

// Stats returns the Apply counters.
func (l *Ledger) Stats() Stats {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stats
}

// Accounts returns copies of all accounts sorted by ID.
func (l *Ledger) Accounts() []Account {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Account, 0, len(l.accts))
	for _, a := range l.accts {
		out = append(out, a.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Totals sums balances per currency (closed accounts included).
func (l *Ledger) Totals() map[string]int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := map[string]int64{}
	for _, a := range l.accts {
		t[a.Currency] += a.Balance
	}
	return t
}
