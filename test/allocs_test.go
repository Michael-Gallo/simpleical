//go:build !race

package test

import (
	"bytes"
	_ "embed"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/model"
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

// allocatedBytes reports the bytes fn allocates, including those already freed.
// The caller must not be a parallel test, since the counter covers the whole process.
func allocatedBytes(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// insertBefore returns calendar with line added in front of the first marker line.
func insertBefore(t *testing.T, calendar, marker, line string) string {
	t.Helper()
	before, after, found := strings.Cut(calendar, marker)
	require.True(t, found, "%s not in fixture", marker)
	return before + line + "\n" + marker + after
}

// TestEscapedTextListAllocationsScaleWithInput guards against each escaped entry of
// a TEXT list holding an allocation as long as the rest of its line.
func TestEscapedTextListAllocationsScaleWithInput(t *testing.T) {
	const (
		small  = 2_000
		factor = 8
	)
	for _, property := range []string{"CATEGORIES", "RESOURCES"} {
		t.Run(property, func(t *testing.T) {
			measure := func(entries int) uint64 {
				input := insertBefore(t, string(testMinimalEventInput), "END:VEVENT",
					property+":"+strings.Repeat(`a\,b,`, entries-1)+`a\,b`)
				var got []string
				allocated := allocatedBytes(func() {
					calendar, err := ical.ReadSingle(strings.NewReader(input))
					require.NoError(t, err)
					got = calendar.Events[0].Categories
					if property == "RESOURCES" {
						got = calendar.Events[0].Resources
					}
				})
				require.Len(t, got, entries)
				for _, entry := range got {
					require.Equal(t, "a,b", entry)
				}
				t.Logf("%d entries, %d input bytes: %d bytes allocated", entries, len(input), allocated)
				return allocated
			}
			measure(small) // warm the parser pool
			// Buffer doubling makes growth uneven, so allow twice the linear amount.
			assert.LessOrEqual(t, measure(small*factor), 2*factor*measure(small))
		})
	}
}

// TestMalformedListAllocations verifies that the commas in a list whose first value is
// invalid cannot reserve more memory than a valid list of the same length would need.
func TestMalformedListAllocations(t *testing.T) {
	const length = 1 << 20
	tests := []struct {
		name     string
		calendar string
		marker   string
		prefix   string
		suffix   string
		// maxPerByte is the size of one parsed value divided by its shortest
		// length in the input (with its comma), rounded up.
		maxPerByte float64
	}{
		{name: "EXDATE", calendar: string(testMinimalEventInput), marker: "END:VEVENT", prefix: "EXDATE:", maxPerByte: 6},
		{name: "RDATE", calendar: string(testMinimalEventInput), marker: "END:VEVENT", prefix: "RDATE:", maxPerByte: 8},
		{name: "RDATE period", calendar: string(testMinimalEventInput), marker: "END:VEVENT", prefix: "RDATE;VALUE=PERIOD:", maxPerByte: 7},
		{name: "FREEBUSY", calendar: testFreeBusyInput, marker: "END:VFREEBUSY", prefix: "FREEBUSY:", maxPerByte: 7},
		{name: "timezone RDATE", calendar: testTimezoneInput, marker: "END:STANDARD", prefix: "RDATE:", maxPerByte: 3},
		{name: "MEMBER", calendar: string(testMinimalEventInput), marker: "END:VEVENT", prefix: "ATTENDEE;MEMBER=", suffix: ":mailto:a@example.com", maxPerByte: 3},
		{name: "BYDAY", calendar: string(testMinimalEventInput), marker: "END:VEVENT", prefix: "RRULE:FREQ=DAILY;BYDAY=", maxPerByte: 8},
		{name: "BYSECOND", calendar: string(testMinimalEventInput), marker: "END:VEVENT", prefix: "RRULE:FREQ=DAILY;BYSECOND=", maxPerByte: 4},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			measure := func(filler string) float64 {
				input := insertBefore(t, tc.calendar, tc.marker, tc.prefix+strings.Repeat(filler, length)+tc.suffix)
				return float64(allocatedBytes(func() {
					_, err := ical.ReadSingle(strings.NewReader(input))
					require.Error(t, err)
				}))
			}
			measure("x") // warm the parser pool
			// A line without commas costs the same to read, so the difference is the list.
			list := measure(",") - measure("x")
			t.Logf("%.1f bytes allocated per comma", list/length)
			// Allow for rounding up to a size class.
			assert.LessOrEqual(t, list, tc.maxPerByte*length+64*1024)
		})
	}
}

// TestLenientMalformedListAllocations verifies that malformed lines do not each copy
// the values that earlier lines added to the same property.
func TestLenientMalformedListAllocations(t *testing.T) {
	const (
		valid = 10_240 // fills its slice exactly, so that the next line has to grow it
		bad   = 200
	)
	tests := []struct {
		name  string
		value string
		count func(event *model.Event) int
	}{
		{name: "EXDATE", value: "20240101T000000Z", count: func(e *model.Event) int { return len(e.ExceptionDates) }},
		{name: "RDATE", value: "20240101T000000Z", count: func(e *model.Event) int { return len(e.Rdate) }},
		{name: "CATEGORIES", value: "work", count: func(e *model.Event) int { return len(e.Categories) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			line := tc.name + ":" + strings.Repeat(tc.value+",", valid-1) + tc.value
			calendar := insertBefore(t, string(testMinimalEventInput), "END:VEVENT", line)
			measure := func(input string, wantProblems int) uint64 {
				return allocatedBytes(func() {
					calendars, problems, err := ical.ReadLenient(strings.NewReader(input))
					require.NoError(t, err)
					require.Len(t, problems, wantProblems)
					require.Equal(t, valid, tc.count(&calendars[0].Events[0]))
				})
			}
			badLine := fmt.Sprintf(`%s:%s,\x`, tc.name, tc.value)
			withBad := insertBefore(t, calendar, "END:VEVENT", strings.Repeat(badLine+"\n", bad-1)+badLine)
			clean := measure(calendar, 0)
			got := measure(withBad, bad)
			t.Logf("%d bytes without malformed lines, %d with %d of them", clean, got, bad)
			assert.LessOrEqual(t, got, 4*clean)
		})
	}
}
