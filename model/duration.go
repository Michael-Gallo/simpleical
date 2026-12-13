// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package model

import "time"

// Duration is an iCalendar DURATION value. Days are kept apart from the time
// part because a day is not always 24 hours: P1D and PT24H end at different
// times when the clocks change in between. In a negative duration neither part
// is positive.
// https://datatracker.ietf.org/doc/html/rfc5545#section-3.3.6
type Duration struct {
	// Days counts calendar days. A week is stored as seven days.
	Days int
	// Exact is the hours, minutes, and seconds.
	Exact time.Duration
}

// IsZero reports whether the Duration is the zero value (unset, or zero length).
func (d Duration) IsZero() bool {
	return d == Duration{}
}

// AddTo returns t plus the duration, adding the days first as RFC 5545 requires.
// Days follow the clock in t's location, so t must be in the time zone that the
// value belongs to for the result to be right when the clocks change.
// Days that land on a time the clocks skip or repeat use the offset from before
// the change, as in DateTime.Resolve.
func (d Duration) AddTo(t time.Time) time.Time {
	// Without days t must stay as it is: it may be the second of two repeated times.
	if d.Days != 0 {
		year, month, day := t.Date()
		hour, minute, second := t.Clock()
		civil := time.Date(year, month, day+d.Days, hour, minute, second, t.Nanosecond(), time.UTC)
		t = inLocation(civil, t.Location())
	}
	return t.Add(d.Exact)
}
