package test

import (
	_ "embed"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/lenient/invalid_property_then_valid.ical
	testLenientPropertyThenValidInput string
	//go:embed test_data/lenient/invalid_holiday_feed.ical
	testLenientHolidayFeedInput string
	//go:embed test_data/lenient/invalid_many_problems.ical
	testLenientManyProblemsInput string
	//go:embed test_data/lenient/invalid_partly_valid_properties.ical
	testLenientPartlyValidPropertiesInput string
	//go:embed test_data/lenient/invalid_misplaced_end.ical
	testLenientMisplacedEndInput string
	//go:embed test_data/lenient/invalid_empty_line_in_fold.ical
	testLenientEmptyLineInFoldInput string
)

// expectedProblem is a ParseError to expect; a problem matches if it wraps err.
type expectedProblem struct {
	line      int
	component string
	property  string
	err       error
}

// assertProblems checks that problems are the expected ones, in the same order.
func assertProblems(t *testing.T, expected []expectedProblem, problems []*ical.ParseError) {
	t.Helper()
	require.Len(t, problems, len(expected), "%v", problems)
	for i, want := range expected {
		problem := problems[i]
		got := expectedProblem{problem.Line, problem.Component, problem.Property, want.err}
		assert.Equal(t, want, got)
		require.ErrorIs(t, problem, want.err)
	}
}

func TestReadLenientHolidayFeed(t *testing.T) {
	_, err := ical.Read(strings.NewReader(testLenientHolidayFeedInput))
	require.Error(t, err, "fixture must be one that Read rejects")

	calendars, problems, err := ical.ReadLenient(strings.NewReader(testLenientHolidayFeedInput))
	require.NoError(t, err)
	count := 5
	holiday := func(uid, summary, id string, start model.DateTime) model.Event {
		return model.Event{
			UID:     uid,
			Start:   start,
			Class:   model.ClassPublic,
			Summary: model.TextValue{Value: summary, Language: "en"},
			Transp:  model.TranspTransparent,
			RRule:   &rrule.RRule{Frequency: rrule.FrequencyYearly, Interval: 1, Count: &count},
			XProp:   []model.ExtensionProperty{{Name: "X-APPLE-UNIVERSAL-ID", Value: id}},
		}
	}
	require.Len(t, calendars, 1)
	assert.Equal(t, []model.Event{
		holiday("new-years-day@example.com", "New Year’s Day", "00000000-0000-0000-0000-000000000001", model.NewDate(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))),
		holiday("independence-day@example.com", "Independence Day", "00000000-0000-0000-0000-000000000002", model.NewDate(time.Date(2025, 7, 4, 0, 0, 0, 0, time.UTC))),
	}, calendars[0].Events)
	assertProblems(t, []expectedProblem{
		{9, "VEVENT", "DTSTAMP", icalerr.ErrParseErrorInComponent},
		{19, "VEVENT", "DTSTAMP", icalerr.ErrParseErrorInComponent},
		{8, "VEVENT", "", icalerr.ErrMissingEventDTStampProperty},
		{18, "VEVENT", "", icalerr.ErrMissingEventDTStampProperty},
	}, problems)
}

