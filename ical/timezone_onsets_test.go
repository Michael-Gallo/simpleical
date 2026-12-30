package ical

import (
	"cmp"
	"os"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestElapsedMatchesTimeZoneDatabase compares every pair of times near each New
// York clock change with the instants that Go's time zone database gives.
func TestElapsedMatchesTimeZoneDatabase(t *testing.T) {
	file, err := os.Open("../test/test_data/calendar/valid_end_order_clock_change.ical")
	require.NoError(t, err)
	defer file.Close()
	calendar, err := ReadSingle(file)
	require.NoError(t, err)
	order := newLocalOrder(calendar.TimeZones)

	location, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	const minutes = 5 * 60
	reordered := 0
	// The fixture's rules start in 1987 and are still in use.
	for change := time.Date(1987, 1, 1, 0, 0, 0, 0, location); ; {
		_, change = change.ZoneBounds()
		if change.Year() > 2030 {
			break
		}
		midnight := time.Date(change.Year(), change.Month(), change.Day(), 0, 0, 0, 0, time.UTC)
		var times []model.DateTime
		var instants []time.Time
		for minute := 0; minute <= minutes; minute += 5 {
			local := model.NewLocalTZDateTime(midnight.Add(time.Duration(minute)*time.Minute), "America/New_York")
			instant, err := local.Resolve(nil)
			require.NoError(t, err)
			times, instants = append(times, local), append(instants, instant)
		}
		for i := range times {
			for j := range times {
				want := instants[j].Compare(instants[i])
				got := order.elapsed(&times[i], &times[j])
				require.Equal(t, want, cmp.Compare(got, 0), "%s to %s", times[i].Time, times[j].Time)
				if want != times[j].Time.Compare(times[i].Time) {
					reordered++
				}
			}
		}
	}
	assert.Positive(t, reordered)
}

func TestLocalOrderIgnoresUnusableZones(t *testing.T) {
	daylight := model.TimeZoneProperty{
		DTStart:            model.NewFloatingDateTime(time.Date(2007, 3, 11, 2, 0, 0, 0, time.UTC)),
		TimeZoneOffsetFrom: "-0500",
		TimeZoneOffsetTo:   "-0400",
	}
	start := model.NewLocalTZDateTime(time.Date(2007, 3, 11, 2, 30, 0, 0, time.UTC), "Zone")
	end := model.NewLocalTZDateTime(time.Date(2007, 3, 11, 3, 15, 0, 0, time.UTC), "Zone")
	usable := model.TimeZone{TimeZoneID: "Zone", Daylight: []model.TimeZoneProperty{daylight}}
	huge := daylight
	huge.Rdate = make([]model.DateTime, maxGapOnsets)
	for i := range huge.Rdate {
		huge.Rdate[i] = daylight.DTStart
	}

	for _, tc := range []struct {
		name      string
		timeZones []model.TimeZone
		expected  int64
	}{
		{"usable", []model.TimeZone{usable}, -15 * 60},
		{"none", nil, 45 * 60},
		{"other TZID", []model.TimeZone{{TimeZoneID: "Other", Daylight: usable.Daylight}}, 45 * 60},
		{"defined twice", []model.TimeZone{usable, usable}, 45 * 60},
		{"defined three times", []model.TimeZone{usable, usable, usable}, 45 * 60},
		{"too many onsets", []model.TimeZone{{TimeZoneID: "Zone", Daylight: []model.TimeZoneProperty{huge}}}, 45 * 60},
		{"observance without offsets", []model.TimeZone{{
			TimeZoneID: "Zone",
			Daylight:   usable.Daylight,
			Standard:   []model.TimeZoneProperty{{DTStart: daylight.DTStart}},
		}}, 45 * 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			order := newLocalOrder(tc.timeZones)
			assert.Equal(t, tc.expected, order.elapsed(&start, &end))
		})
	}
}

func TestElapsedExtremeDates(t *testing.T) {
	timeZones := []model.TimeZone{{TimeZoneID: "Zone", Daylight: []model.TimeZoneProperty{{
		DTStart:            model.NewFloatingDateTime(time.Date(1967, 4, 30, 2, 0, 0, 0, time.UTC)),
		TimeZoneOffsetFrom: "-0500",
		TimeZoneOffsetTo:   "-0400",
	}}}}
	order := newLocalOrder(timeZones)
	start := model.NewLocalTZDateTime(time.Date(1967, 4, 30, 2, 30, 0, 0, time.UTC), "Zone")
	end := model.NewLocalTZDateTime(time.Date(1967, 4, 30, 3, 15, 0, 0, time.UTC), "Zone")
	assert.Equal(t, int64(-15*60), order.elapsed(&start, &end))
	assert.Equal(t, int64(15*60), order.elapsed(&end, &start))

	first := model.NewLocalTZDateTime(time.Date(1, 1, 1, 2, 0, 0, 0, time.UTC), "Zone")
	last := model.NewLocalTZDateTime(time.Date(9999, 12, 31, 2, 0, 0, 0, time.UTC), "Zone")
	assert.Positive(t, order.elapsed(&first, &last))
	assert.Negative(t, order.elapsed(&last, &first))
}

// Ordinary pairs must not pay for the clock change check.
func TestElapsedOrdinaryPairAllocations(t *testing.T) {
	timeZones := []model.TimeZone{{TimeZoneID: "Zone", Daylight: []model.TimeZoneProperty{{
		DTStart:            model.NewFloatingDateTime(time.Date(2007, 3, 11, 2, 0, 0, 0, time.UTC)),
		TimeZoneOffsetFrom: "-0500",
		TimeZoneOffsetTo:   "-0400",
	}}}}
	start := model.NewLocalTZDateTime(time.Date(2007, 3, 11, 9, 0, 0, 0, time.UTC), "Zone")
	end := model.NewLocalTZDateTime(time.Date(2007, 3, 11, 9, 30, 0, 0, time.UTC), "Zone")
	assert.Zero(t, testing.AllocsPerRun(100, func() {
		order := newLocalOrder(timeZones)
		if order.elapsed(&start, &end) != 30*60 {
			panic("wrong elapsed time")
		}
	}))
}
