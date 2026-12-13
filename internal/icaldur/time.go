// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package icaldur

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidTimeFormat = errors.New("invalid iCal time format")
	ErrInvalidTimeValue  = errors.New("invalid time value")
	ErrInvalidUTCOffset  = errors.New("invalid UTC-OFFSET format")
	ErrTZIDWithUTC       = errors.New("TZID must not be applied to DATE or UTC DATE-TIME values")
)

// Form identifies the RFC 5545 DATE / DATE-TIME form of a parsed value.
type Form int

const (
	FormDate Form = iota + 1
	FormFloating
	FormUTC
)

// Temporal is a parsed DATE or DATE-TIME without TZID binding.
type Temporal struct {
	Form Form
	Time time.Time
}

const valueTypeDate = "DATE"

// byteSeq allows sharing zero-allocation parsers across string and []byte inputs.
type byteSeq interface {
	~string | ~[]byte
}

// monthDays holds the number of days per month (1-indexed) in a non-leap year.
var monthDays = [13]uint8{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// daysInMonth returns the number of days in month (1..12) of year.
func daysInMonth(year, month int) int {
	if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		return 29
	}
	return int(monthDays[month])
}

// daysFromCivil returns days since 1970-01-01 (Howard Hinnant's algorithm)
// for a validated Gregorian civil date (year 0..9999, month 1..12, day 1..daysInMonth).
func daysFromCivil(y, m, d int) int64 {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400 // [0, 399]
	mp := m + 9
	if m > 2 {
		mp = m - 3
	}
	doy := (153*mp+2)/5 + d - 1            // [0, 365]
	doe := yoe*365 + yoe/4 - yoe/100 + doy // [0, 146096]
	return int64(era*146097+doe) - 719468
}

// utcTime builds a UTC time.Time from validated civil components without the
// normalization and reverse-calendar overhead of time.Date + Time.Day.
func utcTime(year, month, day, hour, minute, second int) time.Time {
	sec := daysFromCivil(year, month, day)*86400 + int64(hour*3600+minute*60+second)
	return time.Unix(sec, 0).UTC()
}

// parse2Digits parses two ASCII decimal digits without loops or sign handling.
func parse2Digits(a, b byte) (int, bool) {
	d0, d1 := a-'0', b-'0'
	if d0 > 9 || d1 > 9 {
		return 0, false
	}
	return int(d0)*10 + int(d1), true
}

// parseDateParts parses and validates YYYYMMDD from the first 8 bytes of value.
// Caller must ensure len(value) >= 8.
func parseDateParts[S byteSeq](value S) (year, month, day int, err error) {
	y0, ok0 := parse2Digits(value[0], value[1])
	y1, ok1 := parse2Digits(value[2], value[3])
	if !ok0 || !ok1 {
		return 0, 0, 0, ErrInvalidTimeFormat
	}
	year = y0*100 + y1

	month, ok := parse2Digits(value[4], value[5])
	if !ok {
		return 0, 0, 0, ErrInvalidTimeFormat
	}
	if month < 1 || month > 12 {
		return 0, 0, 0, ErrInvalidTimeValue
	}

	day, ok = parse2Digits(value[6], value[7])
	if !ok {
		return 0, 0, 0, ErrInvalidTimeFormat
	}
	if day < 1 || (day > 28 && day > daysInMonth(year, month)) {
		return 0, 0, 0, ErrInvalidTimeValue
	}
	return year, month, day, nil
}

// parseIcalDate parses an 8-digit DATE value (YYYYMMDD) into a Temporal.
func parseIcalDate[S byteSeq](value S) (Temporal, error) {
	if len(value) != 8 {
		return Temporal{}, ErrInvalidTimeFormat
	}
	year, month, day, err := parseDateParts(value)
	if err != nil {
		return Temporal{}, err
	}
	return Temporal{Form: FormDate, Time: utcTime(year, month, day, 0, 0, 0)}, nil
}

