// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package rrule

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/michael-gallo/simpleical/internal/icaldur"
)

// Frequency represents the RRULE FREQ property.
type Frequency string

const (
	FrequencySecondly Frequency = "SECONDLY"
	FrequencyMinutely Frequency = "MINUTELY"
	FrequencyHourly   Frequency = "HOURLY"
	FrequencyDaily    Frequency = "DAILY"
	FrequencyWeekly   Frequency = "WEEKLY"
	FrequencyMonthly  Frequency = "MONTHLY"
	FrequencyYearly   Frequency = "YEARLY"
)

// Weekday is a two-letter weekday abbreviation used by RRULE BYDAY property.
type Weekday string

const (
	WeekdayMonday    Weekday = "MO"
	WeekdayTuesday   Weekday = "TU"
	WeekdayWednesday Weekday = "WE"
	WeekdayThursday  Weekday = "TH"
	WeekdayFriday    Weekday = "FR"
	WeekdaySaturday  Weekday = "SA"
	WeekdaySunday    Weekday = "SU"
)

// ByDay represents a BYDAY property with an optional ordinal prefix.
type ByDay struct {
	// The day of the week that the event occurs on.
	Weekday Weekday
	// Ordinal is which occurrence of Weekday within the FREQ period applies (e.g. 1 = first, -1 = last).
	// It is 0 when there was no numeric prefix, meaning every occurrence.
	Ordinal int
}

// UntilForm identifies which RFC 5545 DATE / DATE-TIME form an UNTIL value uses.
type UntilForm int

const (
	// UntilFormDate is a DATE value (YYYYMMDD).
	UntilFormDate UntilForm = iota + 1
	// UntilFormFloating is a DATE-TIME without a UTC designator.
	UntilFormFloating
	// UntilFormUTC is a DATE-TIME with a trailing Z.
	UntilFormUTC
)

// Until represents an UNTIL rule part. Time holds the civil fields in time.UTC
// location whatever the form, so check Form before treating it as an instant.
type Until struct {
	Time time.Time
	Form UntilForm
}

// RRule represents an ical reccurence rule.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.10.
type RRule struct {
	// The frequency of the event.
	// This MUST be specified.
	Frequency Frequency
	// The date and time until the rule ends, inclusive.
	// Can not occur with the Count property.
	Until *Until
	// The number of occurrences of the event.
	// Can not occur with the Until property.
	// DTStart always counts as the first occurrence.
	Count *int
	// The interval between occurrences of the event.
	// eg: an interval of 2 for a daily rule means the event will happen every other day.
	// Not mandatory, but treated as 1 if not present.
	Interval int
	// BYSECOND is a comma separated list of seconds of the minute that the event occurs on.
	BySecond []int

	// ByMinute is a comma separated list of minutes of the hour that the event occurs on.
	ByMinute []int

	// ByHour is a comma separated list of hours of the day that the event occurs on.
	ByHour []int
	// The day of the week that the event occurs on.
	// This is optional and repeatable.
	ByDay []ByDay

	// ByMonthDay is the day of the month that the event occurs on.
	// eg: 10th of the month, negative numbers are allowed to indicate the last day of the month.
	// for example, -3 is the third-to-last-day of the month.
	ByMonthDay []int

	// ByYearDay is the day of the year that the event occurs on.
	// eg: 100th day of the year, negative numbers are allowed to indicate the last day of the year.
	ByYearDay []int

	// ByWeekNo is the week number that the event occurs on.
	// eg: 20th week of the year, negative numbers are allowed to indicate the last week of the year.
	ByWeekNo []int

	// The ByMonth(s) of the year that the event occurs on.
	ByMonth []int

	// BySetPos (by set position) is the position of the last BY- component to use.
	// eg: if FREQ=WEEKLY, BYDAY=TU,WE,TH and BySetPos=1, then the event will happen on the first Tuesday, Wednesday, or Thursday of the week
	BySetPos []int
	// WKST is the first day of the work week. An empty value means WKST was omitted.
	// In that case the RFC default is Monday.
	WKST Weekday
}

