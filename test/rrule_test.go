package test

import (
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/rrule"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/rrule/valid_lowercase.ical
	testRRuleLowercaseInput string
	//go:embed test_data/rrule/invalid_count_zero.ical
	testRRuleCountZeroInput string
	//go:embed test_data/rrule/valid_until_date.ical
	testRRuleUntilDateInput string
	//go:embed test_data/rrule/valid_until_floating.ical
	testRRuleUntilFloatingInput string
	//go:embed test_data/rrule/valid_until_utc.ical
	testRRuleUntilUTCInput string
	//go:embed test_data/rrule/valid_until_utc_with_tzid_dtstart.ical
	testRRuleUntilUTCWithTZIDInput string
	//go:embed test_data/rrule/invalid_until_date_with_utc_dtstart.ical
	testRRuleUntilDateWithUTCDTStartInput string
	//go:embed test_data/rrule/invalid_until_floating_with_utc_dtstart.ical
	testRRuleUntilFloatingWithUTCDTStartInput string
	//go:embed test_data/rrule/invalid_until_utc_with_floating_dtstart.ical
	testRRuleUntilUTCWithFloatingDTStartInput string
	//go:embed test_data/rrule/invalid_until_date_with_floating_dtstart.ical
	testRRuleUntilDateWithFloatingDTStartInput string
	//go:embed test_data/rrule/invalid_until_utc_with_date_dtstart.ical
	testRRuleUntilUTCWithDateDTStartInput string
	//go:embed test_data/rrule/invalid_until_floating_with_tzid_dtstart.ical
	testRRuleUntilFloatingWithTZIDInput string
	//go:embed test_data/rrule/invalid_until_todo.ical
	testRRuleInvalidUntilTodoInput string
	//go:embed test_data/rrule/invalid_until_journal.ical
	testRRuleInvalidUntilJournalInput string
	//go:embed test_data/rrule/invalid_until_floating_in_standard.ical
	testRRuleUntilFloatingInStandardInput string
	//go:embed test_data/rrule/invalid_until_floating_in_daylight.ical
	testRRuleUntilFloatingInDaylightInput string
)

func TestRRuleIsCaseInsensitive(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testRRuleLowercaseInput))
	require.NoError(t, err)
	want := &rrule.RRule{
		Frequency: rrule.FrequencyMonthly,
		Interval:  1,
		Until:     &rrule.Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: rrule.UntilFormUTC},
		ByDay: []rrule.ByDay{
			{Weekday: rrule.WeekdaySunday, Ordinal: -1},
			{Weekday: rrule.WeekdayMonday},
		},
		WKST: rrule.WeekdaySunday,
	}
	assert.Equal(t, want, cal.Events[0].RRule)
}

func TestRRuleRejectsCountZero(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testRRuleCountZeroInput))
	require.ErrorIs(t, err, icalerr.ErrInvalidRRule)
}

func TestRRuleUntilPreservesForm(t *testing.T) {
	testCases := []struct {
		name  string
		input string
		want  rrule.Until
	}{
		{"date", testRRuleUntilDateInput, rrule.Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: rrule.UntilFormDate}},
		{"floating", testRRuleUntilFloatingInput, rrule.Until{Time: time.Date(1997, 12, 24, 9, 0, 0, 0, time.UTC), Form: rrule.UntilFormFloating}},
		{"UTC", testRRuleUntilUTCInput, rrule.Until{Time: time.Date(1997, 12, 24, 9, 0, 0, 0, time.UTC), Form: rrule.UntilFormUTC}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cal, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.NoError(t, err)
			assert.Equal(t, &tc.want, cal.Events[0].RRule.Until)
		})
	}
}

func TestRRuleUntilUTCWithTZIDDTStart(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testRRuleUntilUTCWithTZIDInput))
	require.NoError(t, err)
}

func TestRRuleRejectsUntilNotMatchingDTStart(t *testing.T) {
	testCases := []struct {
		name  string
		input string
	}{
		{"DATE UNTIL, UTC DTSTART", testRRuleUntilDateWithUTCDTStartInput},
		{"floating UNTIL, UTC DTSTART", testRRuleUntilFloatingWithUTCDTStartInput},
		{"DATE UNTIL, floating DTSTART", testRRuleUntilDateWithFloatingDTStartInput},
		// RFC 5545 erratum 4414 removed the sentence that required any DATE-TIME
		// UNTIL to be UTC, so a floating DTSTART needs a floating UNTIL.
		{"UTC UNTIL, floating DTSTART", testRRuleUntilUTCWithFloatingDTStartInput},
		{"UTC UNTIL, DATE DTSTART", testRRuleUntilUTCWithDateDTStartInput},
		{"floating UNTIL, TZID DTSTART", testRRuleUntilFloatingWithTZIDInput},
		{"VTODO", testRRuleInvalidUntilTodoInput},
		{"VJOURNAL", testRRuleInvalidUntilJournalInput},
		{"floating UNTIL in STANDARD", testRRuleUntilFloatingInStandardInput},
		{"floating UNTIL in DAYLIGHT", testRRuleUntilFloatingInDaylightInput},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.ErrorIs(t, err, icalerr.ErrUntilDTStartMismatch)
		})
	}
}
