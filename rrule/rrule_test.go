package rrule

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRRule(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		want        *RRule
		expectError error
	}{
		{
			name:  "Valid daily rule with interval set",
			input: "FREQ=DAILY;INTERVAL=2;COUNT=10",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  2,
				Count:     new(10),
				Until:     nil,
			},
			expectError: nil,
		},
		{
			name:        "Invalid rule: unknown tag",
			input:       "FREQ=DAILY;INVALID=1",
			want:        nil,
			expectError: errInvalidRRuleString,
		},
		{
			name:        "Invalid rule: duplicate FREQ",
			input:       "FREQ=DAILY;FREQ=WEEKLY",
			want:        nil,
			expectError: errDuplicateRRulePart,
		},
		{
			name:        "Invalid rule: duplicate INTERVAL",
			input:       "FREQ=DAILY;INTERVAL=1;INTERVAL=2",
			want:        nil,
			expectError: errDuplicateRRulePart,
		},
		{
			name:        "Invalid rule: duplicate BYDAY",
			input:       "FREQ=WEEKLY;BYDAY=MO;BYDAY=TU",
			want:        nil,
			expectError: errDuplicateRRulePart,
		},
		{
			name:        "Invalid frequency",
			input:       "FREQ=DALLY;INTERVAL=2;COUNT=10",
			want:        nil,
			expectError: fmt.Errorf("%w: %s", errInvalidFrequency, "DALLY"),
		},
		{
			name:  "Valid daily rule with interval not set",
			input: "FREQ=DAILY;COUNT=10",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				Count:     new(10),
				Until:     nil,
			},
			expectError: nil,
		},
		{
			name:        "Invalid rule: missing frequency",
			input:       "INTERVAL=1;COUNT=10",
			want:        nil,
			expectError: errFrequencyRequired,
		},
		{
			name:        "Invalid rule: count and until cannot both be set",
			input:       "FREQ=DAILY;COUNT=10;UNTIL=19730429T070000Z",
			want:        nil,
			expectError: errCountAndUntilBothSet,
		},
		{
			name:        "Invalid rule: interval must be a positive integer",
			input:       "FREQ=DAILY;INTERVAL=0;COUNT=10",
			want:        nil,
			expectError: errInvalidInterval,
		},
		{
			name:        "Invalid rule: count must not be zero",
			input:       "FREQ=DAILY;COUNT=0",
			want:        nil,
			expectError: errInvalidCount,
		},
		{
			name:        "Invalid rule: count must not have a sign",
			input:       "FREQ=DAILY;COUNT=-5",
			want:        nil,
			expectError: strconv.ErrSyntax,
		},
		{
			name:        "Invalid rule: count must not have a plus sign",
			input:       "FREQ=DAILY;COUNT=+5",
			want:        nil,
			expectError: strconv.ErrSyntax,
		},
		{
			name:        "Invalid rule: interval must not have a plus sign",
			input:       "FREQ=DAILY;INTERVAL=+2",
			want:        nil,
			expectError: strconv.ErrSyntax,
		},
		{
			name:  "Rule parts are case-insensitive and stored uppercase",
			input: "freq=Weekly;byday=mo,Tu;wkst=su",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  1,
				ByDay: []ByDay{
					{Weekday: WeekdayMonday},
					{Weekday: WeekdayTuesday},
				},
				WKST: WeekdaySunday,
			},
			expectError: nil,
		},
		{
			name:        "Invalid rule: malformed rrule string",
			input:       "FREQ=DAILY;INVALID",
			want:        nil,
			expectError: errInvalidRRuleString,
		},
		{
			name:  "Monthly on the third-to-the-last day of the month, forever",
			input: "FREQ=MONTHLY;BYMONTHDAY=-3",
			want: &RRule{
				Frequency:  FrequencyMonthly,
				Interval:   1,
				ByMonthDay: []int{-3},
			},
			expectError: nil,
		},
		{
			name:  "Monthly on the first and last day of the month for 10 occurrences",
			input: "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=1,-1",
			want: &RRule{
				Frequency:  FrequencyMonthly,
				Interval:   1,
				Count:      new(10),
				ByMonthDay: []int{1, -1},
			},
			expectError: nil,
		},
		{
			name:  "Every Tuesday, every other month",
			input: "FREQ=MONTHLY;INTERVAL=2;BYDAY=TU",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  2,
				ByDay:     []ByDay{{Weekday: WeekdayTuesday}},
			},
			expectError: nil,
		},
		{
			name:  "Every third year on the 1st, 100th, and 200th day for 10 occurrences:",
			input: "FREQ=YEARLY;INTERVAL=3;COUNT=10;BYYEARDAY=1,100,200",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  3,
				Count:     new(10),
				ByYearDay: []int{1, 100, 200},
			},
			expectError: nil,
		},
		{
			name:  "Every 20th Monday of the year, forever",
			input: "FREQ=YEARLY;BYDAY=20MO",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByDay:     []ByDay{{Weekday: WeekdayMonday, Ordinal: 20}},
			},
			expectError: nil,
		},
		{
			name:  "Week Number set to second to last week of the year",
			input: "FREQ=YEARLY;BYWEEKNO=-2",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByWeekNo:  []int{-2},
			},
			expectError: nil,
		},
		{
			name:  "Week Number with explicit positive sign",
			input: "FREQ=YEARLY;BYWEEKNO=+1",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByWeekNo:  []int{1},
			},
			expectError: nil,
		},
		{
			name:  "Multiple week numbers are parsed",
			input: "FREQ=YEARLY;BYWEEKNO=1,-2",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByWeekNo:  []int{1, -2},
			},
			expectError: nil,
		},
		{
			name:        "ERROR: Week Number set to 0",
			input:       "FREQ=YEARLY;BYWEEKNO=0",
			want:        nil,
			expectError: errInvalidWeekno,
		},
		{
			name:  "Week Number set to -53 (min allowed) of the year",
			input: "FREQ=YEARLY;BYWEEKNO=-53",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByWeekNo:  []int{-53},
			},
			expectError: nil,
		},
		{
			name:  "Week Number set to 53 (max allowed) of the year",
			input: "FREQ=YEARLY;BYWEEKNO=53",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByWeekNo:  []int{53},
			},
			expectError: nil,
		},
		{
			name:        "ERROR: Week Number < -53",
			input:       "FREQ=YEARLY;BYWEEKNO=-54",
			want:        nil,
			expectError: errInvalidWeekno,
		},
		{
			name:        "ERROR: Week Number > 53",
			input:       "FREQ=YEARLY;BYWEEKNO=54",
			want:        nil,
			expectError: errInvalidWeekno,
		},
		{
			name:        "ERROR: Week Number overflows int8 before range check",
			input:       "FREQ=YEARLY;BYWEEKNO=130",
			want:        nil,
			expectError: errInvalidWeekno,
		},
		{
			name:        "ERROR: Week Number is not a valid number",
			input:       "FREQ=YEARLY;BYWEEKNO=abc",
			want:        nil,
			expectError: strconv.ErrSyntax, // TODO: implement error wrapping
		},
		// DAILY examples from RFC 5545
		{
			name:  "Daily for 10 occurrences",
			input: "FREQ=DAILY;COUNT=10",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				Count:     new(10),
			},
			expectError: nil,
		},
		{
			name:  "Daily until December 24, 1997",
			input: "FREQ=DAILY;UNTIL=19971224T000000Z",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				Until:     &Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: UntilFormUTC},
			},
			expectError: nil,
		},
		{
			name:  "Every other day - forever",
			input: "FREQ=DAILY;INTERVAL=2",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  2,
			},
			expectError: nil,
		},
		{
			name:  "Every 10 days, 5 occurrences",
			input: "FREQ=DAILY;INTERVAL=10;COUNT=5",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  10,
				Count:     new(5),
			},
			expectError: nil,
		},
		{
			name:        "Error: Week Number Set for non-yearly frequency",
			input:       "FREQ=WEEKLY;BYWEEKNO=1",
			want:        nil,
			expectError: errByWeekNoWithInvalidFrequency,
		},
		{
			name:        "Error: Week Number set for sub-daily frequency",
			input:       "FREQ=HOURLY;BYWEEKNO=20",
			want:        nil,
			expectError: errByWeekNoWithInvalidFrequency,
		},
		{
			name:        "Error: BYHOUR set to negative number",
			input:       "FREQ=DAILY;BYHOUR=-1",
			want:        nil,
			expectError: strconv.ErrSyntax,
		},
		{
			name:        "Error: ByHour set to number greater than 23",
			input:       "FREQ=DAILY;BYHOUR=24",
			want:        nil,
			expectError: errInvalidByHour,
		},
		{
			name:        "Error: BYMINUTE set to negative number",
			input:       "FREQ=DAILY;BYMINUTE=-1",
			want:        nil,
			expectError: strconv.ErrSyntax,
		},
		{
			name:        "Error: ByMinute set to number greater than 59",
			input:       "FREQ=DAILY;BYMINUTE=60",
			want:        nil,
			expectError: errInvalidByMinute,
		},
		{
			name:  "BYSECOND leap second 60 accepted",
			input: "FREQ=DAILY;BYSECOND=60",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				BySecond:  []int{60},
			},
		},
		{
			name:        "Error: BySecond set to number greater than 60",
			input:       "FREQ=DAILY;BYSECOND=61",
			want:        nil,
			expectError: errInvalidBySecond,
		},
		{
			name:        "Error: BySecond set to negative number",
			input:       "FREQ=DAILY;BYSECOND=-1",
			want:        nil,
			expectError: strconv.ErrSyntax,
		},
		{
			name:  "DATE form UNTIL",
			input: "FREQ=DAILY;UNTIL=19971224",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				Until:     &Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: UntilFormDate},
			},
		},
		{
			name:  "BYDAY with explicit +1 ordinal",
			input: "FREQ=MONTHLY;BYDAY=+1MO",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				ByDay:     []ByDay{{Weekday: WeekdayMonday, Ordinal: 1}},
			},
		},
		{
			name:        "Error: BYMONTH out of range (0)",
			input:       "FREQ=MONTHLY;BYMONTH=0",
			want:        nil,
			expectError: errInvalidByMonth,
		},
		{
			name:        "Error: BYMONTH out of range (13)",
			input:       "FREQ=MONTHLY;BYMONTH=13",
			want:        nil,
			expectError: errInvalidByMonth,
		},
		{
			name:        "Error: BYMONTHDAY out of range (0)",
			input:       "FREQ=MONTHLY;BYMONTHDAY=0",
			want:        nil,
			expectError: errInvalidByMonthDay,
		},
		{
			name:        "Error: BYMONTHDAY out of range (32)",
			input:       "FREQ=MONTHLY;BYMONTHDAY=32",
			want:        nil,
			expectError: errInvalidByMonthDay,
		},
		{
			name:        "Error: BYMONTHDAY out of range (-32)",
			input:       "FREQ=MONTHLY;BYMONTHDAY=-32",
			want:        nil,
			expectError: errInvalidByMonthDay,
		},
		{
			name:        "Error: BYYEARDAY out of range (0)",
			input:       "FREQ=YEARLY;BYYEARDAY=0",
			want:        nil,
			expectError: errInvalidByYearDay,
		},
		{
			name:        "Error: BYYEARDAY out of range (367)",
			input:       "FREQ=YEARLY;BYYEARDAY=367",
			want:        nil,
			expectError: errInvalidByYearDay,
		},
		{
			name:        "Error: BYYEARDAY out of range (-367)",
			input:       "FREQ=YEARLY;BYYEARDAY=-367",
			want:        nil,
			expectError: errInvalidByYearDay,
		},
		{
			name:  "Success: every 15th and 35th second",
			input: "FREQ=DAILY;BYSECOND=15,35",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				BySecond:  []int{15, 35},
			},
			expectError: nil,
		},
		// Examples from RFC 5545
		{
			name:  "Weekly for 10 occurrences",
			input: "FREQ=WEEKLY;COUNT=10",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  1,
				Count:     new(10),
			},
			expectError: nil,
		},
		{
			name:  "Weekly until December 24, 1997",
			input: "FREQ=WEEKLY;UNTIL=19971224T000000Z",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  1,
				Until:     &Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: UntilFormUTC},
			},
			expectError: nil,
		},
		{
			name:  "Every other week - forever",
			input: "FREQ=WEEKLY;INTERVAL=2",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
			},
			expectError: nil,
		},
		{
			name:  "Weekly on Tuesday and Thursday for five weeks",
			input: "FREQ=WEEKLY;COUNT=10;BYDAY=TU,TH",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  1,
				Count:     new(10),
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayThursday},
				},
			},
			expectError: nil,
		},
		{
			name:  "Every other week on Monday, Wednesday, and Friday until December 24, 1997",
			input: "FREQ=WEEKLY;INTERVAL=2;UNTIL=19971224T000000Z;BYDAY=MO,WE,FR",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				Until:     &Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: UntilFormUTC},
				ByDay: []ByDay{
					{Weekday: WeekdayMonday},
					{Weekday: WeekdayWednesday},
					{Weekday: WeekdayFriday},
				},
			},
			expectError: nil,
		},
		{
			name:  "Every other week on Tuesday and Thursday, for 8 occurrences",
			input: "FREQ=WEEKLY;INTERVAL=2;COUNT=8;BYDAY=TU,TH",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				Count:     new(8),
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayThursday},
				},
			},
			expectError: nil,
		},
		// MONTHLY examples from RFC 5545
		{
			name:  "Monthly on the first Friday for 10 occurrences",
			input: "FREQ=MONTHLY;COUNT=10;BYDAY=1FR",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				Count:     new(10),
				ByDay:     []ByDay{{Weekday: WeekdayFriday, Ordinal: 1}},
			},
			expectError: nil,
		},
		{
			name:  "Monthly on the first Friday until December 24, 1997",
			input: "FREQ=MONTHLY;UNTIL=19971224T000000Z;BYDAY=1FR",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				Until:     &Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: UntilFormUTC},
				ByDay:     []ByDay{{Weekday: WeekdayFriday, Ordinal: 1}},
			},
			expectError: nil,
		},
		{
			name:  "Every other month on the first and last Sunday of the month for 10 occurrences",
			input: "FREQ=MONTHLY;INTERVAL=2;COUNT=10;BYDAY=1SU,-1SU",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  2,
				Count:     new(10),
				ByDay: []ByDay{
					{Weekday: WeekdaySunday, Ordinal: 1},
					{Weekday: WeekdaySunday, Ordinal: -1},
				},
			},
			expectError: nil,
		},
		{
			name:  "Monthly on the second-to-last Monday of the month for 6 months",
			input: "FREQ=MONTHLY;COUNT=6;BYDAY=-2MO",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				Count:     new(6),
				ByDay:     []ByDay{{Weekday: WeekdayMonday, Ordinal: -2}},
			},
			expectError: nil,
		},
		{
			name:  "Monthly on the 2nd and 15th of the month for 10 occurrences",
			input: "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=2,15",
			want: &RRule{
				Frequency:  FrequencyMonthly,
				Interval:   1,
				Count:      new(10),
				ByMonthDay: []int{2, 15},
			},
			expectError: nil,
		},
		{
			name:  "Every 18 months on the 10th thru 15th of the month for 10 occurrences",
			input: "FREQ=MONTHLY;INTERVAL=18;COUNT=10;BYMONTHDAY=10,11,12,13,14,15",
			want: &RRule{
				Frequency:  FrequencyMonthly,
				Interval:   18,
				Count:      new(10),
				ByMonthDay: []int{10, 11, 12, 13, 14, 15},
			},
			expectError: nil,
		},
		// YEARLY examples from RFC 5545
		{
			name:  "Yearly in June and July for 10 occurrences",
			input: "FREQ=YEARLY;COUNT=10;BYMONTH=6,7",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				Count:     new(10),
				ByMonth:   []int{6, 7},
			},
			expectError: nil,
		},
		{
			name:  "Every other year on January, February, and March for 10 occurrences",
			input: "FREQ=YEARLY;INTERVAL=2;COUNT=10;BYMONTH=1,2,3",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  2,
				Count:     new(10),
				ByMonth:   []int{1, 2, 3},
			},
			expectError: nil,
		},
		{
			name:  "Every Thursday in March, forever",
			input: "FREQ=YEARLY;BYMONTH=3;BYDAY=TH",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByMonth:   []int{3},
				ByDay:     []ByDay{{Weekday: WeekdayThursday}},
			},
			expectError: nil,
		},
		{
			name:  "Every Thursday, but only during June, July, and August, forever",
			input: "FREQ=YEARLY;BYDAY=TH;BYMONTH=6,7,8",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByMonth:   []int{6, 7, 8},
				ByDay:     []ByDay{{Weekday: WeekdayThursday}},
			},
			expectError: nil,
		},
		{
			name:  "Every Friday the 13th, forever",
			input: "FREQ=MONTHLY;BYDAY=FR;BYMONTHDAY=13",
			want: &RRule{
				Frequency:  FrequencyMonthly,
				Interval:   1,
				ByDay:      []ByDay{{Weekday: WeekdayFriday}},
				ByMonthDay: []int{13},
			},
			expectError: nil,
		},
		// HOURLY and MINUTELY examples from RFC 5545
		{
			name:  "Every 3 hours from 9:00 AM to 5:00 PM on a specific day",
			input: "FREQ=HOURLY;INTERVAL=3;UNTIL=19970902T170000Z",
			want: &RRule{
				Frequency: FrequencyHourly,
				Interval:  3,
				Until:     &Until{Time: time.Date(1997, 9, 2, 17, 0, 0, 0, time.UTC), Form: UntilFormUTC},
			},
			expectError: nil,
		},
		{
			name:  "Every 15 minutes for 6 occurrences",
			input: "FREQ=MINUTELY;INTERVAL=15;COUNT=6",
			want: &RRule{
				Frequency: FrequencyMinutely,
				Interval:  15,
				Count:     new(6),
			},
			expectError: nil,
		},
		{
			name:  "Every hour and a half for 4 occurrences",
			input: "FREQ=MINUTELY;INTERVAL=90;COUNT=4",
			want: &RRule{
				Frequency: FrequencyMinutely,
				Interval:  90,
				Count:     new(4),
			},
			expectError: nil,
		},
		{
			name:  "Every other week - forever with Sunday as week start",
			input: "FREQ=WEEKLY;INTERVAL=2;WKST=SU",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				WKST:      WeekdaySunday,
			},
			expectError: nil,
		},
		{
			name:  "Weekly on Tuesday and Thursday for five weeks with Sunday as week start",
			input: "FREQ=WEEKLY;UNTIL=19971007T000000Z;WKST=SU;BYDAY=TU,TH",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  1,
				Until:     &Until{Time: time.Date(1997, 10, 7, 0, 0, 0, 0, time.UTC), Form: UntilFormUTC},
				WKST:      WeekdaySunday,
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayThursday},
				},
			},
			expectError: nil,
		},
		{
			name:  "Every other week on Monday, Wednesday, and Friday until December 24, 1997 with Sunday as week start",
			input: "FREQ=WEEKLY;INTERVAL=2;UNTIL=19971224T000000Z;WKST=SU;BYDAY=MO,WE,FR",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				Until:     &Until{Time: time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC), Form: UntilFormUTC},
				WKST:      WeekdaySunday,
				ByDay: []ByDay{
					{Weekday: WeekdayMonday},
					{Weekday: WeekdayWednesday},
					{Weekday: WeekdayFriday},
				},
			},
			expectError: nil,
		},
		{
			name:  "Every other week on Tuesday and Thursday, for 8 occurrences with Sunday as week start",
			input: "FREQ=WEEKLY;INTERVAL=2;COUNT=8;WKST=SU;BYDAY=TU,TH",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				Count:     new(8),
				WKST:      WeekdaySunday,
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayThursday},
				},
			},
			expectError: nil,
		},

		{
			name:  "Monday of week number 20 (where the default start of the week is Monday), forever",
			input: "FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO",
			want: &RRule{
				Frequency: FrequencyYearly,
				Interval:  1,
				ByWeekNo:  []int{20},
				ByDay:     []ByDay{{Weekday: WeekdayMonday}},
			},
			expectError: nil,
		},
		{
			name:  "Daily with BYMONTHDAY is allowed",
			input: "FREQ=DAILY;BYMONTHDAY=1,15",
			want: &RRule{
				Frequency:  FrequencyDaily,
				Interval:   1,
				ByMonthDay: []int{1, 15},
			},
			expectError: nil,
		},
		{
			name:        "Error: ordinal BYDAY with YEARLY and BYWEEKNO",
			input:       "FREQ=YEARLY;BYWEEKNO=20;BYDAY=1MO",
			expectError: errNumericByDayInvalidFrequency,
		},
		{
			name:        "Error: Daily with BYYEARDAY",
			input:       "FREQ=DAILY;BYYEARDAY=1",
			expectError: errInvalidByPartForFrequency,
		},
		{
			name:        "Error: BYSETPOS without another BYxxx part",
			input:       "FREQ=MONTHLY;BYSETPOS=1",
			expectError: errBySetPosWithoutByPart,
		},
		{
			name:        "Error: BYSETPOS with COUNT but no BYxxx part",
			input:       "FREQ=MONTHLY;COUNT=3;BYSETPOS=1",
			expectError: errBySetPosWithoutByPart,
		},

		{
			name:  "The third instance into the month of one of Tuesday, Wednesday, or Thursday, for the next 3 months",
			input: "FREQ=MONTHLY;COUNT=3;BYDAY=TU,WE,TH;BYSETPOS=3",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				Count:     new(3),
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayWednesday},
					{Weekday: WeekdayThursday},
				},
				BySetPos: []int{3},
			},
			expectError: nil,
		},
		{
			name:  "Set position with explicit positive sign",
			input: "FREQ=MONTHLY;BYDAY=TU,WE,TH;BYSETPOS=+366",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayWednesday},
					{Weekday: WeekdayThursday},
				},
				BySetPos: []int{366},
			},
			expectError: nil,
		},
		{
			name:  "Multiple set positions are parsed",
			input: "FREQ=MONTHLY;BYDAY=TU,WE,TH;BYSETPOS=1,-1",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayWednesday},
					{Weekday: WeekdayThursday},
				},
				BySetPos: []int{1, -1},
			},
			expectError: nil,
		},
		{
			name:  "The second-to-last weekday of the month",
			input: "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-2",
			want: &RRule{
				Frequency: FrequencyMonthly,
				Interval:  1,
				ByDay: []ByDay{
					{Weekday: WeekdayMonday},
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdayWednesday},
					{Weekday: WeekdayThursday},
					{Weekday: WeekdayFriday},
				},
				BySetPos: []int{-2},
			},
			expectError: nil,
		},

		{
			name:  "Every 4 years, the first Tuesday after a Monday in November, forever (U.S. Presidential Election day)",
			input: "FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8",
			want: &RRule{
				Frequency:  FrequencyYearly,
				Interval:   4,
				ByMonth:    []int{11},
				ByDay:      []ByDay{{Weekday: WeekdayTuesday}},
				ByMonthDay: []int{2, 3, 4, 5, 6, 7, 8},
			},
			expectError: nil,
		},
		{
			name:  "The first Saturday that follows the first Sunday of the month, forever",
			input: "FREQ=MONTHLY;BYDAY=SA;BYMONTHDAY=7,8,9,10,11,12,13",
			want: &RRule{
				Frequency:  FrequencyMonthly,
				Interval:   1,
				ByDay:      []ByDay{{Weekday: WeekdaySaturday}},
				ByMonthDay: []int{7, 8, 9, 10, 11, 12, 13},
			},
			expectError: nil,
		},

		{
			name:  "Every 20 minutes from 9:00 AM to 4:40 PM every day",
			input: "FREQ=DAILY;BYHOUR=9,10,11,12,13,14,15,16;BYMINUTE=0,20,40",
			want: &RRule{
				Frequency: FrequencyDaily,
				Interval:  1,
				ByHour:    []int{9, 10, 11, 12, 13, 14, 15, 16},
				ByMinute:  []int{0, 20, 40},
			},
			expectError: nil,
		},
		{
			name:  "Every 20 minutes from 9:00 AM to 4:40 PM every day (alternative with MINUTELY)",
			input: "FREQ=MINUTELY;INTERVAL=20;BYHOUR=9,10,11,12,13,14,15,16",
			want: &RRule{
				Frequency: FrequencyMinutely,
				Interval:  20,
				ByHour:    []int{9, 10, 11, 12, 13, 14, 15, 16},
			},
			expectError: nil,
		},

		{
			name:  "An example where the days generated makes a difference because of WKST (Monday start)",
			input: "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=MO",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				Count:     new(4),
				WKST:      WeekdayMonday,
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdaySunday},
				},
			},
			expectError: nil,
		},
		{
			name:  "An example where the days generated makes a difference because of WKST (Sunday start)",
			input: "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU",
			want: &RRule{
				Frequency: FrequencyWeekly,
				Interval:  2,
				Count:     new(4),
				WKST:      WeekdaySunday,
				ByDay: []ByDay{
					{Weekday: WeekdayTuesday},
					{Weekday: WeekdaySunday},
				},
			},
			expectError: nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rule, err := ParseRRule(test.input)
			if test.expectError != nil {
				require.Error(t, err)
				require.ErrorContains(t, err, test.expectError.Error())
				assert.Nil(t, rule)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, rule)
		})
	}
}