// ParseRRule takes an iCal reccurence rule string and parses it into a RRule struct.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.10.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.8.5.3.
func ParseRRule(rruleString string) (*RRule, error) {
	rrule := &RRule{}
	intervalSet := false
	for part := range strings.SplitSeq(rruleString, ";") {
		tag, value, found := strings.Cut(part, "=")
		if !found {
			return nil, errInvalidRRuleString
		}
		// Part names and enumerated values are case-insensitive. ToUpper does not
		// allocate when its input is already upper case.
		tag = strings.ToUpper(tag)
		switch tag {
		case "FREQ":
			if err := setOnceValue(&rrule.Frequency, Frequency(strings.ToUpper(value)), tag); err != nil {
				return nil, err
			}
			// Validate the frequency is valid
			if !isValidFrequency(rrule.Frequency) {
				return nil, fmt.Errorf("%w: %s", errInvalidFrequency, value)
			}
		case "INTERVAL":
			interval, err := parseDigits(value)
			if err != nil {
				return nil, err
			}
			if err := setOnceInterval(&rrule.Interval, &intervalSet, interval, tag); err != nil {
				return nil, err
			}
		case "COUNT":
			count, err := parseDigits(value)
			if err != nil {
				return nil, err
			}
			if err := setOncePointer(&rrule.Count, count, tag); err != nil {
				return nil, err
			}
		case "UNTIL":
			until, err := parseUntil(value)
			if err != nil {
				return nil, err
			}
			if err := setOncePointer(&rrule.Until, until, tag); err != nil {
				return nil, err
			}
		case "BYDAY":
			weekdays := strings.Split(strings.ToUpper(value), ",")
			byDay := make([]ByDay, 0, len(weekdays))
			for _, weekday := range weekdays {
				ordinal, wd, err := parseByDay(weekday)
				if err != nil {
					return nil, err
				}
				byDay = append(byDay, ByDay{Weekday: wd, Ordinal: ordinal})
			}
			if err := setOnceSlice(&rrule.ByDay, byDay, tag); err != nil {
				return nil, err
			}
		case "BYMONTH":
			byMonth, err := parseIntList(value, 1, 12, 2, unsigned, errInvalidByMonth)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.ByMonth, byMonth, tag); err != nil {
				return nil, err
			}
		case "BYMONTHDAY":
			byMonthDay, err := parseIntList(value, 1, 31, 2, signed, errInvalidByMonthDay)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.ByMonthDay, byMonthDay, tag); err != nil {
				return nil, err
			}
		case "BYYEARDAY":
			byYearDay, err := parseIntList(value, 1, 366, 3, signed, errInvalidByYearDay)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.ByYearDay, byYearDay, tag); err != nil {
				return nil, err
			}
		case "WKST":
			wkst := Weekday(strings.ToUpper(value))
			if !isValidWeekday(wkst) {
				return nil, errInvalidWeekday
			}
			if err := setOnceValue(&rrule.WKST, wkst, tag); err != nil {
				return nil, err
			}
		case "BYWEEKNO":
			weekNumbers, err := parseIntList(value, 1, 53, 2, signed, errInvalidWeekno)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.ByWeekNo, weekNumbers, tag); err != nil {
				return nil, err
			}
		case "BYSETPOS":
			bySetPos, err := parseIntList(value, 1, 366, 3, signed, errInvalidBySetPos)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.BySetPos, bySetPos, tag); err != nil {
				return nil, err
			}
		case "BYMINUTE":
			byMinute, err := parseIntList(value, 0, 59, 2, unsigned, errInvalidByMinute)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.ByMinute, byMinute, tag); err != nil {
				return nil, err
			}
		case "BYHOUR":
			byHour, err := parseIntList(value, 0, 23, 2, unsigned, errInvalidByHour)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.ByHour, byHour, tag); err != nil {
				return nil, err
			}
		case "BYSECOND":
			bySecond, err := parseIntList(value, 0, 60, 2, unsigned, errInvalidBySecond)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&rrule.BySecond, bySecond, tag); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%w: %s", errInvalidRRuleString, tag)
		}
	}
	if !intervalSet {
		rrule.Interval = 1
	}
	if err := validateRRule(rrule); err != nil {
		return nil, err
	}
	return rrule, nil
}

