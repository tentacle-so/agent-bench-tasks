// Package ingest feeds a JSON-lines event stream into the ledger through the keyed worker pool.
//
// The stream is read by one goroutine, so events of an account are submitted in file order; the pool routes all events
// of an account to the same worker, so they are applied in that order. Malformed lines and rejected events go to the
// dead-letter sink with a reason.
package ingest

import (
	"errors"
	"fmt"
	"io"
	"sync"

	"example.com/ledgerd/internal/dispatch"
	"example.com/ledgerd/internal/event"
	"example.com/ledgerd/internal/ledger"
	"example.com/ledgerd/internal/metrics"
)

// Submitter is the keyed executor (dispatch.Pool).
type Submitter interface {
	Submit(key string, t dispatch.Task) error
}

// Applier applies one event (ledger.Ledger).
type Applier interface {
	Apply(e event.Event) error
}

// Reason classifies a dead letter.
type Reason string

const (
	Malformed Reason = "malformed"
	SeqGap    Reason = "seq_gap"
	Duplicate Reason = "duplicate"
	Rule      Reason = "rule"
	Invalid   Reason = "invalid"
)

// DeadLetter is a line that was not applied.
type DeadLetter struct {
	Line   int
	Raw    string
	Reason Reason
	Err    string
}

// DeadLetters collects dead letters; safe for concurrent use.
type DeadLetters struct {
	mu   sync.Mutex
	list []DeadLetter
	w    io.Writer // optional mirror, one line per dead letter
}

func NewDeadLetters(mirror io.Writer) *DeadLetters { return &DeadLetters{w: mirror} }

func (d *DeadLetters) add(dl DeadLetter) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.list = append(d.list, dl)
	if d.w != nil {
		fmt.Fprintf(d.w, "%d\t%s\t%s\t%s\n", dl.Line, dl.Reason, dl.Err, dl.Raw)
	}
}

// List returns a copy of the collected dead letters.
func (d *DeadLetters) List() []DeadLetter {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]DeadLetter(nil), d.list...)
}

// Count returns how many dead letters have the given reason.
func (d *DeadLetters) Count(r Reason) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, dl := range d.list {
		if dl.Reason == r {
			n++
		}
	}
	return n
}

// Ingester wires a reader to the pool and the ledger.
type Ingester struct {
	Sub  Submitter
	App  Applier
	Dead *DeadLetters
	Reg  *metrics.Registry
	// Duplicates are normally dropped silently (replays are expected); set KeepDuplicates to dead-letter them too.
	KeepDuplicates bool
}

// Summary describes one Run.
type Summary struct {
	Lines, Submitted, Malformed int
}

// Run reads r to the end and submits every valid event. It returns once everything is SUBMITTED; the caller closes
// the pool to wait for the events to be applied.
func (in *Ingester) Run(r io.Reader) (Summary, error) {
	if in.Dead == nil {
		in.Dead = NewDeadLetters(nil)
	}
	if in.Reg == nil {
		in.Reg = metrics.NewRegistry()
	}
	var s Summary
	rd := event.NewReader(r)
	for {
		e, raw, err := rd.Next()
		if err == io.EOF {
			break
		}
		s.Lines = rd.Line()
		var le *event.LineError
		if errors.As(err, &le) {
			s.Malformed++
			in.Reg.Counter(metrics.Name("ledgerd_dead_letters_total", "reason", string(Malformed))).Inc()
			in.Dead.add(DeadLetter{Line: le.Line, Raw: string(raw), Reason: Malformed, Err: le.Err.Error()})
			continue
		}
		if err != nil {
			return s, err
		}
		line := rd.Line()
		e2, raw2 := e, string(raw)
		if err := in.Sub.Submit(e.Account, func() { in.apply(line, e2, raw2) }); err != nil {
			return s, fmt.Errorf("line %d: %w", line, err)
		}
		s.Submitted++
		in.Reg.Counter("ledgerd_events_submitted_total").Inc()
	}
	return s, nil
}

func (in *Ingester) apply(line int, e event.Event, raw string) {
	err := in.App.Apply(e)
	if err == nil {
		in.Reg.Counter("ledgerd_events_applied_total").Inc()
		return
	}
	var reason Reason
	var ve *event.ValidationError
	var re *ledger.RuleError
	switch {
	case errors.Is(err, ledger.ErrDuplicate):
		in.Reg.Counter("ledgerd_duplicates_total").Inc()
		if !in.KeepDuplicates {
			return
		}
		reason = Duplicate
	case errors.Is(err, ledger.ErrSeqGap):
		reason = SeqGap
	case errors.As(err, &re):
		reason = Rule
	case errors.As(err, &ve):
		reason = Invalid
	default:
		reason = Invalid
	}
	in.Reg.Counter(metrics.Name("ledgerd_dead_letters_total", "reason", string(reason))).Inc()
	in.Dead.add(DeadLetter{Line: line, Raw: raw, Reason: reason, Err: err.Error()})
}
