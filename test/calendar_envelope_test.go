package test

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/calendar/valid_version_range.ical
	testVersionRangeInput string
	//go:embed test_data/calendar/valid_calscale_lowercase.ical
	testCalscaleLowercaseInput string

	//go:embed test_data/calendar/invalid_version_vcalendar.ical
	testVersionVCalendarInput string
	//go:embed test_data/calendar/invalid_version_malformed.ical
	testVersionMalformedInput string
	//go:embed test_data/calendar/invalid_version_range_below.ical
	testVersionRangeBelowInput string
	//go:embed test_data/calendar/invalid_version_range_above.ical
	testVersionRangeAboveInput string
	//go:embed test_data/calendar/invalid_version_range_including_2.ical
	testVersionRangeIncluding2Input string
	//go:embed test_data/calendar/invalid_version_trailing_whitespace.ical
	testVersionTrailingWhitespaceInput string
	//go:embed test_data/calendar/invalid_calscale.ical
	testCalscaleInvalidInput string
	//go:embed test_data/calendar/invalid_calscale_trailing_whitespace.ical
	testCalscaleTrailingWhitespaceInput string
	//go:embed test_data/calendar/invalid_property_name_empty.ical
	testPropertyNameEmptyInput string
	//go:embed test_data/calendar/invalid_property_name_with_spaces.ical
	testPropertyNameWithSpacesInput string
	//go:embed test_data/calendar/invalid_parameter_without_value.ical
	testParameterWithoutValueInput string
	//go:embed test_data/calendar/invalid_parameter_before_valid.ical
	testParameterBeforeValidInput string
	//go:embed test_data/calendar/invalid_parameter_empty.ical
	testParameterEmptyInput string
	//go:embed test_data/calendar/invalid_parameter_name.ical
	testParameterNameInput string
)

func TestValidCalendarEnvelope(t *testing.T) {
	calendar, err := ical.ReadSingle(strings.NewReader(testVersionRangeInput))
	require.NoError(t, err)
	assert.Equal(t, "2.0;2.0", calendar.Version)

	calendar, err = ical.ReadSingle(strings.NewReader(testCalscaleLowercaseInput))
	require.NoError(t, err)
	assert.Equal(t, "gregorian", calendar.CalScale)
}

func TestInvalidCalendarEnvelope(t *testing.T) {
	testCases := []struct {
		name        string
		input       string
		expectedErr error
	}{
		{"vCalendar 1.0", testVersionVCalendarInput, icalerr.ErrUnsupportedVersion},
		{"malformed VERSION", testVersionMalformedInput, icalerr.ErrUnsupportedVersion},
		{"VERSION range below 2.0", testVersionRangeBelowInput, icalerr.ErrUnsupportedVersion},
		{"VERSION range above 2.0", testVersionRangeAboveInput, icalerr.ErrUnsupportedVersion},
		// 2.0 is the only registered iCalendar version, so a range may not name any other.
		{"VERSION range from 1.0 to 2.0", testVersionRangeIncluding2Input, icalerr.ErrUnsupportedVersion},
		{"VERSION with trailing whitespace", testVersionTrailingWhitespaceInput, icalerr.ErrUnsupportedVersion},
		{"unknown CALSCALE", testCalscaleInvalidInput, icalerr.ErrUnsupportedCalscale},
		{"CALSCALE with trailing whitespace", testCalscaleTrailingWhitespaceInput, icalerr.ErrUnsupportedCalscale},
		{"empty property name", testPropertyNameEmptyInput, icalerr.ErrInvalidPropertyLine},
		{"property name with spaces", testPropertyNameWithSpacesInput, icalerr.ErrInvalidPropertyLine},
		{"parameter without a value", testParameterWithoutValueInput, icalerr.ErrInvalidPropertyLine},
		{"parameter without a value before a valid one", testParameterBeforeValidInput, icalerr.ErrInvalidPropertyLine},
		{"empty parameter", testParameterEmptyInput, icalerr.ErrInvalidPropertyLine},
		{"parameter name with a space", testParameterNameInput, icalerr.ErrInvalidPropertyLine},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			calendar, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.ErrorIs(t, err, tc.expectedErr)
			assert.Nil(t, calendar)
		})
	}
}