// setOnceValue sets a comparable RRULE part once, rejecting duplicates.
func setOnceValue[T comparable](field *T, value T, tag string) error {
	var zero T
	if *field != zero {
		return fmt.Errorf("%w: %s", errDuplicateRRulePart, tag)
	}
	*field = value
	return nil
}

// setOnceInterval sets INTERVAL once using a separate isSet flag (zero is valid).
func setOnceInterval(field *int, isSet *bool, value int, tag string) error {
	if *isSet {
		return fmt.Errorf("%w: %s", errDuplicateRRulePart, tag)
	}
	*field = value
	*isSet = true
	return nil
}

// setOncePointer sets a pointer RRULE part (COUNT/UNTIL) once, rejecting duplicates.
func setOncePointer[T any](field **T, value T, tag string) error {
	if *field != nil {
		return fmt.Errorf("%w: %s", errDuplicateRRulePart, tag)
	}
	*field = &value
	return nil
}

// setOnceSlice sets a slice RRULE part once, rejecting duplicates.
func setOnceSlice[T any](field *[]T, value []T, tag string) error {
	if *field != nil {
		return fmt.Errorf("%w: %s", errDuplicateRRulePart, tag)
	}
	*field = value
	return nil
}

// validateRRule enforces required FREQ, mutual exclusion, and RFC 5545 cross-part BY* rules.
func validateRRule(rrule *RRule) error {
	if rrule.Frequency == "" {
		return errFrequencyRequired
	}
	if len(rrule.ByWeekNo) > 0 && rrule.Frequency != FrequencyYearly {
		return errByWeekNoWithInvalidFrequency
	}
	if rrule.Count != nil && rrule.Until != nil {
		return errCountAndUntilBothSet
	}
	if rrule.Count != nil && *rrule.Count <= 0 {
		return errInvalidCount
	}
	if rrule.Interval <= 0 {
		return errInvalidInterval
	}

	// Cross-part restrictions from RFC 5545 section 3.3.10.
	// BYWEEKNO is already restricted to YEARLY above.
	switch rrule.Frequency {
	case FrequencyDaily:
		if len(rrule.ByYearDay) > 0 {
			return errInvalidByPartForFrequency
		}
	case FrequencyWeekly:
		if len(rrule.ByYearDay) > 0 || len(rrule.ByMonthDay) > 0 {
			return errInvalidByPartForFrequency
		}
	case FrequencyMonthly:
		if len(rrule.ByYearDay) > 0 {
			return errInvalidByPartForFrequency
		}
	case FrequencySecondly, FrequencyMinutely, FrequencyHourly, FrequencyYearly:
		// No additional BY* prohibitions for these frequencies.
	}

	for _, bd := range rrule.ByDay {
		if bd.Ordinal != 0 {
			if rrule.Frequency != FrequencyMonthly && rrule.Frequency != FrequencyYearly {
				return errNumericByDayInvalidFrequency
			}
			if rrule.Frequency == FrequencyYearly && len(rrule.ByWeekNo) > 0 {
				return errNumericByDayInvalidFrequency
			}
		}
	}
	if len(rrule.BySetPos) > 0 && !hasOtherByXxx(rrule) {
		return errBySetPosWithoutByPart
	}
	return nil
}

// hasOtherByXxx reports whether rrule has any BYxxx part other than BYSETPOS.
func hasOtherByXxx(rrule *RRule) bool {
	return len(rrule.BySecond) > 0 ||
		len(rrule.ByMinute) > 0 ||
		len(rrule.ByHour) > 0 ||
		len(rrule.ByDay) > 0 ||
		len(rrule.ByMonthDay) > 0 ||
		len(rrule.ByYearDay) > 0 ||
		len(rrule.ByWeekNo) > 0 ||
		len(rrule.ByMonth) > 0
}

// parseUntil parses an UNTIL value, which is either a DATE-TIME or a DATE.
func parseUntil(value string) (Until, error) {
	temporal, err := icaldur.ParseTemporal(value, "")
	if err != nil {
		// Try DATE form (8-character).
		temporal, err = icaldur.ParseTemporal(value, "DATE")
		if err != nil {
			return Until{}, err
		}
	}
	until := Until{Time: temporal.Time}
	switch temporal.Form {
	case icaldur.FormDate:
		until.Form = UntilFormDate
	case icaldur.FormFloating:
		until.Form = UntilFormFloating
	case icaldur.FormUTC:
		until.Form = UntilFormUTC
	}
	return until, nil
}

