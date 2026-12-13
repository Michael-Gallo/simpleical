// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package model

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// DateTimeForm identifies which RFC 5545 DATE / DATE-TIME form a value uses.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.4
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.5
type DateTimeForm int

const (
	// DateTimeFormDate is a DATE value (YYYYMMDD).
	DateTimeFormDate DateTimeForm = iota + 1
	// DateTimeFormFloating is a DATE-TIME without UTC designator or TZID.
	DateTimeFormFloating
	// DateTimeFormUTC is a DATE-TIME with a trailing Z.
	DateTimeFormUTC
	// DateTimeFormLocalTZ is a DATE-TIME with a TZID parameter.
	DateTimeFormLocalTZ
)

// DateTime is an iCalendar DATE or DATE-TIME value that preserves form and TZID.
// Time holds the civil year/month/day(/hour/minute/second) in time.UTC location;
// Form and TZID convey the RFC semantics. Leap seconds are accepted on input and
// stored as second 59 per the RFC SHOULD guidance for implementations that do
// not support leap seconds.
type DateTime struct {
	Form DateTimeForm
	Time time.Time
	TZID string
}

// IsZero reports whether the DateTime is the zero value (unset).
func (d DateTime) IsZero() bool {
	return d.Form == 0 && d.Time.IsZero() && d.TZID == ""
}

// IsDate reports whether this value is a DATE (all-day) form.
func (d DateTime) IsDate() bool {
	return d.Form == DateTimeFormDate
}

// IsUTC reports whether this value is UTC DATE-TIME form.
func (d DateTime) IsUTC() bool {
	return d.Form == DateTimeFormUTC
}

// ErrUnknownTimeZone is returned by DateTime.Resolve for a TZID that is not in
// Go's time zone database.
var ErrUnknownTimeZone = errors.New("unknown time zone")

var errUnsetDateTime = errors.New("cannot resolve an unset DateTime")

// Resolve returns the instant d refers to.
//
// A UTC value is returned as is. A value with a TZID is read as local time in
// that zone, which must be in Go's time zone database; otherwise the error wraps
// ErrUnknownTimeZone, and the caller can use the calendar's VTIMEZONE instead.
// Floating values, and DATE values (as midnight), are read as local time in
// floating, or in UTC if floating is nil. An unset DateTime is an error.
//
// A local time that a UTC offset change repeats or skips is read with the offset
// from before the change, as RFC 5545 section 3.3.5 requires.
func (d DateTime) Resolve(floating *time.Location) (time.Time, error) {
	switch d.Form {
	case DateTimeFormUTC:
		return d.Time, nil
	case DateTimeFormLocalTZ:
		loc, err := loadTZID(d.TZID)
		if err != nil {
			return time.Time{}, err
		}
		return inLocation(d.Time, loc), nil
	case DateTimeFormFloating, DateTimeFormDate:
		if floating == nil {
			floating = time.UTC
		}
		return inLocation(d.Time, floating), nil
	}
	return time.Time{}, errUnsetDateTime
}

const (
	// maxCachedTimeZones caps tzCache entries so even custom zoneinfo trees with
	// many symlinks cannot grow the cache without bound.
	maxCachedTimeZones = 1024

	tzidUTC         = "UTC"
	parentTZSegment = ".."
)

// tzCache caches successfully loaded canonical IANA locations so repeated
// Resolve calls do not re-read tzdata from disk. Unknown TZIDs and non-canonical
// path spellings are never cached.
var (
	tzCache     sync.Map
	tzCacheSize atomic.Int32
)

// isCanonicalTZID reports whether tzid is a clean relative zone path with no
// leading/trailing slash, empty segments ("//"), backslashes, or "."/".."
// segments. Go's time.LoadLocation accepts alternate Unix path spellings such
// as "America/./New_York" or "America//New_York"; skipping cache storage for
// those prevents untrusted inputs from filling tzCache with redundant keys.
func isCanonicalTZID(tzid string) bool {
	if tzid == "" || tzid[0] == '/' || tzid[len(tzid)-1] == '/' {
		return false
	}
	segStart := 0
	for i := 0; i <= len(tzid); i++ {
		if i < len(tzid) {
			if tzid[i] == '\\' {
				return false
			}
			if tzid[i] != '/' {
				continue
			}
		}
		seg := tzid[segStart:i]
		if seg == "" || seg == "." || seg == parentTZSegment {
			return false
		}
		segStart = i + 1
	}
	return true
}