func TestReadLenientManyProblems(t *testing.T) {
	calendars, problems, err := ical.ReadLenient(strings.NewReader(testLenientManyProblemsInput))
	require.NoError(t, err)
	assertProblems(t, []expectedProblem{
		// Found while reading
		{5, "STANDARD", "", icalerr.ErrMissingObservanceOffsetTo},
		{18, "VTIMEZONE", "", icalerr.ErrMissingTimezoneTZIDProperty},
		{21, "VTIMEZONE", "", icalerr.ErrMissingTimezoneTZIDProperty},
		{26, "VEVENT", "UID", icalerr.ErrDuplicatePropertyInComponent},
		{30, "VEVENT", "SUMMARY", icalerr.ErrInvalidTextEscape},
		{31, "VEVENT", "", icalerr.ErrInvalidPropertyLine},
		{32, "VEVENT", "ATTENDEE", icalerr.ErrDuplicateParameter},
		{37, "VALARM", "DTSTART", icalerr.ErrPropertyNotAllowedInAlarm},
		{34, "VALARM", "", icalerr.ErrMissingAlarmTriggerProperty},
		{49, "VTODO", "STATUS", icalerr.ErrInvalidEnumValue},
		{47, "VTODO", "", icalerr.ErrMissingTodoUIDProperty},
		{56, "VJOURNAL", "", icalerr.ErrMissingJournalDTStampProperty},
		{59, "VFREEBUSY", "", icalerr.ErrUTCValueRequired},
		// Found at END:VCALENDAR
		{1, "VCALENDAR", "", icalerr.ErrMissingCalendarVersionProperty},
		{41, "VEVENT", "", icalerr.ErrMismatchedDateValueTypes},
		{10, "VTIMEZONE", "", icalerr.ErrDuplicateTimezoneTZID},
		{24, "VEVENT", "", icalerr.ErrUnknownTZID},
		{41, "VEVENT", "", icalerr.ErrUnknownTZID},
	}, problems)

	require.Len(t, calendars, 1)
	calendar := calendars[0]
	assert.Len(t, calendar.TimeZones, 4)
	assert.Len(t, calendar.Todos, 1)
	assert.Len(t, calendar.Journals, 1)
	assert.Len(t, calendar.FreeBusys, 1)
	require.Len(t, calendar.Events, 3)
	first := calendar.Events[0]
	require.Len(t, first.Alarms, 1)
	assert.Equal(t, model.AlarmActionDisplay, first.Alarms[0].Action)
	assert.NotEmpty(t, first.Alarms[0].Summary)
	assert.NotEmpty(t, first.Alarms[0].Description)
	first.Alarms = nil
	assert.Equal(t, model.Event{
		UID:      "first@example.com",
		DTStamp:  utcDT(1997, 1, 1, 0, 0, 0),
		Start:    localDT("Nowhere", 1998, 2, 1, 8, 30, 15),
		End:      localDT("Nowhere", 1998, 2, 2, 0, 0, 0),
		Location: text("Here"),
	}, first)
	assert.Equal(t, model.Event{
		UID:     "valid@example.com",
		DTStamp: utcDT(1997, 1, 1, 0, 0, 0),
		Start:   localDT("America/New_York", 1997, 1, 1, 0, 0, 0),
	}, calendar.Events[2])
}

// A property that is only found to be invalid after part of it was parsed must not
// leave that part behind.
func TestReadLenientDropsPropertiesWhole(t *testing.T) {
	calendars, problems, err := ical.ReadLenient(strings.NewReader(testLenientPartlyValidPropertiesInput))
	require.NoError(t, err)
	assert.Len(t, problems, 8)
	require.Len(t, calendars, 1)
	assert.Equal(t, &model.Calendar{
		Version: "2.0",
		ProdID:  "-//Test//EN",
		TimeZones: []model.TimeZone{{
			TimeZoneID: "America/New_York",
			Standard: []model.TimeZoneProperty{{
				DTStart:            floatDT(1970, 1, 0),
				TimeZoneOffsetFrom: "-0500",
				TimeZoneOffsetTo:   "-0500",
			}},
		}},
		Events: []model.Event{{
			UID:     "event@example.com",
			DTStamp: utcDT(1997, 1, 1, 0, 0, 0),
			Start:   utcDT(1997, 1, 1, 0, 0, 0),
		}},
		Todos:     []model.Todo{{UID: "todo@example.com", DTStamp: utcDT(1997, 1, 1, 0, 0, 0)}},
		Journals:  []model.Journal{{UID: "journal@example.com", DTStamp: utcDT(1997, 1, 1, 0, 0, 0)}},
		FreeBusys: []model.FreeBusy{{UID: "freebusy@example.com", DTStamp: utcDT(1997, 1, 1, 0, 0, 0)}},
	}, calendars[0])
}

// TestReadLenientCountZero checks that an RRULE with COUNT=0 is dropped whole.
// RFC 5545 3.3.10 counts DTSTART as the first occurrence, so the event keeps
// that one occurrence instead of losing COUNT and repeating forever.
func TestReadLenientCountZero(t *testing.T) {
	calendars, problems, err := ical.ReadLenient(strings.NewReader(testRRuleCountZeroInput))
	require.NoError(t, err)
	assertProblems(t, []expectedProblem{
		{8, "VEVENT", "RRULE", icalerr.ErrInvalidRRule},
	}, problems)
	require.Len(t, calendars, 1)
	assert.Equal(t, []model.Event{{
		UID:     "rrule@example.com",
		DTStamp: utcDT(1997, 1, 1, 0, 0, 0),
		Start:   utcDT(1997, 9, 2, 9, 0, 0),
	}}, calendars[0].Events)
}

