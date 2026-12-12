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
		want        time.Duration
		expectError error
	}{
		{name: "hours only", input: "PT1H", want: time.Hour},
		{name: "minutes only", input: "PT1M", want: time.Minute},
		{name: "seconds only", input: "PT1S", want: time.Second},
		{name: "hours and minutes", input: "PT1H30M", want: time.Hour + time.Minute*30},
		{name: "hours minutes and seconds", input: "PT1H30M1S", want: time.Hour + time.Minute*30 + time.Second},
		{name: "days and time", input: "P15DT5H0M20S", want: time.Hour*24*15 + time.Hour*5 + time.Minute*0 + time.Second*20},
		{name: "positive duration prefix", input: "+P15DT5H0M20S", want: time.Hour*24*15 + time.Hour*5 + time.Minute*0 + time.Second*20},
		{name: "negative duration prefix", input: "-P15DT5H0M20S", want: -(time.Hour*24*15 + time.Hour*5 + time.Minute*0 + time.Second*20)},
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
		{name: "weeks only single digit", input: "P2W", want: 2 * 7 * 24 * time.Hour},
		{name: "weeks only multi digit", input: "P10W", want: 10 * 7 * 24 * time.Hour},
		{name: "weeks positive prefix", input: "+P1W", want: 1 * 7 * 24 * time.Hour},
		{name: "weeks negative prefix", input: "-P3W", want: -3 * 7 * 24 * time.Hour},
		{name: "weeks zero", input: "P0W", want: 0},
		{name: "weeks mixed with other components", input: "P2W1D", expectError: errMixedWeeks},
		{name: "days overflow to negative", input: "P200000D", expectError: errOverflow},
		{name: "weeks overflow to wrong positive", input: "P31000W", expectError: errOverflow},
		{name: "overflow across units", input: "P106751DT24H", expectError: errOverflow},
		{name: "number overflows int64", input: "PT99999999999999999999S", expectError: errOverflow},
		{name: "largest duration", input: "P106751DT23H47M16S", want: 106751*24*time.Hour + 23*time.Hour + 47*time.Minute + 16*time.Second},
		{name: "hours after seconds", input: "PT5S3H", expectError: errUnitOrder},
		{name: "hours after minutes", input: "PT5M3H", expectError: errUnitOrder},
		{name: "minutes after seconds", input: "PT5S3M", expectError: errUnitOrder},
		{name: "minutes skipped", input: "PT1H30S", expectError: errMinutesSkipped},
		{name: "minutes skipped after days", input: "P1DT2H3S", expectError: errMinutesSkipped},
		{name: "hours minutes seconds", input: "PT1H2M3S", want: time.Hour + 2*time.Minute + 3*time.Second},
		{name: "days then seconds only", input: "P1DT3S", want: 24*time.Hour + 3*time.Second},
		{name: "minutes then seconds", input: "PT2M3S", want: 2*time.Minute + 3*time.Second},
		{name: "leading space", input: " P1D", expectError: errBadPrefix},
		{name: "trailing space", input: "P1D ", expectError: errMissingUnit},
		{name: "weeks missing unit", input: "PW", expectError: errMissingUnit},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseICalDuration(test.input)
			if test.expectError != nil {
				require.ErrorIs(t, err, test.expectError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func BenchmarkParseICalDuration(b *testing.B) {
	for b.Loop() {
		_, err := ParseICalDuration("P15DT5H0M20S")
		if err != nil {
			b.Fatal(err)
		}
	}
}
