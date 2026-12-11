package test

import (
	_ "embed"
	"errors"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/parse_errors/invalid_text_escape_folded.ical
	testParseErrorTextEscapeInput string
	//go:embed test_data/parse_errors/invalid_duplicate_parameter.ical
	testParseErrorDuplicateParameterInput string
	//go:embed test_data/parse_errors/invalid_second_event_missing_uid.ical
	testParseErrorEventMissingUIDInput string
	//go:embed test_data/parse_errors/invalid_todo_with_alarm_missing_uid.ical
	testParseErrorTodoMissingUIDInput string
	//go:embed test_data/parse_errors/invalid_second_event_unknown_tzid.ical
	testParseErrorUnknownTZIDInput string
	//go:embed test_data/parse_errors/invalid_duplicate_tzid.ical
	testParseErrorDuplicateTZIDInput string
	//go:embed test_data/parse_errors/invalid_second_calendar_bad_priority.ical
	testParseErrorSecondCalendarInput string
)

func TestParseErrorPosition(t *testing.T) {
	testCases := []struct {
		name      string
		input     string
		line      int
		component string
		property  string
		err       error
	}{
		{
			name:      "Property after blank and folded lines",
			input:     testParseErrorTextEscapeInput,
			line:      11,
			component: "VEVENT",
			property:  "SUMMARY",
			err:       icalerr.ErrInvalidTextEscape,
		},
		{
			name:      "Property in second calendar",
			input:     testParseErrorSecondCalendarInput,
			line:      17,
			component: "VEVENT",
			property:  "PRIORITY",
			err:       icalerr.ErrInvalidPriority,
		},
		{
			name:      "Property with invalid parameters",
			input:     testParseErrorDuplicateParameterInput,
			line:      8,
			component: "VEVENT",
			property:  "ATTENDEE",
			err:       icalerr.ErrDuplicateParameter,
		},
		{
			name:      "Line that is not a property",
			input:     testIcalMissingColonInput,
			line:      23,
			component: "VEVENT",
			err:       icalerr.ErrInvalidPropertyLine,
		},
		{
			name:      "Invalid event",
			input:     testParseErrorEventMissingUIDInput,
			line:      14,
			component: "VEVENT",
			err:       icalerr.ErrMissingEventUIDProperty,
		},
		{
			name:      "Invalid todo",
			input:     testParseErrorTodoMissingUIDInput,
			line:      4,
			component: "VTODO",
			err:       icalerr.ErrMissingTodoUIDProperty,
		},
		{
			name:      "Invalid alarm",
			input:     testEventAlarmMissingActionInput,
			line:      10,
			component: "VALARM",
			err:       icalerr.ErrMissingAlarmActionProperty,
		},
		{
			name:      "Unknown TZID",
			input:     testParseErrorUnknownTZIDInput,
			line:      17,
			component: "VEVENT",
			err:       icalerr.ErrUnknownTZID,
		},
		{
			name:      "Duplicate VTIMEZONE",
			input:     testParseErrorDuplicateTZIDInput,
			line:      12,
			component: "VTIMEZONE",
			err:       icalerr.ErrDuplicateTimezoneTZID,
		},
		{
			name:      "Misplaced BEGIN",
			input:     testCalendarDoubleBeginInput,
			line:      2,
			component: "VCALENDAR",
			err:       icalerr.ErrNestedBeginVCalendar,
		},
		{
			name:      "Invalid calendar",
			input:     testCalendarMissingVersionInput,
			line:      1,
			component: "VCALENDAR",
			err:       icalerr.ErrMissingCalendarVersionProperty,
		},
		{
			name:      "Unterminated calendar",
			input:     testInvalidEndCalendarInput,
			line:      1,
			component: "VCALENDAR",
			err:       icalerr.ErrInvalidCalendarFormatMissingEnd,
		},
		{
			name:  "Content before calendar",
			input: testInvalidBeginCalendarInput,
			line:  1,
			err:   icalerr.ErrInvalidCalendarFormatMissingBegin,
		},
		{
			name:  "Content between calendars",
			input: testMultipleCalendarsContentBetweenInput,
			line:  10,
			err:   icalerr.ErrContentAfterEndBlock,
		},
		{
			name:  "Second calendar",
			input: testMultipleCalendarsInput,
			line:  13,
			err:   icalerr.ErrContentAfterEndBlock,
		},
		{
			name:  "No calendar",
			input: "",
			err:   icalerr.ErrNoCalendarFound,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.ErrorIs(t, err, tc.err)
			var parseErr *ical.ParseError
			require.ErrorAs(t, err, &parseErr)
			assert.Equal(t, tc.line, parseErr.Line)
			assert.Equal(t, tc.component, parseErr.Component)
			assert.Equal(t, tc.property, parseErr.Property)
		})
	}
}

func TestParseErrorMessage(t *testing.T) {
	reason := errors.New("bad value for SUMMARY") //nolint:err113 // any reason will do
	testCases := []struct {
		name     string
		err      ical.ParseError
		expected string
	}{
		{
			name:     "Property",
			err:      ical.ParseError{Line: 12, Component: "VEVENT", Property: "LOCATION", Err: reason},
			expected: "line 12: VEVENT LOCATION: bad value for SUMMARY",
		},
		{
			name:     "Property named by the reason",
			err:      ical.ParseError{Line: 12, Component: "VEVENT", Property: "SUMMARY", Err: reason},
			expected: "line 12: VEVENT: bad value for SUMMARY",
		},
		{
			name:     "Outside of a calendar",
			err:      ical.ParseError{Line: 12, Err: reason},
			expected: "line 12: bad value for SUMMARY",
		},
		{
			name:     "Unknown position",
			err:      ical.ParseError{Err: reason},
			expected: "bad value for SUMMARY",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, tc.err.Error())
		})
	}
}

func TestReadIOErrorIsNotParseError(t *testing.T) {
	_, err := ical.Read(errReader{err: errBoom})
	var parseErr *ical.ParseError
	assert.NotErrorAs(t, err, &parseErr)
}
