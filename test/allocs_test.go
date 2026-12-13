//go:build !race

package test

import (
	"bytes"
	_ "embed"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test_data/calendar/valid_minimal_event.ical
var testMinimalEventInput []byte

// TestReadSingleMinimalEventAllocations verifies steady-state allocations for
// ReadSingle on a minimal calendar. Built without -race because Go's sync.Pool
// intentionally drops ~25% of Put items under the race detector.
func TestReadSingleMinimalEventAllocations(t *testing.T) {
	var r bytes.Reader
	// Warm parser pool once.
	r.Reset(testMinimalEventInput)
	_, err := ical.ReadSingle(&r)
	require.NoError(t, err)

	allocs := testing.AllocsPerRun(100, func() {
		r.Reset(testMinimalEventInput)
		if _, err := ical.ReadSingle(&r); err != nil {
			panic(err)
		}
	})
	// Only Calendar, its Events slice, and the 3 retained string fields
	// (ProdID, UID, Summary) should allocate.
	assert.LessOrEqual(t, allocs, 5.0)
}
