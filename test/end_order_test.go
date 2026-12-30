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
	//go:embed test_data/events/invalid_event_dtend_before_dtstart_skipped_hour.ical
	testEventDTEndBeforeDTStartSkippedHourInput string
	//go:embed test_data/todos/invalid_todo_due_before_dtstart_skipped_hour.ical
	testTodoDueBeforeDTStartSkippedHourInput string

	//go:embed test_data/calendar/valid_end_order_clock_change.ical
	testValidEndOrderClockChangeInput string
	//go:embed test_data/calendar/invalid_end_order_clock_change.ical
	testInvalidEndOrderClockChangeInput string
	//go:embed test_data/calendar/invalid_end_order_zone_forms.ical
	testInvalidEndOrderZoneFormsInput string
	//go:embed test_data/calendar/valid_end_order_unclear_zone.ical
	testValidEndOrderUnclearZoneInput string
	//go:embed test_data/calendar/invalid_end_order_unclear_zone.ical
	testInvalidEndOrderUnclearZoneInput string
	//go:embed test_data/calendar/invalid_end_order_no_vtimezone.ical
	testInvalidEndOrderNoVTimezoneInput string
)

// Clocks in New York skipped from 02:00 to 03:00 on 2007-03-11, so 02:30 means
// 03:30 (RFC 5545 3.3.5). They repeated 01:00 to 02:00 on 2007-11-04, where a
// repeated time means its first occurrence, so clock order is instant order.
func TestValidEndOrderAcrossClockChange(t *testing.T) {
	for name, input := range map[string]string{
		"clock change": testValidEndOrderClockChangeInput,
		"unclear zone": testValidEndOrderUnclearZoneInput,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(input))
			require.NoError(t, err)

			_, problems, err := ical.ReadLenient(strings.NewReader(input))
			require.NoError(t, err)
			assertProblems(t, nil, problems)
		})
	}
}

func TestInvalidEndOrderAcrossClockChange(t *testing.T) {
	for name, input := range map[string]string{
		"VEVENT":                   testEventDTEndBeforeDTStartSkippedHourInput,
		"VTODO":                    testTodoDueBeforeDTStartSkippedHourInput,
		"VTIMEZONE after":          testInvalidEndOrderClockChangeInput,
		"ways to write the change": testInvalidEndOrderZoneFormsInput,
		"unclear zone":             testInvalidEndOrderUnclearZoneInput,
	} {
		t.Run(name, func(t *testing.T) {
			calendar, err := ical.ReadSingle(strings.NewReader(input))
			require.ErrorIs(t, err, icalerr.ErrEndBeforeStart)
			assert.Nil(t, calendar)

			// Every event and to-do in these fixtures is out of order.
			var expected []expectedProblem
			for i, line := range strings.Split(input, "\n") {
				if component, ok := strings.CutPrefix(line, "BEGIN:"); ok && (component == "VEVENT" || component == "VTODO") {
					expected = append(expected, expectedProblem{i + 1, component, "", icalerr.ErrEndBeforeStart})
				}
			}
			_, problems, err := ical.ReadLenient(strings.NewReader(input))
			require.NoError(t, err)
			assertProblems(t, expected, problems)
		})
	}
}

// Without a VTIMEZONE there are no rules to go by, so the clock decides.
func TestEndOrderWithoutVTimezone(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testInvalidEndOrderNoVTimezoneInput))
	require.ErrorIs(t, err, icalerr.ErrUnknownTZID)

	_, problems, err := ical.ReadLenient(strings.NewReader(testInvalidEndOrderNoVTimezoneInput))
	require.NoError(t, err)
	assertProblems(t, []expectedProblem{
		{4, "VEVENT", "", icalerr.ErrUnknownTZID},
		{10, "VEVENT", "", icalerr.ErrUnknownTZID},
		{10, "VEVENT", "", icalerr.ErrEndBeforeStart},
	}, problems)
}
