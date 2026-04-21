package indexsubmitter

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io/fs"
	"os"
	"sync"
)

// Tracker persists the set of URLs already submitted, so reruns don't
// re-submit and eat the daily quota. It's a thin append-only CSV wrapper
// but exposes a concurrency-safe API.
type Tracker struct {
	path string
	mu   sync.Mutex
	seen map[string]bool
}

// NewTracker loads (or creates) a CSV at path and returns a Tracker.
func NewTracker(path string) (*Tracker, error) {
	t := &Tracker{path: path, seen: map[string]bool{}}

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return t, nil
		}
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(bufio.NewReader(f))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	for _, row := range records {
		if len(row) > 0 {
			t.seen[row[0]] = true
		}
	}
	return t, nil
}

// Has reports whether u has already been recorded as submitted.
func (t *Tracker) Has(u string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.seen[u]
}

// Snapshot returns a copy of the set of submitted URLs.
func (t *Tracker) Snapshot() map[string]bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make(map[string]bool, len(t.seen))
	for k := range t.seen {
		out[k] = true
	}
	return out
}

// Record marks u as submitted and appends it to the CSV file.
func (t *Tracker) Record(u string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seen[u] {
		return nil
	}

	f, err := os.OpenFile(t.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	if err := w.Write([]string{u}); err != nil {
		return err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	t.seen[u] = true
	return nil
}
