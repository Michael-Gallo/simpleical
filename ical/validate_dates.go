package ical

import (
	"time"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// validateStartEnd checks DTEND or DUE against DTSTART (RFC 5545 3.8.2.2,
// 3.8.2.3). It does nothing unless both are present. Times in different zones,
// or out of clock order in one zone, need the calendar's VTIMEZONEs, so
// validateCalendarEndOrder orders those.
func validateStartEnd(start, end model.DateTime) error {
	if start.IsZero() || end.IsZero() {
		return nil
	}
	if start.IsDate() != end.IsDate() {
		return icalerr.ErrMismatchedDateValueTypes
	}
	// UTC and TZID times may be mixed; only floating time must match.
	if (start.Form == model.DateTimeFormFloating) != (end.Form == model.DateTimeFormFloating) {
		return icalerr.ErrMismatchedFloatingTime
	}
	if start.Form != end.Form || start.TZID != end.TZID || end.Time.After(start.Time) {
		return nil
	}
	if start.Form != model.DateTimeFormLocalTZ || end.Time.Equal(start.Time) {
		return icalerr.ErrEndBeforeStart
	}
	return nil
}

// offsetRange is the lowest and highest UTC offset, in seconds, that a
// VTIMEZONE uses.
type offsetRange struct{ lowest, highest int }

// calendarOffsetRanges returns the offsetRange of each VTIMEZONE by TZID. The
// offset in effect at any local time is one of the zone's TZOFFSETFROM or
// TZOFFSETTO values. A TZID defined twice gets the range of both.
func calendarOffsetRanges(timeZones []model.TimeZone) map[string]offsetRange {
	ranges := make(map[string]offsetRange, len(timeZones))
	for i := range timeZones {
		zone := &timeZones[i]
		r, seen := ranges[zone.TimeZoneID]
		update := func(offset model.UTCOffset) {
			seconds, ok := utcOffsetSeconds(offset)
			if !ok {
				return
			}
			if !seen {
				r = offsetRange{seconds, seconds}
				seen = true
				return
			}
			r.lowest = min(r.lowest, seconds)
			r.highest = max(r.highest, seconds)
		}
		for j := range zone.Standard {
			update(zone.Standard[j].TimeZoneOffsetFrom)
			update(zone.Standard[j].TimeZoneOffsetTo)
		}
		for j := range zone.Daylight {
			update(zone.Daylight[j].TimeZoneOffsetFrom)
			update(zone.Daylight[j].TimeZoneOffsetTo)
		}
		if seen {
			ranges[zone.TimeZoneID] = r
		}
	}
	return ranges
}

// utcOffsetSeconds converts a validated UTC-OFFSET such as "-0500" or
// "+053000" to seconds east of UTC. It reports false for an empty offset.
func utcOffsetSeconds(offset model.UTCOffset) (int, bool) {
	if len(offset) != 5 && len(offset) != 7 {
		return 0, false
	}
	digits := func(i int) int { return int(offset[i]-'0')*10 + int(offset[i+1]-'0') }
	seconds := digits(1)*3600 + digits(3)*60
	if len(offset) == 7 {
		seconds += digits(5)
	}
	if offset[0] == '-' {
		seconds = -seconds
	}
	return seconds, true
}

// instantRange returns the earliest and latest UTC instant a UTC or TZID
// DATE-TIME can be. It reports false for other forms and for a TZID without
// offsets.
func instantRange(dt model.DateTime, ranges map[string]offsetRange) (earliest, latest time.Time, ok bool) {
	switch dt.Form {
	case model.DateTimeFormUTC:
		return dt.Time, dt.Time, true
	case model.DateTimeFormLocalTZ:
		r, found := ranges[dt.TZID]
		if !found {
			return time.Time{}, time.Time{}, false
		}
		earliest = dt.Time.Add(-time.Duration(r.highest) * time.Second)
		latest = dt.Time.Add(-time.Duration(r.lowest) * time.Second)
		return earliest, latest, true
	case model.DateTimeFormDate, model.DateTimeFormFloating:
	}
	return time.Time{}, time.Time{}, false
}

// endNotLaterAcrossZones reports whether an end in a different zone from its
// start is certainly not later than it. Where the possible instants overlap,
// the order depends on daylight saving rules and is not checked.
func endNotLaterAcrossZones(start, end model.DateTime, ranges map[string]offsetRange) bool {
	startEarliest, _, startOK := instantRange(start, ranges)
	_, endLatest, endOK := instantRange(end, ranges)
	return startOK && endOK && !endLatest.After(startEarliest)
}

// validateCalendarEndOrder checks that DTEND and DUE are later than DTSTART
// when either has a TZID (RFC 5545 3.8.2.2, 3.8.2.3), using the calendar's
// VTIMEZONEs. validateStartEnd has already compared the other forms.
func validateCalendarEndOrder(calendar *model.Calendar, report componentErrorFunc) error {
	var ranges map[string]offsetRange // built only if there is a pair to check
	order := newLocalOrder(calendar.TimeZones)
	check := func(state parserState, index int, start, end *model.DateTime) error {
		if start.IsZero() || end.IsZero() {
			return nil
		}
		if start.Form == end.Form && start.TZID == end.TZID {
			// validateStartEnd has already reported equal times.
			if start.Form == model.DateTimeFormLocalTZ && order.elapsed(start, end) <= 0 && !end.Time.Equal(start.Time) {
				return report(state, index, icalerr.ErrEndBeforeStart)
			}
			return nil
		}
		if ranges == nil {
			ranges = calendarOffsetRanges(calendar.TimeZones)
		}
		if endNotLaterAcrossZones(*start, *end, ranges) {
			return report(state, index, icalerr.ErrEndBeforeStart)
		}
		return nil
	}
	for i := range calendar.Events {
		if err := check(stateEvent, i, &calendar.Events[i].Start, &calendar.Events[i].End); err != nil {
			return err
		}
	}
	for i := range calendar.Todos {
		if err := check(stateTodo, i, &calendar.Todos[i].DTStart, &calendar.Todos[i].Due); err != nil {
			return err
		}
	}
	return nil
}

// validateRecurrenceIDs checks each RECURRENCE-ID against the DTSTART of the
// recurring component it overrides (RFC 5545 3.8.4.4): the one in components
// with the same UID and no RECURRENCE-ID. Both must be DATE or both DATE-TIME,
// and floating if and only if the other is. The override's own DTSTART may
// differ, as when one day of an all-day series becomes a timed meeting.
func validateRecurrenceIDs[T any](components []T, state parserState, report componentErrorFunc, fields func(*T) (uid string, start, recurrenceID *model.DateTime)) error {
	var startForm map[string]model.DateTimeForm // by UID; built only if there is an override
	for i := range components {
		uid, _, recurrenceID := fields(&components[i])
		if recurrenceID.IsZero() {
			continue
		}
		if startForm == nil {
			startForm = make(map[string]model.DateTimeForm)
			for j := range components {
				uid, start, recurrenceID := fields(&components[j])
				if recurrenceID.IsZero() && !start.IsZero() {
					startForm[uid] = start.Form
				}
			}
		}
		form, ok := startForm[uid]
		if !ok {
			continue
		}
		var err error
		switch {
		case (form == model.DateTimeFormDate) != recurrenceID.IsDate():
			err = icalerr.ErrMismatchedRecurrenceIDType
		case (form == model.DateTimeFormFloating) != (recurrenceID.Form == model.DateTimeFormFloating):
			err = icalerr.ErrRecurrenceIDFloatingMismatch
		}
		if err := report(state, i, err); err != nil {
			return err
		}
	}
	return nil
}

// validateCalendarRecurrenceIDs applies validateRecurrenceIDs to every component
// type that allows RECURRENCE-ID.
func validateCalendarRecurrenceIDs(calendar *model.Calendar, report componentErrorFunc) error {
	if err := validateRecurrenceIDs(calendar.Events, stateEvent, report, func(e *model.Event) (uid string, start, recurrenceID *model.DateTime) {
		return e.UID, &e.Start, &e.RecurrenceID
	}); err != nil {
		return err
	}
	if err := validateRecurrenceIDs(calendar.Todos, stateTodo, report, func(t *model.Todo) (uid string, start, recurrenceID *model.DateTime) {
		return t.UID, &t.DTStart, &t.RecurrenceID
	}); err != nil {
		return err
	}
	return validateRecurrenceIDs(calendar.Journals, stateJournal, report, func(j *model.Journal) (uid string, start, recurrenceID *model.DateTime) {
		return j.UID, &j.DTStart, &j.RecurrenceID
	})
}
