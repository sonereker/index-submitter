package indexsubmitter

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTracker(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		initial    []string        // lines to seed the CSV with
		record     []string        // urls to record during the test
		wantSeen   map[string]bool // expectations after all operations
	}{
		{
			name:     "fresh tracker is empty",
			wantSeen: map[string]bool{"https://a.test": false},
		},
		{
			name:    "loads pre-existing urls",
			initial: []string{"https://a.test", "https://b.test"},
			wantSeen: map[string]bool{
				"https://a.test": true,
				"https://b.test": true,
				"https://c.test": false,
			},
		},
		{
			name:    "record persists new urls",
			initial: []string{"https://a.test"},
			record:  []string{"https://b.test", "https://c.test"},
			wantSeen: map[string]bool{
				"https://a.test": true,
				"https://b.test": true,
				"https://c.test": true,
				"https://d.test": false,
			},
		},
		{
			name:    "record is idempotent",
			initial: []string{"https://a.test"},
			record:  []string{"https://a.test", "https://a.test"},
			wantSeen: map[string]bool{
				"https://a.test": true,
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			path := filepath.Join(dir, "submitted.csv")

			if len(tt.initial) > 0 {
				var buf []byte
				for _, u := range tt.initial {
					buf = append(buf, []byte(u+"\n")...)
				}
				require.NoError(t, os.WriteFile(path, buf, 0o644))
			}

			tr, err := NewTracker(path)
			require.NoError(t, err)

			for _, u := range tt.record {
				require.NoError(t, tr.Record(u))
			}

			for u, want := range tt.wantSeen {
				assert.Equal(t, want, tr.Has(u), "Has(%q)", u)
			}

			// Re-open the tracker and verify persistence.
			if len(tt.record) > 0 {
				tr2, err := NewTracker(path)
				require.NoError(t, err)
				for u, want := range tt.wantSeen {
					if want {
						assert.True(t, tr2.Has(u), "persisted Has(%q)", u)
					}
				}
			}
		})
	}
}

func TestTracker_ConcurrentRecord(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "submitted.csv")

	tr, err := NewTracker(path)
	require.NoError(t, err)

	const n = 50
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			u := "https://a.test/" + itoa(i)
			assert.NoError(t, tr.Record(u))
		}()
	}
	wg.Wait()

	snap := tr.Snapshot()
	assert.Len(t, snap, n)

	// Reload to confirm the on-disk state matches.
	tr2, err := NewTracker(path)
	require.NoError(t, err)
	assert.Len(t, tr2.Snapshot(), n)
}

// itoa avoids importing strconv just for one use; keeps test imports tidy.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(b[pos:])
}