// Whether parseIntList accepts a leading + or - on each value.
const (
	unsigned = false
	signed   = true
)

// parseDigits parses COUNT and INTERVAL, which RFC 5545 3.3.10 defines as 1*DIGIT:
// unlike strconv.Atoi, it rejects a sign.
func parseDigits(value string) (int, error) {
	if value == "" || !isAllDigits(value) {
		return 0, strconv.ErrSyntax
	}
	return strconv.Atoi(value)
}

// isAllDigits reports whether value contains only ASCII digits.
func isAllDigits(value string) bool {
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

// parseIntList parses a comma-separated BY* list whose values must have a magnitude
// in [minVal, maxVal] and at most maxDigits digits, as the RFC 5545 3.3.10 grammar
// requires. It makes a single pass to avoid strings.Split and strconv.
func parseIntList(value string, minVal, maxVal, maxDigits int, allowSign bool, outOfRange error) ([]int, error) {
	parsed := make([]int, 0, 4)
	i := 0
	for {
		neg := false
		if allowSign && i < len(value) && (value[i] == '-' || value[i] == '+') {
			neg = value[i] == '-'
			i++
		}

		start := i
		n := 0
		for i < len(value) && value[i] >= '0' && value[i] <= '9' {
			n = n*10 + int(value[i]-'0')
			// Checked per digit so n cannot overflow.
			if n > maxVal {
				return nil, outOfRange
			}
			i++
		}
		if i == start || i-start > maxDigits {
			return nil, strconv.ErrSyntax
		}
		if n < minVal {
			return nil, outOfRange
		}
		if neg {
			n = -n
		}
		parsed = append(parsed, n)

		if i == len(value) {
			return parsed, nil
		}
		if value[i] != ',' {
			return nil, strconv.ErrSyntax
		}
		i++
	}
}

// parseByDay parses a BYDAY value string and returns the ordinal and weekday.
// Formats: "MO", "1MO", "+1MO", "-1MO". If no ordinal is specified, it is 0.
// Ordinal form allows at most one leading sign and exactly 1–2 digits (RFC ordwk).
func parseByDay(byDayString string) (int, Weekday, error) {
	if byDayString == "" {
		return 0, "", errInvalidByDayString
	}

	s := byDayString
	if isValidWeekday(Weekday(s)) {
		return 0, Weekday(s), nil
	}

	sign := 1
	i := 0
	if s[0] == '+' || s[0] == '-' {
		if s[0] == '-' {
			sign = -1
		}
		i = 1
		if i >= len(s) {
			return 0, "", errInvalidByDayString
		}
	}

	digitStart := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	digitLen := i - digitStart
	if digitLen < 1 || digitLen > 2 {
		return 0, "", errInvalidByDayString
	}

	weekday := Weekday(s[i:])
	if !isValidWeekday(weekday) {
		return 0, "", errInvalidByDayString
	}

	ordinal, err := strconv.Atoi(s[digitStart:i])
	if err != nil {
		return 0, "", errInvalidByDayString
	}
	// ordwk is 1..53; reject 0.
	if ordinal < 1 || ordinal > 53 {
		return 0, "", errInvalidByDayString
	}

	return sign * ordinal, weekday, nil
}

// isValidWeekday checks if the string is a valid weekday abbreviation.
func isValidWeekday(weekday Weekday) bool {
	switch weekday {
	case WeekdayMonday, WeekdayTuesday, WeekdayWednesday, WeekdayThursday, WeekdayFriday, WeekdaySaturday, WeekdaySunday:
		return true
	default:
		return false
	}
}

// isValidFrequency reports whether frequency is one of the RFC 5545 FREQ values.
func isValidFrequency(frequency Frequency) bool {
	switch frequency {
	case FrequencySecondly, FrequencyMinutely, FrequencyHourly, FrequencyDaily, FrequencyWeekly, FrequencyMonthly, FrequencyYearly:
		return true
	default:
		return false
	}
}
