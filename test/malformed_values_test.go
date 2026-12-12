package test

import (
	_ "embed"
	"math"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icaldur"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/events/invalid_duration_overflow.ical
	testDurationOverflowInput string
	//go:embed test_data/events/invalid_duration_unit_order.ical
	testDurationUnitOrderInput string
	//go:embed test_data/events/invalid_dtstart_signed_digits.ical
	testDTStartSignedDigitsInput string
	//go:embed test_data/events/invalid_geo_latitude_nan.ical
	testGeoLatitudeNaNInput string
	//go:embed test_data/events/invalid_geo_longitude_exponent.ical
	testGeoLongitudeExponentInput string
	//go:embed test_data/events/invalid_duration_minutes_skipped.ical
	testDurationMinutesSkippedInput string
	//go:embed test_data/events/invalid_duration_weeks_and_days.ical
	testDurationWeeksAndDaysInput string
	//go:embed test_data/events/invalid_alarm_trigger_minutes_skipped.ical
	testAlarmTriggerMinutesSkippedInput string
	//go:embed test_data/freebusy/invalid_freebusy_period_minutes_skipped.ical
	testFreeBusyPeriodMinutesSkippedInput string
	//go:embed test_data/events/invalid_sequence_out_of_range.ical
	testSequenceOutOfRangeInput string
	//go:embed test_data/events/invalid_alarm_repeat_out_of_range.ical
	testAlarmRepeatOutOfRangeInput string
	//go:embed test_data/events/valid_sequence_negative.ical
	testSequenceNegativeInput string
	//go:embed test_data/events/valid_alarm_repeat_negative.ical
	testAlarmRepeatNegativeInput string
)

// Values that Go's own number parsing accepts, or wraps, but RFC 5545 does not allow.
func TestMalformedValuesRejected(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expectedErr error
	}{
		{"DURATION overflows", testDurationOverflowInput, icalerr.ErrParseErrorInComponent},
		{"DURATION units out of order", testDurationUnitOrderInput, icalerr.ErrParseErrorInComponent},
		{"DTSTART with signed digits", testDTStartSignedDigitsInput, icaldur.ErrInvalidTimeFormat},
		{"GEO latitude NaN", testGeoLatitudeNaNInput, icalerr.ErrInvalidGeoPropertyLatitude},
		{"GEO longitude with exponent", testGeoLongitudeExponentInput, icalerr.ErrInvalidGeoPropertyLongitude},
		{"DURATION skips minutes", testDurationMinutesSkippedInput, icalerr.ErrParseErrorInComponent},
		{"DURATION mixes weeks and days", testDurationWeeksAndDaysInput, icalerr.ErrParseErrorInComponent},
		{"TRIGGER skips minutes", testAlarmTriggerMinutesSkippedInput, icalerr.ErrInvalidAlarmTrigger},
		{"FREEBUSY period skips minutes", testFreeBusyPeriodMinutesSkippedInput, icalerr.ErrParseErrorInComponent},
		{"SEQUENCE above the INTEGER range", testSequenceOutOfRangeInput, icalerr.ErrIntegerOutOfRange},
		{"REPEAT above the INTEGER range", testAlarmRepeatOutOfRangeInput, icalerr.ErrIntegerOutOfRange},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(test.input))
			require.ErrorIs(t, err, test.expectedErr)
		})
	}
}

// The INTEGER type (RFC 5545 section 3.3.8) is signed, and neither SEQUENCE nor
// REPEAT narrows it, so negative values within the INTEGER range must parse.
func TestNegativeIntegersAccepted(t *testing.T) {
	calendar, err := ical.ReadSingle(strings.NewReader(testSequenceNegativeInput))
	require.NoError(t, err)
	require.Equal(t, math.MinInt32, calendar.Events[0].Sequence)

	calendar, err = ical.ReadSingle(strings.NewReader(testAlarmRepeatNegativeInput))
	require.NoError(t, err)
	require.NotNil(t, calendar.Events[0].Alarms[0].Repeat)
	require.Equal(t, -1, *calendar.Events[0].Alarms[0].Repeat)
}
