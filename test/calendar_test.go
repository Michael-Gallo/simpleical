package test

import (
	"bytes"
	_ "embed"
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errBoom = errors.New("boom")

// errReader always fails on Read, used to verify I/O errors are preserved.
type errReader struct {
	err error
}

func (r errReader) Read([]byte) (int, error) {
	return 0, r.err
}

var (
	//go:embed test_data/calendar/valid_calendar_with_event_and_timezone.ical
	testIcalWithEventAndTimezoneInput string
	//go:embed test_data/calendar/valid_calendar.ical
	testValidCalendarInput string
	//go:embed test_data/calendar/invalid_empty_calendar.ical
	testEmptyCalendarInput string
	//go:embed test_data/calendar/invalid_calendar_double_begin.ical
	testCalendarDoubleBeginInput string
	//go:embed test_data/calendar/valid_calendar_trailing_whitespace.ical
	testTrailingWithSpaceInput string
	//go:embed test_data/calendar/no_begin_calendar.ical
	testInvalidBeginCalendarInput string
	//go:embed test_data/calendar/no_end_calendar.ical
	testInvalidEndCalendarInput string
	//go:embed test_data/calendar/empty_line_calendar.ical
	testInvalidEmptyLineCalendarInput string
	//go:embed test_data/calendar/invalid_calendar_blank_lines.ical
	testCalendarBlankLinesInput string
	//go:embed test_data/calendar/invalid_multiple_calendars_blank_lines.ical
	testMultipleCalendarsBlankLinesInput string
	//go:embed test_data/calendar/invalid_only_blank_lines.ical
	testOnlyBlankLinesInput string
	//go:embed test_data/calendar/invalid_calendar_bom.ical
	testCalendarBOMInput string
	//go:embed test_data/calendar/calendar_missing_version.ical
	testCalendarMissingVersionInput string
	//go:embed test_data/calendar/calendar_missing_prodid.ical
	testCalendarMissingProdIDInput string
	//go:embed test_data/calendar/valid_calendar_with_carriage_returns.ical
	testValidCalendarWithCarriageReturnsInput string
	//go:embed test_data/calendar/valid_calendar_folded_lines.ical
	testValidCalendarFoldedLinesInput string
	//go:embed test_data/calendar/valid_multiple_calendars.ical
	testMultipleCalendarsInput string
	//go:embed test_data/calendar/invalid_multiple_calendars_content_between.ical
	testMultipleCalendarsContentBetweenInput string
	//go:embed test_data/calendar/invalid_multiple_calendars_missing_end.ical
	testMultipleCalendarsMissingEndInput string
	//go:embed test_data/calendar/invalid_multiple_calendars_nested_begin.ical
	testMultipleCalendarsNestedBeginInput string
	//go:embed test_data/calendar/valid_method_after_vevent.ical
	testMethodAfterVEventInput string
	//go:embed test_data/calendar/valid_method_after_vevent_no_dtstart.ical
	testMethodAfterVEventNoDTStartInput string
	//go:embed test_data/calendar/invalid_vevent_missing_dtstart_no_method.ical
	testMissingDTStartNoMethodInput string
	//go:embed test_data/spec_gaps/valid_begin_vcalendar_trailing_whitespace.ical
	testBeginVCalendarTrailingWhitespaceInput string
	//go:embed test_data/spec_gaps/valid_component_end_trailing_whitespace.ical
	testComponentEndTrailingWhitespaceInput string
	//go:embed test_data/calendar/valid_minimal_event.ical
	testMinimalEventInput []byte
)

func TestParseCalendarSuccess(t *testing.T) {
	fullExpectedCalendar := &model.Calendar{
		ProdID:   "-//Event//Event Calendar//EN",
		Version:  "2.0",
		Method:   "REQUEST",
		CalScale: "GREGORIAN",
		Events: []model.Event{
			{
				DTStamp:     utcDT(1970, 1, 1, 0, 0, 0),
				UID:         "13235@example.com",
				Comment:     texts("I Am", "A Comment"),
				Start:       utcDT(2025, 9, 28, 18, 30, 0),
				End:         utcDT(2025, 9, 28, 20, 30, 0),
				Summary:     text("Event Summary"),
				Description: text("Event Description"),
				Location:    text("555 Fake Street"),
				Organizer: &model.Organizer{
					CommonName: "Org",
					CalAddress: &url.URL{Scheme: "mailto", Opaque: "hello@world"},
				},
				Status:       model.EventStatusConfirmed,
				Sequence:     1,
				Transp:       model.TranspOpaque,
				Contacts:     texts("Jim Dolittle, ABC Industries, +1-919-555-1234"),
				LastModified: utcDT(2021, 1, 1, 0, 0, 0),
				Categories:   []string{"first", "second", "third"},
				Geo:          &[2]float64{37.386013, -122.082932},
			},
		},
		TimeZones: []model.TimeZone{
			{
				TimeZoneID: "America/Detroit",
				Standard: []model.TimeZoneProperty{
					{
						TimeZoneOffsetFrom: model.UTCOffset("+0000"),
						TimeZoneOffsetTo:   model.UTCOffset("+0000"),
						DTStart:            floatDT(1970, 1, 0),
					},
				},
			},
		},
	}
	minimalEvent := model.Event{
		UID:     "minimal@example.com",
		DTStamp: utcDT(1970, 1, 1, 0, 0, 0),
		Start:   utcDT(1970, 1, 1, 0, 0, 0),
		Summary: text("Minimal Event"),
	}
	testCases := []struct {
		name             string
		input            string
		expectedCalendar *model.Calendar
	}{
		{
			name:             "Valid iCal event",
			input:            testIcalWithEventAndTimezoneInput,
			expectedCalendar: fullExpectedCalendar,
		},
		{
			name:  "Valid calendar",
			input: testValidCalendarInput,
			expectedCalendar: &model.Calendar{
				ProdID:   "-//Event//Event Calendar//EN",
				Version:  "2.0",
				Method:   "REQUEST",
				CalScale: "GREGORIAN",
				Events:   []model.Event{minimalEvent},
			},
		},
		{
			name:  "Calendar with trailing space",
			input: testTrailingWithSpaceInput,
			expectedCalendar: &model.Calendar{
				ProdID:   "-//Event//Event Calendar//EN",
				Version:  "2.0",
				Method:   "REQUEST   ",
				CalScale: "GREGORIAN",
				Events:   []model.Event{minimalEvent},
			},
		},
		{
			name:  "METHOD after END:VEVENT",
			input: testMethodAfterVEventInput,
			expectedCalendar: &model.Calendar{
				ProdID:  "-//Test//Calendar//EN",
				Version: "2.0",
				Method:  "REQUEST",
				Events: []model.Event{
					{
						UID:     "13235@example.com",
						DTStamp: utcDT(1970, 1, 1, 0, 0, 0),
						Start:   utcDT(2025, 9, 28, 18, 30, 0),
						Summary: text("Event"),
					},
				},
			},
		},
		{
			// Compatibility: late METHOD still exempts DTSTART after the event closes.
			name:  "METHOD after END:VEVENT without DTSTART",
			input: testMethodAfterVEventNoDTStartInput,
			expectedCalendar: &model.Calendar{
				ProdID:  "-//Test//EN",
				Version: "2.0",
				Method:  "REQUEST",
				Events: []model.Event{
					{
						UID:     "late-method-no-dtstart@example.com",
						DTStamp: utcDT(1997, 1, 1, 0, 0, 0),
						Summary: text("No DTSTART but late METHOD"),
					},
				},
			},
		},
		{
			// Compatibility: trailing whitespace on structural BEGIN/END lines.
			name:  "BEGIN:VCALENDAR with trailing whitespace",
			input: testBeginVCalendarTrailingWhitespaceInput,
			expectedCalendar: &model.Calendar{
				ProdID:  "-//Test//EN",
				Version: "2.0",
				Events: []model.Event{
					{
						UID:     "begin-space@example.com",
						DTStamp: utcDT(1997, 1, 1, 0, 0, 0),
						Start:   utcDT(1997, 1, 1, 0, 0, 0),
					},
				},
			},
		},
		{
			name:  "END component lines with trailing whitespace",
			input: testComponentEndTrailingWhitespaceInput,
			expectedCalendar: &model.Calendar{
				ProdID:  "-//Test//EN",
				Version: "2.0",
				Events: []model.Event{
					{
						UID:     "end-space@example.com",
						DTStamp: utcDT(1997, 1, 1, 0, 0, 0),
						Start:   utcDT(1997, 1, 1, 0, 0, 0),
					},
				},
			},
		},
		{
			name:             "Calendar with carriage returns",
			input:            testValidCalendarWithCarriageReturnsInput,
			expectedCalendar: fullExpectedCalendar,
		},
		{
			name:  "Calendar with folded content lines",
			input: testValidCalendarFoldedLinesInput,
			expectedCalendar: &model.Calendar{
				ProdID:   "-//Event//Event Calendar//EN",
				Version:  "2.0",
				Method:   "REQUEST",
				CalScale: "GREGORIAN",
				Events: []model.Event{
					{
						DTStamp:     utcDT(1970, 1, 1, 0, 0, 0),
						UID:         "13235@example.com",
						Start:       utcDT(2025, 9, 28, 18, 30, 0),
						End:         utcDT(2025, 9, 28, 20, 30, 0),
						Summary:     text("Event Summary"),
						Description: text("This is a long description that exists on a long line."),
						Location:    text("555 Fake Street"),
					},
				},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "Calendar with carriage returns" {
				assert.Contains(t, tc.input, "\r\n", "fixture must retain CRLF line endings")
			}
			calendar, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.NoError(t, err)
			assert.Equal(t, *tc.expectedCalendar, *calendar)
		})
	}
}

func TestParseCalendarError(t *testing.T) {
	testCases := []struct {
		name        string
		input       string
		expectedErr error
	}{
		{
			name:        "Calendar with no BEGIN:VCALENDAR",
			input:       testInvalidBeginCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarFormatMissingBegin,
		},
		{
			name:        "Calendar with no END:VCALENDAR",
			input:       testInvalidEndCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarFormatMissingEnd,
		},
		{
			name:        "Empty line in calendar",
			input:       testInvalidEmptyLineCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarEmptyLine,
		},
		{
			name:        "Blank lines, including inside a folded property",
			input:       testCalendarBlankLinesInput,
			expectedErr: icalerr.ErrInvalidCalendarEmptyLine,
		},
		{
			name:        "Only blank lines",
			input:       testOnlyBlankLinesInput,
			expectedErr: icalerr.ErrInvalidCalendarEmptyLine,
		},
		{
			name:        "Byte order mark",
			input:       testCalendarBOMInput,
			expectedErr: icalerr.ErrInvalidCalendarByteOrderMark,
		},
		{
			name:        "Calendar missing VERSION property",
			input:       testCalendarMissingVersionInput,
			expectedErr: icalerr.ErrMissingCalendarVersionProperty,
		},
		{
			name:        "Calendar missing PRODID property",
			input:       testCalendarMissingProdIDInput,
			expectedErr: icalerr.ErrMissingCalendarProdIDProperty,
		},
		{
			name:        "Empty input",
			input:       "",
			expectedErr: icalerr.ErrNoCalendarFound,
		},
		{
			name:        "Two BEGIN:VCALENDAR at top",
			input:       testCalendarDoubleBeginInput,
			expectedErr: icalerr.ErrNestedBeginVCalendar,
		},
		{
			name:        "Second calendar after END:VCALENDAR",
			input:       testMultipleCalendarsInput,
			expectedErr: icalerr.ErrContentAfterEndBlock,
		},
		{
			name:        "Empty line before BEGIN:VCALENDAR",
			input:       "\n" + testValidCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarEmptyLine,
		},
		{
			name:        "No VEVENT block",
			input:       testEmptyCalendarInput,
			expectedErr: icalerr.ErrMissingCalendarComponent,
		},
		{
			name:        "VEVENT missing DTSTART without METHOD",
			input:       testMissingDTStartNoMethodInput,
			expectedErr: icalerr.ErrMissingEventDTStartProperty,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "Byte order mark" {
				assert.Equal(t, "\ufeff", tc.input[:3], "fixture must start with a byte order mark")
			}
			calendar, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.ErrorIs(t, err, tc.expectedErr)
			assert.Nil(t, calendar)
		})
	}
}

