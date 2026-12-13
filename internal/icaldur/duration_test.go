package icaldur

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseICalDuration(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantDays    int
		want        time.Duration
		expectError error
	}{
		{name: "hours only", input: "PT1H", want: time.Hour},
		{name: "minutes only", input: "PT1M", want: time.Minute},
		{name: "seconds only", input: "PT1S", want: time.Second},
		{name: "hours and minutes", input: "PT1H30M", want: time.Hour + time.Minute*30},
		{name: "hours minutes and seconds", input: "PT1H30M1S", want: time.Hour + time.Minute*30 + time.Second},
		{name: "days and time", input: "P15DT5H0M20S", wantDays: 15, want: time.Hour*5 + time.Minute*0 + time.Second*20},
		{name: "positive duration prefix", input: "+P15DT5H0M20S", wantDays: 15, want: time.Hour*5 + time.Minute*0 + time.Second*20},
		{name: "negative duration prefix", input: "-P15DT5H0M20S", wantDays: -15, want: -(time.Hour*5 + time.Minute*0 + time.Second*20)},
		{name: "empty input", input: "", want: 0, expectError: errEmpty},
		{name: "bad prefix", input: "+Q15DT5H0M20S", expectError: errBadPrefix},
		{name: "unexpected character", input: "+P15DT5H0M20G", expectError: errUnexpectedChar},
		{name: "missing unit", input: "+P15DT5H0M20", expectError: errMissingUnit},
		{name: "duplicate seconds unit", input: "+P15DT5H0M20S20S", expectError: errDuplicateUnit},
		{name: "duplicate day unit", input: "P1D2D", expectError: errDuplicateUnit},
		{name: "no components after prefix", input: "P", expectError: errNoComponents},
		{name: "no time components after T", input: "PT", expectError: errNoComponents},
		{name: "T without time part", input: "P1DT", expectError: errTWithoutTimePart},
		{name: "duplicate T in time-only duration", input: "PTT1H", expectError: errDuplicateT},
		{name: "duplicate T after date part", input: "P1DTT1H", expectError: errDuplicateT},
		{name: "weeks only single digit", input: "P2W", wantDays: 14},
		{name: "weeks only multi digit", input: "P10W", wantDays: 70},
		{name: "weeks positive prefix", input: "+P1W", wantDays: 7},
		{name: "weeks negative prefix", input: "-P3W", wantDays: -21},
		{name: "weeks zero", input: "P0W"},
		{name: "weeks mixed with other components", input: "P2W1D", expectError: errMixedWeeks},
		{name: "days only", input: "P1D", wantDays: 1},
		{name: "day of hours", input: "PT24H", want: 24 * time.Hour},
		{name: "days longer than a time.Duration", input: "P200000D", wantDays: 200000},
		{name: "days overflow", input: "P2147483648D", expectError: errOverflow},
		{name: "weeks longer than a time.Duration", input: "P31000W", wantDays: 217000},
		{name: "weeks overflow", input: "P306783379W", expectError: errOverflow},
		{name: "hours overflow to wrong positive", input: "PT5124096H", expectError: errOverflow},
		{name: "overflow across units", input: "PT2562047H48M", expectError: errOverflow},
		{name: "number overflows int64", input: "PT99999999999999999999S", expectError: errOverflow},
		{name: "largest duration", input: "P2147483647DT2562047H47M16S", wantDays: 2147483647, want: 2562047*time.Hour + 47*time.Minute + 16*time.Second},
		{name: "hours after seconds", input: "PT5S3H", expectError: errUnitOrder},
		{name: "hours after minutes", input: "PT5M3H", expectError: errUnitOrder},
		{name: "minutes after seconds", input: "PT5S3M", expectError: errUnitOrder},
		{name: "minutes skipped", input: "PT1H30S", expectError: errMinutesSkipped},
		{name: "minutes skipped after days", input: "P1DT2H3S", expectError: errMinutesSkipped},
		{name: "hours minutes seconds", input: "PT1H2M3S", want: time.Hour + 2*time.Minute + 3*time.Second},
		{name: "days then seconds only", input: "P1DT3S", wantDays: 1, want: 3 * time.Second},
		{name: "minutes then seconds", input: "PT2M3S", want: 2*time.Minute + 3*time.Second},
		{name: "leading space", input: " P1D", expectError: errBadPrefix},
		{name: "trailing space", input: "P1D ", expectError: errMissingUnit},
		{name: "weeks missing unit", input: "PW", expectError: errMissingUnit},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			gotDays, got, err := ParseICalDuration(test.input)
			if test.expectError != nil {
				require.ErrorIs(t, err, test.expectError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.wantDays, gotDays)
			assert.Equal(t, test.want, got)
		})
	}
}

func BenchmarkParseICalDuration(b *testing.B) {
	for b.Loop() {
		_, _, err := ParseICalDuration("P15DT5H0M20S")
		if err != nil {
			b.Fatal(err)
		}
	}
}
