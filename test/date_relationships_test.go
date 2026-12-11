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
	//go:embed test_data/calendar/valid_date_relationships.ical
	testDateRelationshipsInput string

	//go:embed test_data/events/invalid_event_dtend_before_dtstart_utc.ical
	testEventDTEndBeforeDTStartUTCInput string
	//go:embed test_data/events/invalid_event_dtend_before_dtstart_floating.ical
	testEventDTEndBeforeDTStartFloatingInput string
	//go:embed test_data/events/invalid_event_dtend_before_dtstart_date.ical
	testEventDTEndBeforeDTStartDateInput string
	//go:embed test_data/events/invalid_event_dtend_before_dtstart_tzid.ical
	testEventDTEndBeforeDTStartTZIDInput string
	//go:embed test_data/events/invalid_event_dtend_floating_dtstart_utc.ical
	testEventDTEndFloatingDTStartUTCInput string
	//go:embed test_data/events/invalid_event_dtstart_floating_dtend_utc.ical
	testEventDTStartFloatingDTEndUTCInput string
	//go:embed test_data/freebusy/invalid_freebusy_dtend_before_dtstart.ical
	testFreeBusyDTEndBeforeDTStartInput string
	//go:embed test_data/todos/invalid_todo_due_before_dtstart.ical
	testTodoDueBeforeDTStartInput string
	//go:embed test_data/todos/invalid_todo_due_floating_dtstart_utc.ical
	testTodoDueFloatingDTStartUTCInput string

	//go:embed test_data/events/invalid_event_recurrence_id_value_type.ical
	testEventRecurrenceIDValueTypeInput string
	//go:embed test_data/todos/invalid_todo_recurrence_id_value_type.ical
	testTodoRecurrenceIDValueTypeInput string
	//go:embed test_data/journals/invalid_journal_recurrence_id_value_type.ical
	testJournalRecurrenceIDValueTypeInput string
)

func TestValidDateRelationships(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testDateRelationshipsInput))
	require.NoError(t, err)
}

func TestInvalidDateRelationships(t *testing.T) {
	testCases := []struct {
		name        string
		input       string
		expectedErr error
	}{
		{"VEVENT DTEND before DTSTART, UTC", testEventDTEndBeforeDTStartUTCInput, icalerr.ErrEndBeforeStart},
		{"VEVENT DTEND before DTSTART, floating", testEventDTEndBeforeDTStartFloatingInput, icalerr.ErrEndBeforeStart},
		{"VEVENT DTEND before DTSTART, DATE", testEventDTEndBeforeDTStartDateInput, icalerr.ErrEndBeforeStart},
		{"VEVENT DTEND before DTSTART, same TZID", testEventDTEndBeforeDTStartTZIDInput, icalerr.ErrEndBeforeStart},
		{"VEVENT floating DTEND, UTC DTSTART", testEventDTEndFloatingDTStartUTCInput, icalerr.ErrMismatchedFloatingTime},
		{"VEVENT floating DTSTART, UTC DTEND", testEventDTStartFloatingDTEndUTCInput, icalerr.ErrMismatchedFloatingTime},
		{"VFREEBUSY DTEND before DTSTART", testFreeBusyDTEndBeforeDTStartInput, icalerr.ErrEndBeforeStart},
		{"VTODO DUE before DTSTART", testTodoDueBeforeDTStartInput, icalerr.ErrEndBeforeStart},
		{"VTODO floating DUE, UTC DTSTART", testTodoDueFloatingDTStartUTCInput, icalerr.ErrMismatchedFloatingTime},
		{"VEVENT RECURRENCE-ID value type", testEventRecurrenceIDValueTypeInput, icalerr.ErrMismatchedRecurrenceIDType},
		{"VTODO RECURRENCE-ID value type", testTodoRecurrenceIDValueTypeInput, icalerr.ErrMismatchedRecurrenceIDType},
		{"VJOURNAL RECURRENCE-ID value type", testJournalRecurrenceIDValueTypeInput, icalerr.ErrMismatchedRecurrenceIDType},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			calendar, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.ErrorIs(t, err, tc.expectedErr)
			assert.Nil(t, calendar)
		})
	}
}

func TestReadLenientRecurrenceIDValueType(t *testing.T) {
	calendars, problems, err := ical.ReadLenient(strings.NewReader(testEventRecurrenceIDValueTypeInput))
	require.NoError(t, err)
	require.Len(t, calendars, 1)
	assert.Len(t, calendars[0].Events, 2)
	assertProblems(t, []expectedProblem{
		{4, "VEVENT", "", icalerr.ErrMismatchedRecurrenceIDType},
	}, problems)
}