func TestParseMultipleCalendarsSuccess(t *testing.T) {
	testCases := []struct {
		name              string
		input             string
		expectedCalendars []*model.Calendar
	}{
		{
			name:  "Two sequential calendars",
			input: testMultipleCalendarsInput,
			expectedCalendars: []*model.Calendar{
				{
					ProdID:   "-//Event//Event Calendar//EN",
					Version:  "2.0",
					Method:   "REQUEST",
					CalScale: "GREGORIAN",
					Events: []model.Event{
						{
							UID:     "first@example.com",
							DTStamp: utcDT(1970, 1, 1, 0, 0, 0),
							Start:   utcDT(1970, 1, 1, 0, 0, 0),
							Summary: text("First Calendar Event"),
						},
					},
				},
				{
					ProdID:  "-//Second//Second Calendar//EN",
					Version: "2.0",
					Events: []model.Event{
						{
							DTStamp: utcDT(1970, 1, 1, 0, 0, 0),
							UID:     "13235@example.com",
							Start:   utcDT(2025, 9, 28, 18, 30, 0),
							End:     utcDT(2025, 9, 28, 20, 30, 0),
							Summary: text("Event Summary"),
						},
					},
				},
			},
		},
		{
			name:  "Single calendar",
			input: testValidCalendarInput,
			expectedCalendars: []*model.Calendar{
				{
					ProdID:   "-//Event//Event Calendar//EN",
					Version:  "2.0",
					Method:   "REQUEST",
					CalScale: "GREGORIAN",
					Events: []model.Event{
						{
							UID:     "minimal@example.com",
							DTStamp: utcDT(1970, 1, 1, 0, 0, 0),
							Start:   utcDT(1970, 1, 1, 0, 0, 0),
							Summary: text("Minimal Event"),
						},
					},
				},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			calendars, err := ical.Read(strings.NewReader(tc.input))
			require.NoError(t, err)
			assert.Equal(t, tc.expectedCalendars, calendars)
		})
	}
}