func TestParseByDay(t *testing.T) {
	tests := []struct {
		name            string
		input           string
		expectedInt     int
		expectedWeekDay Weekday
		expectError     error
	}{
		{
			name:            "String with interval and weekday",
			input:           "20MO",
			expectedInt:     20,
			expectedWeekDay: WeekdayMonday,
			expectError:     nil,
		},
		{
			name:            "String with just weekday",
			input:           "MO",
			expectedInt:     0,
			expectedWeekDay: WeekdayMonday,
			expectError:     nil,
		},
		{
			name:            "String with interval and Tuesday",
			input:           "5TU",
			expectedInt:     5,
			expectedWeekDay: WeekdayTuesday,
			expectError:     nil,
		},
		{
			name:            "String with just Tuesday",
			input:           "TU",
			expectedInt:     0,
			expectedWeekDay: WeekdayTuesday,
			expectError:     nil,
		},
		{
			name:            "String with interval and Wednesday",
			input:           "3WE",
			expectedInt:     3,
			expectedWeekDay: WeekdayWednesday,
			expectError:     nil,
		},
		{
			name:            "String with just Wednesday",
			input:           "WE",
			expectedInt:     0,
			expectedWeekDay: WeekdayWednesday,
			expectError:     nil,
		},
		{
			name:            "String with interval and Thursday",
			input:           "7TH",
			expectedInt:     7,
			expectedWeekDay: WeekdayThursday,
			expectError:     nil,
		},
		{
			name:            "String with just Thursday",
			input:           "TH",
			expectedInt:     0,
			expectedWeekDay: WeekdayThursday,
			expectError:     nil,
		},
		{
			name:            "String with interval and Friday",
			input:           "2FR",
			expectedInt:     2,
			expectedWeekDay: WeekdayFriday,
			expectError:     nil,
		},
		{
			name:            "String with just Friday",
			input:           "FR",
			expectedInt:     0,
			expectedWeekDay: WeekdayFriday,
			expectError:     nil,
		},
		{
			name:            "String with interval and Saturday",
			input:           "4SA",
			expectedInt:     4,
			expectedWeekDay: WeekdaySaturday,
			expectError:     nil,
		},
		{
			name:            "String with just Saturday",
			input:           "SA",
			expectedInt:     0,
			expectedWeekDay: WeekdaySaturday,
			expectError:     nil,
		},
		{
			name:            "String with interval and Sunday",
			input:           "6SU",
			expectedInt:     6,
			expectedWeekDay: WeekdaySunday,
			expectError:     nil,
		},
		{
			name:            "String with just Sunday",
			input:           "SU",
			expectedInt:     0,
			expectedWeekDay: WeekdaySunday,
			expectError:     nil,
		},
		{
			name:        "Invalid string returns error",
			input:       "INVALID",
			expectedInt: 0,
			expectError: errInvalidByDayString,
		},
		{
			name:        "Empty string returns error",
			input:       "",
			expectedInt: 0,
			expectError: errInvalidByDayString,
		},
		{
			name:            "String with invalid weekday returns error",
			input:           "5XX",
			expectedInt:     0,
			expectedWeekDay: "",
			expectError:     errInvalidByDayString,
		},
		{
			name:            "String with negative interval and weekday",
			input:           "-1SU",
			expectedInt:     -1,
			expectedWeekDay: WeekdaySunday,
			expectError:     nil,
		},
		{
			name:            "String with negative interval and Monday",
			input:           "-2MO",
			expectedInt:     -2,
			expectedWeekDay: WeekdayMonday,
			expectError:     nil,
		},
		{
			name:            "String with negative interval and Friday",
			input:           "-3FR",
			expectedInt:     -3,
			expectedWeekDay: WeekdayFriday,
			expectError:     nil,
		},
		{
			name:        "Zero ordinal rejected",
			input:       "0MO",
			expectError: errInvalidByDayString,
		},
		{
			name:        "Negative zero ordinal rejected",
			input:       "-0MO",
			expectError: errInvalidByDayString,
		},
		{
			name:        "Ordinal magnitude greater than 53 rejected",
			input:       "54MO",
			expectError: errInvalidByDayString,
		},
		{
			name:        "Negative ordinal magnitude greater than 53 rejected",
			input:       "-54MO",
			expectError: errInvalidByDayString,
		},
		{
			name:        "Double-signed ordinal rejected",
			input:       "+-1MO",
			expectError: errInvalidByDayString,
		},
		{
			name:        "Overlong positive ordinal rejected",
			input:       "001MO",
			expectError: errInvalidByDayString,
		},
		{
			name:        "Overlong negative ordinal rejected",
			input:       "-001MO",
			expectError: errInvalidByDayString,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ordinal, weekday, err := parseByDay(test.input)
			if test.expectError != nil {
				require.ErrorIs(t, err, test.expectError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.expectedInt, ordinal)
			assert.Equal(t, test.expectedWeekDay, weekday)
		})
	}
}

func TestParseRRuleAllocations(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		maxAllocs float64
		wantErr   bool
	}{
		{"count", "FREQ=DAILY;INTERVAL=1;COUNT=10", 1, false},
		{"until", "FREQ=DAILY;INTERVAL=1;UNTIL=20250928T183000Z", 1, false},
		{"byday", "FREQ=YEARLY;BYDAY=20MO", 2, false},
		{"lowercase byday and wkst", "freq=weekly;byday=mo,tu;wkst=su", 2, false},
		{"invalid missing freq", "INTERVAL=1;COUNT=10", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allocs := testing.AllocsPerRun(100, func() {
				_, err := ParseRRule(tc.input)
				if tc.wantErr && err == nil {
					panic("expected error")
				}
				if !tc.wantErr && err != nil {
					panic(err)
				}
			})
			assert.LessOrEqual(t, allocs, tc.maxAllocs)
		})
	}
}
