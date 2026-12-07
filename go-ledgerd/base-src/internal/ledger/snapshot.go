package ledger

import (
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Snapshot is the persisted form of a ledger.
type Snapshot struct {
	Version  int       `json:"version"`
	Taken    time.Time `json:"taken"`
	Accounts []Account `json:"accounts"`
}

const snapshotVersion = 2

// WriteSnapshot writes the ledger state as indented JSON.
func (l *Ledger) WriteSnapshot(w io.Writer, now time.Time) error {
	s := Snapshot{Version: snapshotVersion, Taken: now.UTC(), Accounts: l.Accounts()}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}

// ReadSnapshot builds a ledger from a snapshot. Version 1 snapshots (no holds, no rejected counter) are accepted.
func ReadSnapshot(r io.Reader, opt Options) (*Ledger, error) {
	var s Snapshot
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	if s.Version < 1 || s.Version > snapshotVersion {
		return nil, fmt.Errorf("snapshot: unsupported version %d", s.Version)
	}
	l := New(opt)
	for i := range s.Accounts {
		a := s.Accounts[i]
		if a.ID == "" || a.Seq == 0 {
			return nil, fmt.Errorf("snapshot: account %d: missing id or seq", i)
		}
		if _, dup := l.accts[a.ID]; dup {
			return nil, fmt.Errorf("snapshot: duplicate account %s", a.ID)
		}
		l.accts[a.ID] = &a
	}
	return l, nil
}