// parseTemporalDateTime parses a DATE-TIME value, distinguishing UTC vs floating.
// Leap second 60 is accepted and stored as 59 per RFC 5545 SHOULD guidance.
func parseTemporalDateTime[S byteSeq](value S) (Temporal, error) {
	length := len(value)
	if length != 15 && length != 16 {
		return Temporal{}, ErrInvalidTimeFormat
	}
	isUTC := false
	if length == 16 {
		if value[15] != 'Z' {
			return Temporal{}, ErrInvalidTimeFormat
		}
		isUTC = true
	}
	if value[8] != 'T' {
		return Temporal{}, ErrInvalidTimeFormat
	}

	year, month, day, err := parseDateParts(value)
	if err != nil {
		return Temporal{}, err
	}

	hour, ok := parse2Digits(value[9], value[10])
	if !ok {
		return Temporal{}, ErrInvalidTimeFormat
	}
	if hour > 23 {
		return Temporal{}, ErrInvalidTimeValue
	}
	minute, ok := parse2Digits(value[11], value[12])
	if !ok {
		return Temporal{}, ErrInvalidTimeFormat
	}
	if minute > 59 {
		return Temporal{}, ErrInvalidTimeValue
	}
	second, ok := parse2Digits(value[13], value[14])
	if !ok {
		return Temporal{}, ErrInvalidTimeFormat
	}
	// RFC 5545 allows second 60 for a positive leap second; map to 59.
	if second > 60 {
		return Temporal{}, ErrInvalidTimeValue
	}
	if second == 60 {
		second = 59
	}

	form := FormFloating
	if isUTC {
		form = FormUTC
	}
	return Temporal{Form: form, Time: utcTime(year, month, day, hour, minute, second)}, nil
}

// ParseTemporalDateTime parses a DATE-TIME value, distinguishing UTC vs floating.
// Leap second 60 is accepted and stored as 59 per RFC 5545 SHOULD guidance.
func ParseTemporalDateTime(value string) (Temporal, error) {
	return parseTemporalDateTime(value)
}

// ParseTemporalDateTimeBytes parses a DATE-TIME byte slice without allocating a string.
func ParseTemporalDateTimeBytes(value []byte) (Temporal, error) {
	return parseTemporalDateTime(value)
}

// isValueTypeDate reports whether valueType matches "DATE" ASCII case-insensitively.
func isValueTypeDate(valueType string) bool {
	return valueType == valueTypeDate || (len(valueType) == 4 && strings.EqualFold(valueType, valueTypeDate))
}

// ParseTemporal parses a DATE or DATE-TIME value.
func ParseTemporal(value, valueType string) (Temporal, error) {
	if valueType != "" && isValueTypeDate(valueType) {
		return parseIcalDate(value)
	}
	return parseTemporalDateTime(value)
}

// ParseTemporalBytes parses a DATE or DATE-TIME byte slice without allocating a string.
func ParseTemporalBytes(value []byte, valueType string) (Temporal, error) {
	if valueType != "" && isValueTypeDate(valueType) {
		return parseIcalDate(value)
	}
	return parseTemporalDateTime(value)
}

// ParseUTCOffset parses a UTC-OFFSET value: [+/-]HHMM[SS].
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.14
func ParseUTCOffset(value string) (string, error) {
	if err := validateUTCOffset(value); err != nil {
		return "", err
	}
	return value, nil
}

// ValidateUTCOffsetBytes validates a UTC-OFFSET byte slice without allocating a string.
func ValidateUTCOffsetBytes(value []byte) error {
	return validateUTCOffset(value)
}

// validateUTCOffset validates [+/-]HHMM[SS] and rejects negative-zero offsets.
func validateUTCOffset[S byteSeq](value S) error {
	n := len(value)
	if n != 5 && n != 7 {
		return ErrInvalidUTCOffset
	}
	sign := value[0]
	if sign != '+' && sign != '-' {
		return ErrInvalidUTCOffset
	}
	hour, ok := parse2Digits(value[1], value[2])
	if !ok || hour > 23 {
		return ErrInvalidUTCOffset
	}
	minute, ok := parse2Digits(value[3], value[4])
	if !ok || minute > 59 {
		return ErrInvalidUTCOffset
	}
	sec := 0
	if n == 7 {
		sec, ok = parse2Digits(value[5], value[6])
		if !ok || sec > 59 {
			return ErrInvalidUTCOffset
		}
	}
	// RFC 5545 forbids negative-zero offsets.
	if sign == '-' && hour == 0 && minute == 0 && sec == 0 {
		return ErrInvalidUTCOffset
	}
	return nil
}
