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
	//go:embed test_data/rrule/invalid_count_signed.ical
	testRRuleCountSignedInput string
	//go:embed test_data/rrule/invalid_interval_signed.ical
	testRRuleIntervalSignedInput string
	//go:embed test_data/rrule/invalid_bysecond_signed.ical
	testRRuleBysecondSignedInput string
	//go:embed test_data/rrule/invalid_bysecond_three_digits.ical
	testRRuleBysecondThreeDigitsInput string
	//go:embed test_data/rrule/invalid_byminute_three_digits.ical
	testRRuleByminuteThreeDigitsInput string
	//go:embed test_data/rrule/invalid_byhour_three_digits.ical
	testRRuleByhourThreeDigitsInput string
	//go:embed test_data/rrule/invalid_bymonth_three_digits.ical
	testRRuleBymonthThreeDigitsInput string
	//go:embed test_data/rrule/invalid_bymonthday_three_digits.ical
	testRRuleBymonthdayThreeDigitsInput string
	//go:embed test_data/rrule/invalid_byyearday_four_digits.ical
	testRRuleByyeardayFourDigitsInput string
	//go:embed test_data/rrule/invalid_byweekno_three_digits.ical
	testRRuleByweeknoThreeDigitsInput string
	//go:embed test_data/rrule/invalid_bysetpos_four_digits.ical
	testRRuleBysetposFourDigitsInput string
	//go:embed test_data/rrule/valid_signs_and_leading_zeros.ical
	testRRuleSignsAndLeadingZerosInput string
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

// RFC 5545 3.3.10 allows a sign only on BYDAY ordinals, BYMONTHDAY, BYYEARDAY,
// BYWEEKNO and BYSETPOS, and limits each BY* value to 2 digits (3 for BYYEARDAY
// and BYSETPOS).
func TestRRuleRejectsSignsAndDigitsOutsideGrammar(t *testing.T) {
	testCases := []struct {
		name  string
		input string
	}{
		{"COUNT=+5", testRRuleCountSignedInput},
		{"INTERVAL=+2", testRRuleIntervalSignedInput},
		{"BYSECOND=+5", testRRuleBysecondSignedInput},
		{"BYSECOND=030", testRRuleBysecondThreeDigitsInput},
		{"BYMINUTE=030", testRRuleByminuteThreeDigitsInput},
		{"BYHOUR=009", testRRuleByhourThreeDigitsInput},
		{"BYMONTH=001", testRRuleBymonthThreeDigitsInput},
		{"BYMONTHDAY=-001", testRRuleBymonthdayThreeDigitsInput},
		{"BYYEARDAY=0100", testRRuleByyeardayFourDigitsInput},
		{"BYWEEKNO=001", testRRuleByweeknoThreeDigitsInput},
		{"BYSETPOS=0001", testRRuleBysetposFourDigitsInput},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(tc.input))
			require.ErrorIs(t, err, icalerr.ErrInvalidRRule)
		})
	}
}

func TestRRuleAcceptsSignsAndLeadingZerosInGrammar(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testRRuleSignsAndLeadingZerosInput))
	require.NoError(t, err)
	require.Len(t, cal.Events, 2)
	count := 5
	assert.Equal(t, &rrule.RRule{
		Frequency:  rrule.FrequencyYearly,
		Interval:   1,
		Count:      &count,
		ByMonth:    []int{1, 12},
		ByWeekNo:   []int{1, -53},
		ByYearDay:  []int{1, -366},
		ByMonthDay: []int{1, -31},
		ByHour:     []int{9},
		ByMinute:   []int{5},
		BySecond:   []int{0},
		BySetPos:   []int{1, -1},
	}, cal.Events[0].RRule)
	assert.Equal(t, &rrule.RRule{
		Frequency: rrule.FrequencyMonthly,
		Interval:  1,
		ByDay:     []rrule.ByDay{{Weekday: rrule.WeekdayMonday, Ordinal: 1}, {Weekday: rrule.WeekdayFriday, Ordinal: -1}},
	}, cal.Events[1].RRule)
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