func TestParseMultipleCalendarsError(t *testing.T) {
	testCases := []struct {
		name        string
		input       string
		expectedErr error
	}{
		{
			name:        "Empty input",
			input:       "",
			expectedErr: icalerr.ErrNoCalendarFound,
		},
		{
			name:        "Calendar with no BEGIN:VCALENDAR",
			input:       testInvalidBeginCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarFormatMissingBegin,
		},
		{
			name:        "Calendar with no END:VCALENDAR",
			input:       testInvalidEndCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarFormatMissingEnd,
		},
		{
			name:        "Nested BEGIN:VCALENDAR in first calendar",
			input:       testCalendarDoubleBeginInput,
			expectedErr: icalerr.ErrNestedBeginVCalendar,
		},
		{
			name:        "Nested BEGIN:VCALENDAR in second calendar",
			input:       testMultipleCalendarsNestedBeginInput,
			expectedErr: icalerr.ErrNestedBeginVCalendar,
		},
		{
			name:        "Content between calendars",
			input:       testMultipleCalendarsContentBetweenInput,
			expectedErr: icalerr.ErrContentAfterEndBlock,
		},
		{
			name:        "Empty line before BEGIN:VCALENDAR",
			input:       "\n" + testValidCalendarInput,
			expectedErr: icalerr.ErrInvalidCalendarEmptyLine,
		},
		{
			name:        "Blank lines between and after calendars",
			input:       testMultipleCalendarsBlankLinesInput,
			expectedErr: icalerr.ErrInvalidCalendarEmptyLine,
		},
		{
			name:        "Second calendar missing END:VCALENDAR",
			input:       testMultipleCalendarsMissingEndInput,
			expectedErr: icalerr.ErrInvalidCalendarFormatMissingEnd,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			calendars, err := ical.Read(strings.NewReader(tc.input))
			require.ErrorIs(t, err, tc.expectedErr)
			assert.Nil(t, calendars)
		})
	}
}

