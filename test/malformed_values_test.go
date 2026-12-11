package test

import (
	_ "embed"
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
	//go:embed test_data/events/invalid_sequence_negative.ical
	testSequenceNegativeInput string
	//go:embed test_data/events/invalid_alarm_repeat_negative.ical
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
		{"negative SEQUENCE", testSequenceNegativeInput, icalerr.ErrNegativeInteger},
		{"negative REPEAT", testAlarmRepeatNegativeInput, icalerr.ErrNegativeInteger},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(test.input))
			require.ErrorIs(t, err, test.expectedErr)
		})
	}
}
