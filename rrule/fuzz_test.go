package rrule

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// FuzzParseRRule checks that arbitrary rules never panic and that an accepted
// rule always has a frequency and a positive interval.
func FuzzParseRRule(f *testing.F) {
	for _, seed := range []string{
		"FREQ=DAILY;COUNT=10",
		"FREQ=DAILY;UNTIL=19971224T000000Z",
		"FREQ=WEEKLY;INTERVAL=2;WKST=SU;BYDAY=MO,WE,FR",
		"FREQ=MONTHLY;BYDAY=+1SU,-1SU;BYSETPOS=-1",
		"FREQ=MONTHLY;BYMONTHDAY=-3,15",
		"FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO",
		"FREQ=YEARLY;BYYEARDAY=1,-100;BYMONTH=1,12",
		"FREQ=HOURLY;BYHOUR=9;BYMINUTE=0,20;BYSECOND=60",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, rule string) {
		parsed, err := ParseRRule(rule)
		if err != nil {
			require.Nil(t, parsed)
			return
		}
		require.NotEmpty(t, parsed.Frequency)
		require.Positive(t, parsed.Interval)
	})
}
