// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package icaldur

import (
	"errors"
	"math"
	"time"
)

var (
	errEmpty            = errors.New("empty duration")
	errBadPrefix        = errors.New("duration must start with P (optionally preceded by + or -)")
	errUnexpectedChar   = errors.New("unexpected character")
	errMissingUnit      = errors.New("missing unit after number")
	errMixedWeeks       = errors.New("weeks form (PnW) cannot be mixed with other components")
	errTimeWithoutT     = errors.New("time components require a preceding 'T'")
	errDuplicateUnit    = errors.New("duplicate time unit")
	errUnitOrder        = errors.New("time units must appear in the order H, M, S")
	errOverflow         = errors.New("duration too large to represent")
	errDuplicateT       = errors.New("duplicate 'T' marker")
	errNoComponents     = errors.New("duration must have at least one component")
	errTWithoutTimePart = errors.New("'T' marker must be followed by time components")
	errMinutesSkipped   = errors.New("minutes are required between hours and seconds")
)

// maxDays keeps the day count within an int on 32-bit platforms.
const maxDays = math.MaxInt32

// ParseICalDuration parses an iCalendar (RFC 5545 section 3.3.6) duration string into its
// nominal days, counting a week as seven, and its exact hours, minutes, and seconds.
// An optional leading '+' or '-' sign applies to both results.
// Accepted forms are a weeks-only `PnW` (must be the only component) or `P[nD][T[nH][nM][nS]]`
// with date units D (days) and time units H (hours), M (minutes), and S (seconds) after a `T` marker.
// As in the RFC grammar, hours followed by seconds need the minutes in between (`PT1H0M30S`, not `PT1H30S`).
// Invalid inputs are rejected, including mixed weeks with other components, duplicate or
// out-of-order units, skipped minutes, multiple `T` markers, time components without a preceding `T`,
// surrounding whitespace, and values too large to represent.
func ParseICalDuration(s string) (days int, exact time.Duration, err error) {
	return parseICalDuration(s)
}

// ParseICalDurationBytes parses an iCalendar duration byte slice without allocating a string.
func ParseICalDurationBytes(s []byte) (days int, exact time.Duration, err error) {
	return parseICalDuration(s)
}

// parseICalDuration parses an RFC 5545 duration from a string or byte slice in a single pass.
func parseICalDuration[S byteSeq](s S) (days int, exact time.Duration, err error) {
	n := len(s)
	if n == 0 {
		return 0, 0, errEmpty
	}

	sign := int64(1)
	i := 0

	// Optional sign
	switch s[0] {
	case '+':
		i = 1
	case '-':
		sign = -1
		i = 1
	}

	// Must start with 'P'
	if i >= n || s[i] != 'P' {
		return 0, 0, errBadPrefix
	}
	i++

	var (
		inTime                     bool
		wholeDays                  int64
		dur                        int64 // nanoseconds
		usedD, usedH, usedM, usedS bool
		seenT                      bool
		seenComponent              bool
		seenTimeComponent          bool
	)

	// add adds v units to dur. Both are non-negative, so overflow can only be upward.
	add := func(v int64, unit time.Duration) error {
		if v > (math.MaxInt64-dur)/int64(unit) {
			return errOverflow
		}
		dur += v * int64(unit)
		return nil
	}

	for i < n {
		if s[i] == 'T' {
			if seenT {
				return 0, 0, errDuplicateT
			}
			seenT = true
			inTime = true
			i++
			continue
		}

		// Read an unsigned decimal integer in one pass with overflow protection.
		if s[i]-'0' > 9 {
			return 0, 0, errMissingUnit
		}
		var v int64
		for i < n {
			d := s[i] - '0'
			if d > 9 {
				break
			}
			if v > (math.MaxInt64-int64(d))/10 {
				return 0, 0, errOverflow
			}
			v = v*10 + int64(d)
			i++
		}
		if i >= n {
			return 0, 0, errMissingUnit
		}
		unit := s[i]
		i++

		switch unit {
		case 'W':
			if inTime {
				return 0, 0, errUnexpectedChar
			}
			if seenComponent || i != n {
				return 0, 0, errMixedWeeks
			}
			if v > maxDays/7 {
				return 0, 0, errOverflow
			}
			return int(sign * v * 7), 0, nil
		case 'D':
			if inTime {
				return 0, 0, errUnexpectedChar
			}
			if usedD {
				return 0, 0, errDuplicateUnit
			}
			usedD = true
			seenComponent = true
			if v > maxDays {
				return 0, 0, errOverflow
			}
			wholeDays = v
		case 'H':
			if !inTime {
				return 0, 0, errTimeWithoutT
			}
			if usedH {
				return 0, 0, errDuplicateUnit
			}
			if usedM || usedS {
				return 0, 0, errUnitOrder
			}
			usedH = true
			seenComponent = true
			seenTimeComponent = true
			err = add(v, time.Hour)
		case 'M':
			if !inTime {
				return 0, 0, errTimeWithoutT
			}
			if usedM {
				return 0, 0, errDuplicateUnit
			}
			if usedS {
				return 0, 0, errUnitOrder
			}
			usedM = true
			seenComponent = true
			seenTimeComponent = true
			err = add(v, time.Minute)
		case 'S':
			if !inTime {
				return 0, 0, errTimeWithoutT
			}
			if usedS {
				return 0, 0, errDuplicateUnit
			}
			// dur-hour = 1*DIGIT "H" [dur-minute], so seconds can only follow hours through minutes.
			if usedH && !usedM {
				return 0, 0, errMinutesSkipped
			}
			usedS = true
			seenComponent = true
			seenTimeComponent = true
			err = add(v, time.Second)
		default:
			return 0, 0, errUnexpectedChar
		}
		if err != nil {
			return 0, 0, err
		}
	}

	// Reject empty durations like "P".
	if !seenComponent {
		return 0, 0, errNoComponents
	}

	// Reject trailing 'T' after date components without time values (e.g., "P1DT").
	if seenT && !seenTimeComponent {
		return 0, 0, errTWithoutTimePart
	}

	return int(sign * wholeDays), time.Duration(sign * dur), nil
}