func TestReadLenientBrokenStructure(t *testing.T) {
	testCases := []struct {
		name      string
		input     string
		err       error
		calendars int
	}{
		{"No calendar", "", icalerr.ErrNoCalendarFound, 0},
		{"Content before calendar", testInvalidBeginCalendarInput, icalerr.ErrInvalidCalendarFormatMissingBegin, 0},
		{"Content between calendars", testMultipleCalendarsContentBetweenInput, icalerr.ErrContentAfterEndBlock, 1},
		{"Misplaced BEGIN", testMultipleCalendarsNestedBeginInput, icalerr.ErrNestedBeginVCalendar, 1},
		{"Misplaced END", testLenientMisplacedEndInput, icalerr.ErrUnexpectedEndBlock, 0},
		{"Unterminated calendar", testMultipleCalendarsMissingEndInput, icalerr.ErrInvalidCalendarFormatMissingEnd, 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			calendars, problems, err := ical.ReadLenient(strings.NewReader(tc.input))
			require.ErrorIs(t, err, tc.err)
			assert.Empty(t, problems)
			assert.Len(t, calendars, tc.calendars)
		})
	}
}

func TestReadLenientIOError(t *testing.T) {
	for _, lastBytes := range []string{"", "BEGIN:VCAL", "BEGIN:VCALENDAR\nVERS"} {
		t.Run(lastBytes, func(t *testing.T) {
			reader := io.MultiReader(strings.NewReader(testValidCalendarInput+lastBytes), errReader{err: errBoom})
			calendars, problems, err := ical.ReadLenient(reader)
			require.ErrorIs(t, err, errBoom)
			assert.Empty(t, problems)
			assert.Len(t, calendars, 1)
		})
	}
}

// Empty lines and a byte order mark are not part of RFC 5545 (section 3.1), but
// common in published feeds. ReadLenient skips them and reports each one.
func TestReadLenientBlankLinesAndBOM(t *testing.T) {
	emptyLines := func(lines ...int) []expectedProblem {
		problems := make([]expectedProblem, 0, len(lines))
		for _, line := range lines {
			problems = append(problems, expectedProblem{line, "", "", icalerr.ErrInvalidCalendarEmptyLine})
		}
		return problems
	}
	minimalEvent := func(uid string) model.Event {
		return model.Event{UID: uid, DTStamp: utcDT(1970, 1, 1, 0, 0, 0), Start: utcDT(1970, 1, 1, 0, 0, 0)}
	}
	blankLinesEvent := minimalEvent("minimal@example.com")
	blankLinesEvent.Summary = text("Minimal Event")
	blankLinesEvent.Alarms = []model.Alarm{{Action: model.AlarmActionAudio, Trigger: triggerStart(-15 * time.Minute)}}

	testCases := []struct {
		name      string
		input     string
		problems  []expectedProblem
		calendars []*model.Calendar
	}{
		{
			// The SUMMARY continuation after an empty line joins the line before it.
			name:     "Blank lines",
			input:    testCalendarBlankLinesInput,
			problems: emptyLines(1, 4, 6, 11, 13, 17, 20, 21, 23, 25, 26),
			calendars: []*model.Calendar{{
				ProdID: "-//Event//Event Calendar//EN", Version: "2.0",
				Events: []model.Event{blankLinesEvent},
			}},
		},
		{
			name:     "Blank lines between and after calendars",
			input:    testMultipleCalendarsBlankLinesInput,
			problems: emptyLines(10, 11, 21),
			calendars: []*model.Calendar{
				{ProdID: "-//First//EN", Version: "2.0", Events: []model.Event{minimalEvent("first@example.com")}},
				{ProdID: "-//Second//EN", Version: "2.0", Events: []model.Event{minimalEvent("second@example.com")}},
			},
		},
		{
			name:     "Byte order mark",
			input:    testCalendarBOMInput,
			problems: []expectedProblem{{1, "", "", icalerr.ErrInvalidCalendarByteOrderMark}},
			calendars: []*model.Calendar{{
				ProdID: "-//Bom//EN", Version: "2.0",
				Events: []model.Event{minimalEvent("bom@example.com")},
			}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ical.Read(strings.NewReader(tc.input))
			require.Error(t, err, "fixture must be one that Read rejects")

			calendars, problems, err := ical.ReadLenient(strings.NewReader(tc.input))
			require.NoError(t, err)
			assertProblems(t, tc.problems, problems)
			assert.Equal(t, tc.calendars, calendars)
		})
	}

	t.Run("Only blank lines", func(t *testing.T) {
		calendars, problems, err := ical.ReadLenient(strings.NewReader(testOnlyBlankLinesInput))
		require.ErrorIs(t, err, icalerr.ErrNoCalendarFound)
		assert.Nil(t, calendars)
		assertProblems(t, emptyLines(1, 2, 3), problems)
	})
}

