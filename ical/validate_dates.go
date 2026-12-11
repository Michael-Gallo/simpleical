package ical

import (
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// validateStartEnd checks DTEND or DUE against DTSTART (RFC 5545 3.8.2.2,
// 3.8.2.3). It does nothing unless both are present.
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
	// Times in different zones cannot be ordered without timezone data.
	// The RFC says the end MUST be later, but zero-length events are common in
	// real calendars, so an end equal to the start is accepted.
	if start.Form == end.Form && start.TZID == end.TZID && end.Time.Before(start.Time) {
		return icalerr.ErrEndBeforeStart
	}
	return nil
}

// validateRecurrenceIDs checks that each RECURRENCE-ID has the value type of the
// DTSTART of the recurring component it overrides (RFC 5545 3.8.4.4): the one in
// components with the same UID and no RECURRENCE-ID. The override's own DTSTART
// may differ, as when one day of an all-day series becomes a timed meeting.
func validateRecurrenceIDs[T any](components []T, state parserState, report componentErrorFunc, fields func(*T) (uid string, start, recurrenceID model.DateTime)) error {
	var startIsDate map[string]bool // by UID; built only if there is an override
	for i := range components {
		uid, _, recurrenceID := fields(&components[i])
		if recurrenceID.IsZero() {
			continue
		}
		if startIsDate == nil {
			startIsDate = make(map[string]bool)
			for j := range components {
				uid, start, recurrenceID := fields(&components[j])
				if recurrenceID.IsZero() && !start.IsZero() {
					startIsDate[uid] = start.IsDate()
				}
			}
		}
		if isDate, ok := startIsDate[uid]; ok && isDate != recurrenceID.IsDate() {
			if err := report(state, i, icalerr.ErrMismatchedRecurrenceIDType); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateCalendarRecurrenceIDs applies validateRecurrenceIDs to every component
// type that allows RECURRENCE-ID.
func validateCalendarRecurrenceIDs(calendar *model.Calendar, report componentErrorFunc) error {
	if err := validateRecurrenceIDs(calendar.Events, stateEvent, report, func(e *model.Event) (uid string, start, recurrenceID model.DateTime) {
		return e.UID, e.Start, e.RecurrenceID
	}); err != nil {
		return err
	}
	if err := validateRecurrenceIDs(calendar.Todos, stateTodo, report, func(t *model.Todo) (uid string, start, recurrenceID model.DateTime) {
		return t.UID, t.DTStart, t.RecurrenceID
	}); err != nil {
		return err
	}
	return validateRecurrenceIDs(calendar.Journals, stateJournal, report, func(j *model.Journal) (uid string, start, recurrenceID model.DateTime) {
		return j.UID, j.DTStart, j.RecurrenceID
	})
}