func TestReadPreservesIOError(t *testing.T) {
	calendars, err := ical.Read(errReader{err: errBoom})
	require.Error(t, err)
	require.ErrorIs(t, err, errBoom)
	require.NotErrorIs(t, err, icalerr.ErrNoCalendarFound)
	assert.Nil(t, calendars)
}

// A reader that fails mid-line leaves a truncated line behind, which must not be
// reported as a parse error in place of the reader's own error.
func TestReadPreservesIOErrorMidLine(t *testing.T) {
	for _, lastBytes := range []string{"BEGIN:VCAL", "DTST", "END:VEV"} {
		t.Run(lastBytes, func(t *testing.T) {
			before, _, found := strings.Cut(testValidCalendarInput, lastBytes)
			require.True(t, found)
			failing := func() io.Reader {
				return io.MultiReader(strings.NewReader(before+lastBytes), errReader{err: errBoom})
			}

			calendars, err := ical.Read(failing())
			require.ErrorIs(t, err, errBoom)
			assert.Nil(t, calendars)

			calendar, err := ical.ReadSingle(failing())
			require.ErrorIs(t, err, errBoom)
			assert.Nil(t, calendar)
		})
	}
}

func TestReadEmptyReaderReturnsNoCalendarFound(t *testing.T) {
	calendars, err := ical.Read(io.MultiReader())
	require.ErrorIs(t, err, icalerr.ErrNoCalendarFound)
	assert.Nil(t, calendars)
}

func TestReadSinglePreservesInitialScanIOError(t *testing.T) {
	calendar, err := ical.ReadSingle(errReader{err: errBoom})
	require.Error(t, err)
	require.ErrorIs(t, err, errBoom)
	require.NotErrorIs(t, err, icalerr.ErrNoCalendarFound)
	assert.Nil(t, calendar)
}

func TestReadSingleEmptyReaderReturnsNoCalendarFound(t *testing.T) {
	calendar, err := ical.ReadSingle(io.MultiReader())
	require.ErrorIs(t, err, icalerr.ErrNoCalendarFound)
	assert.Nil(t, calendar)
}

func TestReadSingleOneByteStreaming(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
	}{
		{"folded lines", testValidCalendarFoldedLinesInput},
		{"carriage returns", testValidCalendarWithCarriageReturnsInput},
		{"full calendar", testValidCalendarInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.NoError(t, err)
			got, err := ical.ReadSingle(iotest.OneByteReader(strings.NewReader(tc.input)))
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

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