// An empty line between a property and its folded continuation is reported, and
// the continuation still belongs to the property. Read reports the empty line
// rather than the continuation it leaves behind.
func TestReadLenientEmptyLineInFold(t *testing.T) {
	_, err := ical.Read(strings.NewReader(testLenientEmptyLineInFoldInput))
	var parseErr *ical.ParseError
	require.ErrorAs(t, err, &parseErr)
	assert.Equal(t, 9, parseErr.Line)
	require.ErrorIs(t, err, icalerr.ErrInvalidCalendarEmptyLine)

	calendars, problems, err := ical.ReadLenient(strings.NewReader(testLenientEmptyLineInFoldInput))
	require.NoError(t, err)
	assertProblems(t, []expectedProblem{{9, "", "", icalerr.ErrInvalidCalendarEmptyLine}}, problems)
	require.Len(t, calendars, 1)
	require.Len(t, calendars[0].Events, 1)
	assert.Equal(t, "Minimal Event", calendars[0].Events[0].Summary.Value)
}

// For every fixture, ReadLenient agrees with Read if the input is valid, and
// otherwise reports something.
func TestReadLenientMatchesRead(t *testing.T) {
	fixtures := os.DirFS("test_data")
	err := fs.WalkDir(fixtures, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fixtures, path)
		if err != nil {
			return err
		}
		t.Run(path, func(t *testing.T) {
			expected, readErr := ical.Read(strings.NewReader(string(data)))
			calendars, problems, err := ical.ReadLenient(strings.NewReader(string(data)))
			if readErr != nil {
				assert.True(t, err != nil || len(problems) > 0)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, problems)
			assert.Equal(t, expected, calendars)
		})
		return nil
	})
	require.NoError(t, err)
}

// A rejected property leaves room for a valid replacement. Once accepted,
// even a zero value must survive subsequent duplicates.
func TestReadLenientKeepsFirstValidProperty(t *testing.T) {
	_, err := ical.Read(strings.NewReader(testLenientPropertyThenValidInput))
	require.ErrorIs(t, err, icalerr.ErrUnsupportedVersion)

	calendars, problems, err := ical.ReadLenient(strings.NewReader(testLenientPropertyThenValidInput))
	require.NoError(t, err)
	require.Len(t, calendars, 1)
	assert.Equal(t, "2.0", calendars[0].Version)
	require.Len(t, calendars[0].Events, 1)
	event := calendars[0].Events[0]
	assert.Equal(t, utcDT(2023, 12, 1, 12, 0, 0), event.Start)
	assert.Zero(t, event.Sequence)
	require.Len(t, event.Alarms, 1)
	assert.Equal(t, triggerStart(-10*time.Minute), event.Alarms[0].Trigger)
	assertProblems(t, []expectedProblem{
		{2, "VCALENDAR", "VERSION", icalerr.ErrUnsupportedVersion},
		{8, "VEVENT", "DTSTART", icalerr.ErrParseErrorInComponent},
		{10, "VEVENT", "SEQUENCE", icalerr.ErrParseErrorInComponent},
		{12, "VEVENT", "SEQUENCE", icalerr.ErrDuplicatePropertyInComponent},
		{15, "VALARM", "TRIGGER", icalerr.ErrInvalidAlarmTrigger},
		{18, "VEVENT", "DTSTART", icalerr.ErrDuplicatePropertyInComponent},
	}, problems)
}

func TestReadLenientOneByteStreamingEmptyLineInFold(t *testing.T) {
	wantCals, wantProblems, err := ical.ReadLenient(strings.NewReader(testLenientEmptyLineInFoldInput))
	require.NoError(t, err)

	gotCals, gotProblems, err := ical.ReadLenient(iotest.OneByteReader(strings.NewReader(testLenientEmptyLineInFoldInput)))
	require.NoError(t, err)
	assert.Equal(t, wantCals, gotCals)
	assert.Equal(t, wantProblems, gotProblems)
}
