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
	//go:embed test_data/duplicates/invalid_calendar_prodid_empty_twice.ical
	testDuplicateCalendarProdIDEmptyInput string
	//go:embed test_data/duplicates/invalid_event_sequence_zero_twice.ical
	testDuplicateEventSequenceZeroInput string
	//go:embed test_data/duplicates/invalid_event_priority_zero_twice.ical
	testDuplicateEventPriorityZeroInput string
	//go:embed test_data/duplicates/invalid_event_summary_empty_twice.ical
	testDuplicateEventSummaryEmptyInput string
	//go:embed test_data/duplicates/invalid_todo_percent_complete_zero_twice.ical
	testDuplicateTodoPercentCompleteZeroInput string
	//go:embed test_data/duplicates/invalid_journal_uid_empty_twice.ical
	testDuplicateJournalUIDEmptyInput string
	//go:embed test_data/duplicates/invalid_freebusy_contact_empty_twice.ical
	testDuplicateFreeBusyContactEmptyInput string
	//go:embed test_data/duplicates/invalid_alarm_description_empty_twice.ical
	testDuplicateAlarmDescriptionEmptyInput string
	//go:embed test_data/duplicates/invalid_timezone_tzid_empty_twice.ical
	testDuplicateTimezoneTZIDEmptyInput string
	//go:embed test_data/duplicates/valid_repeated_across_components.ical
	testRepeatedAcrossComponentsInput string
)

// A property that may occur only once is a duplicate even when its first
// value is the type's zero value, such as SEQUENCE:0 or an empty TEXT value.
func TestDuplicateZeroValuedProperty(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"VCALENDAR empty PRODID", testDuplicateCalendarProdIDEmptyInput},
		{"VEVENT SEQUENCE 0", testDuplicateEventSequenceZeroInput},
		{"VEVENT PRIORITY 0", testDuplicateEventPriorityZeroInput},
		{"VEVENT empty SUMMARY", testDuplicateEventSummaryEmptyInput},
		{"VTODO PERCENT-COMPLETE 0", testDuplicateTodoPercentCompleteZeroInput},
		{"VJOURNAL empty UID", testDuplicateJournalUIDEmptyInput},
		{"VFREEBUSY empty CONTACT", testDuplicateFreeBusyContactEmptyInput},
		{"VALARM empty DESCRIPTION", testDuplicateAlarmDescriptionEmptyInput},
		{"VTIMEZONE empty TZID", testDuplicateTimezoneTZIDEmptyInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ical.Read(strings.NewReader(test.input))
			require.ErrorIs(t, err, icalerr.ErrDuplicatePropertyInComponent)
		})
	}
}

// Single-occurrence tracking is per component: it resets for each component
// and alarm, survives a nested VALARM, and leaves repeatable properties alone.
func TestSingleOccurrenceIsPerComponent(t *testing.T) {
	calendars, err := ical.Read(strings.NewReader(testRepeatedAcrossComponentsInput))
	require.NoError(t, err)
	require.Len(t, calendars, 1)
	calendar := calendars[0]
	require.Len(t, calendar.Events, 2)
	assert.Len(t, calendar.Events[0].Alarms, 2)
	assert.Len(t, calendar.Events[0].Contacts, 2)
	require.Len(t, calendar.Journals, 1)
	assert.Len(t, calendar.Journals[0].Description, 2)
}