// loadTZID loads the location a TZID names. TZIDs are untrusted, so names that
// mean the host's zone, or that Go reads as UTC, count as unknown.
func loadTZID(tzid string) (*time.Location, error) {
	switch tzid {
	case "", "Local", "localtime":
		return nil, fmt.Errorf("%w: TZID %q", ErrUnknownTimeZone, tzid)
	case tzidUTC:
		return time.UTC, nil
	}
	cacheable := isCanonicalTZID(tzid)
	if cacheable {
		if cached, ok := tzCache.Load(tzid); ok {
			return cached.(*time.Location), nil
		}
	}
	loc, err := time.LoadLocation(tzid)
	if err != nil {
		return nil, fmt.Errorf("%w: TZID %q", ErrUnknownTimeZone, tzid)
	}
	if cacheable && tzCacheSize.Load() < maxCachedTimeZones {
		if tzCacheSize.Add(1) <= maxCachedTimeZones {
			if _, loaded := tzCache.LoadOrStore(tzid, loc); loaded {
				tzCacheSize.Add(-1)
			}
		} else {
			tzCacheSize.Add(-1)
		}
	}
	return loc, nil
}

// inLocation reads the civil fields of t as local time in loc. It exists because
// time.Date does not say which offset it picks for a repeated or skipped time.
func inLocation(t time.Time, loc *time.Location) time.Time {
	if loc == time.UTC && t.Location() == time.UTC {
		return t.Round(0)
	}
	year, month, day := t.Date()
	hour, minute, second := t.Clock()
	nsec := t.Nanosecond()
	local := time.Date(year, month, day, hour, minute, second, nsec, loc)
	if loc == time.UTC {
		return local
	}

	// A change from offset a to b repeats or skips the civil times between
	// change+a and change+b, so see if civil falls there for either change that
	// bounds local.
	start, end := local.ZoneBounds()
	if start.IsZero() && end.IsZero() {
		return local
	}

	civil := t.Round(0)
	if t.Location() != time.UTC {
		civil = time.Date(year, month, day, hour, minute, second, nsec, time.UTC)
	}
	for _, change := range [...]time.Time{start, end} {
		if change.IsZero() {
			continue
		}
		_, before := change.Add(-time.Second).Zone()
		_, after := change.Zone()
		sinceChange := civil.Sub(change)
		if sinceChange >= seconds(min(before, after)) && sinceChange < seconds(max(before, after)) {
			return civil.Add(-seconds(before)).In(loc)
		}
	}
	return local
}

// seconds converts a UTC offset in seconds to a Duration.
func seconds(offset int) time.Duration {
	return time.Duration(offset) * time.Second
}

// NewUTCDateTime builds a UTC DATE-TIME from a time.Time (civil fields used).
func NewUTCDateTime(t time.Time) DateTime {
	return DateTime{Form: DateTimeFormUTC, Time: t.UTC()}
}

// NewFloatingDateTime builds a floating DATE-TIME from a time.Time.
func NewFloatingDateTime(t time.Time) DateTime {
	year, month, day := t.Date()
	hour, minute, second := t.Clock()
	return DateTime{Form: DateTimeFormFloating, Time: time.Date(year, month, day, hour, minute, second, t.Nanosecond(), time.UTC)}
}

// NewDate builds a DATE value from a time.Time (date portion only).
func NewDate(t time.Time) DateTime {
	year, month, day := t.Date()
	return DateTime{Form: DateTimeFormDate, Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// NewLocalTZDateTime builds a local-with-TZID DATE-TIME.
func NewLocalTZDateTime(t time.Time, tzid string) DateTime {
	year, month, day := t.Date()
	hour, minute, second := t.Clock()
	return DateTime{
		Form: DateTimeFormLocalTZ,
		Time: time.Date(year, month, day, hour, minute, second, t.Nanosecond(), time.UTC),
		TZID: tzid,
	}
}
