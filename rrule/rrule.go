// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package rrule

import (
	"fmt"
	"math"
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

// rruleWithCount co-allocates RRule and its Count target in one allocation
// (280 bytes, fitting in the same 288-byte Go size class as RRule alone).
type rruleWithCount struct {
	rule  RRule
	count int
}

// rruleWithUntil co-allocates RRule and its Until target in one allocation.
type rruleWithUntil struct {
	rule  RRule
	until Until
}

// upperASCII uppercases a single ASCII lowercase byte without branching on Unicode.
func upperASCII(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

// upperTagToBuf copies an ASCII RRULE tag into buf uppercased and returns its
// length. Returns -1 if s is longer than buf (cannot match any valid tag).
func upperTagToBuf(s string, buf *[16]byte) int {
	if len(s) > len(buf) {
		return -1
	}
	for i := range len(s) {
		buf[i] = upperASCII(s[i])
	}
	return len(s)
}

// RRULE part tag names.
const (
	tagFreq       = "FREQ"
	tagInterval   = "INTERVAL"
	tagCount      = "COUNT"
	tagUntil      = "UNTIL"
	tagByDay      = "BYDAY"
	tagByMonth    = "BYMONTH"
	tagByMonthDay = "BYMONTHDAY"
	tagByYearDay  = "BYYEARDAY"
	tagWKST       = "WKST"
	tagByWeekNo   = "BYWEEKNO"
	tagBySetPos   = "BYSETPOS"
	tagByMinute   = "BYMINUTE"
	tagByHour     = "BYHOUR"
	tagBySecond   = "BYSECOND"
)

// ParseRRule takes an iCal reccurence rule string and parses it into a RRule struct.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.10.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.8.5.3.
func ParseRRule(rruleString string) (*RRule, error) {
	var (
		r           RRule
		intervalSet bool
		countSet    bool
		countVal    int
		untilSet    bool
		untilVal    Until
		tagBuf      [16]byte
	)

	rest := rruleString
	for {
		part, after, more := strings.Cut(rest, ";")
		rawTag, value, found := strings.Cut(part, "=")
		if !found {
			return nil, errInvalidRRuleString
		}

		// Uppercase ASCII tag into a stack buffer so switch string(tagBuf[:n])
		// does not allocate even for lowercase RRULE input.
		tagLen := upperTagToBuf(rawTag, &tagBuf)
		if tagLen < 0 {
			return nil, fmt.Errorf("%w: %s", errInvalidRRuleString, strings.ToUpper(rawTag))
		}
		switch string(tagBuf[:tagLen]) {
		case tagFreq:
			freq, ok := parseFrequency(value)
			if !ok {
				// Reject duplicate FREQ before invalid value only if already set,
				// matching prior behavior where setOnceValue runs before validation.
				if r.Frequency != "" {
					return nil, errDuplicatePart(tagFreq)
				}
				return nil, fmt.Errorf("%w: %s", errInvalidFrequency, value)
			}
			if err := setOnceValue(&r.Frequency, freq, tagFreq); err != nil {
				return nil, err
			}
		case tagInterval:
			interval, err := parseDigits(value)
			if err != nil {
				return nil, err
			}
			if err := setOnceInterval(&r.Interval, &intervalSet, interval, tagInterval); err != nil {
				return nil, err
			}
		case tagCount:
			count, err := parseDigits(value)
			if err != nil {
				return nil, err
			}
			if countSet {
				return nil, errDuplicatePart(tagCount)
			}
			countVal = count
			countSet = true
		case tagUntil:
			until, err := parseUntil(value)
			if err != nil {
				return nil, err
			}
			if untilSet {
				return nil, errDuplicatePart(tagUntil)
			}
			untilVal = until
			untilSet = true
		case tagByDay:
			byDay, err := parseByDayList(value)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByDay, byDay, tagByDay); err != nil {
				return nil, err
			}
		case tagByMonth:
			byMonth, err := parseIntList(value, 1, 12, 2, unsigned, errInvalidByMonth)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByMonth, byMonth, tagByMonth); err != nil {
				return nil, err
			}
		case tagByMonthDay:
			byMonthDay, err := parseIntList(value, 1, 31, 2, signed, errInvalidByMonthDay)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByMonthDay, byMonthDay, tagByMonthDay); err != nil {
				return nil, err
			}
		case tagByYearDay:
			byYearDay, err := parseIntList(value, 1, 366, 3, signed, errInvalidByYearDay)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByYearDay, byYearDay, tagByYearDay); err != nil {
				return nil, err
			}
		case tagWKST:
			wkst, ok := parseWeekday(value)
			if !ok {
				return nil, errInvalidWeekday
			}
			if err := setOnceValue(&r.WKST, wkst, tagWKST); err != nil {
				return nil, err
			}
		case tagByWeekNo:
			weekNumbers, err := parseIntList(value, 1, 53, 2, signed, errInvalidWeekno)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByWeekNo, weekNumbers, tagByWeekNo); err != nil {
				return nil, err
			}
		case tagBySetPos:
			bySetPos, err := parseIntList(value, 1, 366, 3, signed, errInvalidBySetPos)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.BySetPos, bySetPos, tagBySetPos); err != nil {
				return nil, err
			}
		case tagByMinute:
			byMinute, err := parseIntList(value, 0, 59, 2, unsigned, errInvalidByMinute)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByMinute, byMinute, tagByMinute); err != nil {
				return nil, err
			}
		case tagByHour:
			byHour, err := parseIntList(value, 0, 23, 2, unsigned, errInvalidByHour)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.ByHour, byHour, tagByHour); err != nil {
				return nil, err
			}
		case tagBySecond:
			bySecond, err := parseIntList(value, 0, 60, 2, unsigned, errInvalidBySecond)
			if err != nil {
				return nil, err
			}
			if err := setOnceSlice(&r.BySecond, bySecond, tagBySecond); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%w: %s", errInvalidRRuleString, string(tagBuf[:tagLen]))
		}

		if !more {
			break
		}
		rest = after
	}

	if !intervalSet {
		r.Interval = 1
	}
	if err := validateRRule(&r, countSet, countVal, untilSet); err != nil {
		return nil, err
	}
	switch {
	case countSet:
		out := &rruleWithCount{rule: r, count: countVal}
		out.rule.Count = &out.count
		return &out.rule, nil
	case untilSet:
		out := &rruleWithUntil{rule: r, until: untilVal}
		out.rule.Until = &out.until
		return &out.rule, nil
	default:
		out := r
		return &out, nil
	}
}

