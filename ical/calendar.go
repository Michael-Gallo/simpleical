package ical

import (
	"cmp"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// parseCalendarProperty parses a single property line and sets its value in the provided vcalendar.
func parseCalendarProperty(propertyName string, value string, params map[string]string, calendar *model.Calendar) error {
	switch propertyName {
	case model.PropVersion:
		if err := checkVersion(value); err != nil {
			return err
		}
		return setOnceProperty(&calendar.Version, value, propertyName, "VCALENDAR")
	case model.PropProdID:
		return setOnceProperty(&calendar.ProdID, value, propertyName, "VCALENDAR")
	case model.PropCalscale:
		if err := checkCalscale(value); err != nil {
			return err
		}
		return setOnceProperty(&calendar.CalScale, value, propertyName, "VCALENDAR")
	case model.PropMethod:
		return setOnceProperty(&calendar.Method, value, propertyName, "VCALENDAR")
	default:
		appendExtensionProperty(&calendar.XProp, &calendar.IANAProp, propertyName, value, params)
		return nil
	}
}

// componentErrorFunc receives the result of validating the index-th component that
// state stands for. If it returns an error, validation stops with that error.
type componentErrorFunc func(state parserState, index int, err error) error

// validateCalendar checks required VCALENDAR properties and that at least one component was seen.
func validateCalendar(calendar *model.Calendar, sawComponent bool) error {
	if calendar.Version == "" {
		return icalerr.ErrMissingCalendarVersionProperty
	}
	if calendar.ProdID == "" {
		return icalerr.ErrMissingCalendarProdIDProperty
	}
	if !sawComponent {
		return icalerr.ErrMissingCalendarComponent
	}
	return nil
}

// validateEvents validates every event.
// It runs once the calendar is complete so a late METHOD (accepted as a compatibility tolerance) can
// still influence METHOD-dependent VEVENT rules such as DTSTART.
func validateEvents(calendar *model.Calendar, report componentErrorFunc) error {
	for i := range calendar.Events {
		if err := report(stateEvent, i, validateEvent(&calendar.Events[i], calendar.Method)); err != nil {
			return err
		}
	}
	return nil
}

// walkDates invokes fn for each DateTime in dates.
func walkDates(dates []model.DateTime, fn func(model.DateTime) error) error {
	for _, dt := range dates {
		if err := fn(dt); err != nil {
			return err
		}
	}
	return nil
}

// walkRDates invokes fn for each DateTime embedded in recurrence dates
// (DATE-TIME values and PERIOD start/end).
func walkRDates(rdates []model.RecurrenceDate, fn func(model.DateTime) error) error {
	for _, rd := range rdates {
		if rd.DateTime != nil {
			if err := fn(*rd.DateTime); err != nil {
				return err
			}
		}
		if rd.Period != nil {
			if err := fn(rd.Period.Start); err != nil {
				return err
			}
			if err := fn(rd.Period.End); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateCalendarTZIDs ensures VTIMEZONE TZIDs are unique and every LocalTZ
// DateTime references a defined VTIMEZONE.
func validateCalendarTZIDs(calendar *model.Calendar, report componentErrorFunc) error {
	tzids := make(map[string]struct{}, len(calendar.TimeZones))
	for i := range calendar.TimeZones {
		id := calendar.TimeZones[i].TimeZoneID
		if id == "" {
			continue // already reported by validateTimeZone
		}
		if _, exists := tzids[id]; exists {
			if err := report(stateTimezone, i, icalerr.ErrDuplicateTimezoneTZID); err != nil {
				return err
			}
		}
		tzids[id] = struct{}{}
	}

	check := func(dt model.DateTime) error {
		if dt.Form != model.DateTimeFormLocalTZ {
			return nil
		}
		if _, ok := tzids[dt.TZID]; !ok {
			return icalerr.ErrUnknownTZID
		}
		return nil
	}

	for i := range calendar.Events {
		e := &calendar.Events[i]
		err := cmp.Or(
			walkDates([]model.DateTime{e.DTStamp, e.Start, e.Created, e.LastModified, e.RecurrenceID, e.End}, check),
			walkDates(e.ExceptionDates, check),
			walkRDates(e.Rdate, check),
		)
		if err := report(stateEvent, i, err); err != nil {
			return err
		}
	}
	for i := range calendar.Todos {
		t := &calendar.Todos[i]
		err := cmp.Or(
			walkDates([]model.DateTime{t.DTStamp, t.Completed, t.Created, t.DTStart, t.Due, t.LastModified, t.RecurrenceID}, check),
			walkDates(t.ExceptionDates, check),
			walkRDates(t.Rdate, check),
		)
		if err := report(stateTodo, i, err); err != nil {
			return err
		}
	}
	for i := range calendar.Journals {
		j := &calendar.Journals[i]
		err := cmp.Or(
			walkDates([]model.DateTime{j.DTStamp, j.Created, j.DTStart, j.LastModified, j.RecurrenceID}, check),
			walkDates(j.ExceptionDates, check),
			walkRDates(j.Rdate, check),
		)
		if err := report(stateJournal, i, err); err != nil {
			return err
		}
	}
	for i := range calendar.FreeBusys {
		fb := &calendar.FreeBusys[i]
		err := walkDates([]model.DateTime{fb.DTStamp, fb.DTStart, fb.DTEnd}, check)
		if err := report(stateFreebusy, i, err); err != nil {
			return err
		}
	}
	return nil
}
