// Package event defines the account events consumed by ledgerd and their JSON-lines wire format.
package event

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Kind is the type of an account event.
type Kind string

const (
	Open     Kind = "open"
	Deposit  Kind = "deposit"
	Withdraw Kind = "withdraw"
	Hold     Kind = "hold"
	Release  Kind = "release"
	Capture  Kind = "capture"
	Close    Kind = "close"
)

var kinds = map[Kind]bool{Open: true, Deposit: true, Withdraw: true, Hold: true, Release: true, Capture: true, Close: true}

// Event is one entry of an account's event stream. Seq starts at 1 (the open event) and increases by one per event
// of that account; events of different accounts are independent.
type Event struct {
	Account  string    `json:"account"`
	Seq      uint64    `json:"seq"`
	Kind     Kind      `json:"kind"`
	Amount   int64     `json:"amount,omitempty"`   // minor units (cents)
	Ref      string    `json:"ref,omitempty"`      // hold reference (hold / release / capture)
	Currency string    `json:"currency,omitempty"` // ISO 4217, open events only
	At       time.Time `json:"at"`
}

// ValidationError reports a structurally invalid event.
type ValidationError struct {
	Field  string
	Reason string
}

func (e *ValidationError) Error() string { return "event: invalid " + e.Field + ": " + e.Reason }

// Validate checks the event in isolation (no account state).
func (e Event) Validate() error {
	switch {
	case strings.TrimSpace(e.Account) == "":
		return &ValidationError{"account", "empty"}
	case len(e.Account) > 64:
		return &ValidationError{"account", "longer than 64 bytes"}
	case e.Seq == 0:
		return &ValidationError{"seq", "must be >= 1"}
	case !kinds[e.Kind]:
		return &ValidationError{"kind", fmt.Sprintf("unknown kind %q", e.Kind)}
	}
	switch e.Kind {
	case Open:
		if e.Seq != 1 {
			return &ValidationError{"seq", "open must have seq 1"}
		}
		if len(e.Currency) != 3 || strings.ToUpper(e.Currency) != e.Currency {
			return &ValidationError{"currency", "want a 3-letter upper-case code"}
		}
	case Deposit, Withdraw:
		if e.Amount <= 0 {
			return &ValidationError{"amount", "must be > 0"}
		}
	case Hold:
		if e.Amount <= 0 {
			return &ValidationError{"amount", "must be > 0"}
		}
		if e.Ref == "" {
			return &ValidationError{"ref", "required for hold"}
		}
	case Release, Capture:
		if e.Ref == "" {
			return &ValidationError{"ref", "required for " + string(e.Kind)}
		}
		if e.Amount < 0 {
			return &ValidationError{"amount", "must be >= 0"}
		}
	}
	return nil
}

func (e Event) String() string {
	s := fmt.Sprintf("%s#%d %s", e.Account, e.Seq, e.Kind)
	if e.Amount != 0 {
		s += fmt.Sprintf(" %d", e.Amount)
	}
	if e.Ref != "" {
		s += " ref=" + e.Ref
	}
	return s
}

// Decode parses and validates one JSON event.
func Decode(line []byte) (Event, error) {
	var e Event
	dec := json.NewDecoder(strings.NewReader(string(line)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return Event{}, err
	}
	if dec.More() {
		return Event{}, errors.New("trailing data after event")
	}
	return e, e.Validate()
}

// Encode returns the JSON-lines form of e (no trailing newline).
func Encode(e Event) []byte {
	b, _ := json.Marshal(e)
	return b
}

// LineError wraps a decode error with its 1-based line number.
type LineError struct {
	Line int
	Err  error
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }
func (e *LineError) Unwrap() error { return e.Err }

// Reader reads a JSON-lines event stream. Blank lines and lines starting with '#' are skipped.
type Reader struct {
	sc   *bufio.Scanner
	line int
}

func NewReader(r io.Reader) *Reader {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	return &Reader{sc: sc}
}

// Next returns the next event, a *LineError for a malformed line (the stream can continue after it), or io.EOF.
func (r *Reader) Next() (Event, []byte, error) {
	for r.sc.Scan() {
		r.line++
		raw := r.sc.Bytes()
		t := strings.TrimSpace(string(raw))
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		e, err := Decode([]byte(t))
		if err != nil {
			return Event{}, []byte(t), &LineError{Line: r.line, Err: err}
		}
		return e, []byte(t), nil
	}
	if err := r.sc.Err(); err != nil {
		return Event{}, nil, err
	}
	return Event{}, nil, io.EOF
}

// Line is the number of the line returned last.
func (r *Reader) Line() int { return r.line }