// errDuplicatePart formats a duplicate RRULE part error out of line so the
// setOnce* helpers stay under the compiler inlining budget.
func errDuplicatePart(tag string) error {
	return fmt.Errorf("%w: %s", errDuplicateRRulePart, tag)
}

// setOnceValue sets a comparable RRULE part once, rejecting duplicates.
func setOnceValue[T comparable](field *T, value T, tag string) error {
	var zero T
	if *field != zero {
		return errDuplicatePart(tag)
	}
	*field = value
	return nil
}

// setOnceInterval sets INTERVAL once using a separate isSet flag (zero is valid).
func setOnceInterval(field *int, isSet *bool, value int, tag string) error {
	if *isSet {
		return errDuplicatePart(tag)
	}
	*field = value
	*isSet = true
	return nil
}

// setOnceSlice sets a slice RRULE part once, rejecting duplicates.
func setOnceSlice[T any](field *[]T, value []T, tag string) error {
	if *field != nil {
		return errDuplicatePart(tag)
	}
	*field = value
	return nil
}

// validateRRule enforces required FREQ, mutual exclusion, and RFC 5545 cross-part BY* rules.
func validateRRule(rrule *RRule, countSet bool, countVal int, untilSet bool) error {
	if rrule.Frequency == "" {
		return errFrequencyRequired
	}
	if len(rrule.ByWeekNo) > 0 && rrule.Frequency != FrequencyYearly {
		return errByWeekNoWithInvalidFrequency
	}
	if countSet && untilSet {
		return errCountAndUntilBothSet
	}
	if countSet && countVal <= 0 {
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
	var (
		temporal icaldur.Temporal
		err      error
	)
	if len(value) == 8 {
		temporal, err = icaldur.ParseTemporal(value, "DATE")
	} else {
		temporal, err = icaldur.ParseTemporalDateTime(value)
	}
	if err != nil {
		return Until{}, err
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
// unlike strconv.Atoi, it rejects a sign and parses in a single pass.
func parseDigits(value string) (int, error) {
	if value == "" {
		return 0, strconv.ErrSyntax
	}
	n := 0
	for i := range len(value) {
		d := value[i] - '0'
		if d > 9 {
			return 0, strconv.ErrSyntax
		}
		if n > (math.MaxInt-int(d))/10 {
			return 0, strconv.ErrRange
		}
		n = n*10 + int(d)
	}
	return n, nil
}

// parseIntList parses a comma-separated BY* list whose values must have a magnitude
// in [minVal, maxVal] and at most maxDigits digits, as the RFC 5545 3.3.10 grammar
// requires. It makes a single pass to avoid strings.Split and strconv.
func parseIntList(value string, minVal, maxVal, maxDigits int, allowSign bool, outOfRange error) ([]int, error) {
	if value == "" {
		return nil, strconv.ErrSyntax
	}
	// A value takes at least one byte, so a malformed list of commas cannot reserve more.
	parsed := make([]int, 0, min(strings.Count(value, ",")+1, (len(value)+1)/2))
	i := 0
	for {
		neg := false
		if allowSign && i < len(value) && (value[i] == '-' || value[i] == '+') {
			neg = value[i] == '-'
			i++
		}

		start := i
		n := 0
		for i < len(value) && value[i]-'0' <= 9 {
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

// parseByDayList parses a comma-separated BYDAY list without allocating a []string.
func parseByDayList(value string) ([]ByDay, error) {
	// A value takes at least two bytes, so a malformed list of commas cannot reserve more.
	byDay := make([]ByDay, 0, min(strings.Count(value, ",")+1, (len(value)+1)/3))
	rest := value
	for {
		part, after, more := strings.Cut(rest, ",")
		ordinal, wd, err := parseByDay(part)
		if err != nil {
			return nil, err
		}
		byDay = append(byDay, ByDay{Weekday: wd, Ordinal: ordinal})
		if !more {
			return byDay, nil
		}
		rest = after
	}
}

// parseByDay parses a BYDAY value string and returns the ordinal and weekday.
// Formats: "MO", "1MO", "+1MO", "-1MO" (case-insensitive). If no ordinal is
// specified, it is 0. Ordinal form allows at most one leading sign and 1–2 digits (RFC ordwk).
func parseByDay(byDayString string) (int, Weekday, error) {
	n := len(byDayString)
	if n < 2 {
		return 0, "", errInvalidByDayString
	}
	if n == 2 {
		wd, ok := parseWeekday2(byDayString[0], byDayString[1])
		if !ok {
			return 0, "", errInvalidByDayString
		}
		return 0, wd, nil
	}

	sign := 1
	i := 0
	if byDayString[0] == '+' || byDayString[0] == '-' {
		if byDayString[0] == '-' {
			sign = -1
		}
		i = 1
	}

	// Trailing two bytes must be the weekday; preceding bytes are 1–2 ordinal digits.
	digitEnd := n - 2
	digitLen := digitEnd - i
	if digitLen < 1 || digitLen > 2 {
		return 0, "", errInvalidByDayString
	}

	d0 := byDayString[i] - '0'
	if d0 > 9 {
		return 0, "", errInvalidByDayString
	}
	ordinal := int(d0)
	if digitLen == 2 {
		d1 := byDayString[i+1] - '0'
		if d1 > 9 {
			return 0, "", errInvalidByDayString
		}
		ordinal = ordinal*10 + int(d1)
	}
	// ordwk is 1..53; reject 0.
	if ordinal < 1 || ordinal > 53 {
		return 0, "", errInvalidByDayString
	}

	wd, ok := parseWeekday2(byDayString[digitEnd], byDayString[digitEnd+1])
	if !ok {
		return 0, "", errInvalidByDayString
	}
	return sign * ordinal, wd, nil
}

// parseWeekday2 matches two ASCII letters case-insensitively to a Weekday constant.
func parseWeekday2(a, b byte) (Weekday, bool) {
	switch uint16(upperASCII(a))<<8 | uint16(upperASCII(b)) {
	case 'M'<<8 | 'O':
		return WeekdayMonday, true
	case 'T'<<8 | 'U':
		return WeekdayTuesday, true
	case 'W'<<8 | 'E':
		return WeekdayWednesday, true
	case 'T'<<8 | 'H':
		return WeekdayThursday, true
	case 'F'<<8 | 'R':
		return WeekdayFriday, true
	case 'S'<<8 | 'A':
		return WeekdaySaturday, true
	case 'S'<<8 | 'U':
		return WeekdaySunday, true
	default:
		return "", false
	}
}

// parseWeekday matches a two-letter weekday abbreviation case-insensitively.
func parseWeekday(s string) (Weekday, bool) {
	if len(s) != 2 {
		return "", false
	}
	return parseWeekday2(s[0], s[1])
}

// parseFrequency matches an RFC 5545 FREQ value case-insensitively and returns
// its canonical package constant so the RRule never pins the input string.
func parseFrequency(value string) (Frequency, bool) {
	var buf [16]byte
	n := upperTagToBuf(value, &buf)
	if n < 0 {
		return "", false
	}
	switch string(buf[:n]) {
	case string(FrequencySecondly):
		return FrequencySecondly, true
	case string(FrequencyMinutely):
		return FrequencyMinutely, true
	case string(FrequencyHourly):
		return FrequencyHourly, true
	case string(FrequencyDaily):
		return FrequencyDaily, true
	case string(FrequencyWeekly):
		return FrequencyWeekly, true
	case string(FrequencyMonthly):
		return FrequencyMonthly, true
	case string(FrequencyYearly):
		return FrequencyYearly, true
	default:
		return "", false
	}
}
