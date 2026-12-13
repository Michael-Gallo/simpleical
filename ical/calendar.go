package ical

import (
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// parseCalendarProperty parses a single property line and sets its value in the provided vcalendar.
func parseCalendarProperty(id propID, propertyName string, value []byte, params paramList, calendar *model.Calendar) error {
	switch id { //nolint:exhaustive // calendar only handles envelope properties; others delegate to parseExtensionProperty
	case propVersion:
		version, err := parseVersionBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&calendar.Version, version, propertyName, calendarLocation)
	case propProdID:
		return setOnceProperty(&calendar.ProdID, string(value), propertyName, calendarLocation)
	case propCalscale:
		calscale, err := parseCalscaleBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&calendar.CalScale, calscale, propertyName, calendarLocation)
	case propMethod:
		return setOnceProperty(&calendar.Method, internMethodBytes(value), propertyName, calendarLocation)
	default:
		return parseExtensionProperty(&calendar.XProp, &calendar.IANAProp, id, propertyName, value, params)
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

// tzidChecker reports whether a DateTime with DateTimeFormLocalTZ references a
// defined VTIMEZONE in the calendar, avoiding map creation for 0 or 1 timezones.
type tzidChecker struct {
	single string
	set    map[string]struct{}
}

// check validates one DateTime by pointer to avoid copying 48-byte values.
func (c *tzidChecker) check(dt *model.DateTime) error {
	if dt.Form != model.DateTimeFormLocalTZ {
		return nil
	}
	if c.set != nil {
		if _, ok := c.set[dt.TZID]; !ok {
			return icalerr.ErrUnknownTZID
		}
		return nil
	}
	if c.single == "" || dt.TZID != c.single {
		return icalerr.ErrUnknownTZID
	}
	return nil
}

// checkSlice validates every DateTime in dates, short-circuiting on the first error.
func (c *tzidChecker) checkSlice(dates []model.DateTime) error {
	for i := range dates {
		if err := c.check(&dates[i]); err != nil {
			return err
		}
	}
	return nil
}

// checkRDates validates every DateTime embedded in recurrence dates.
func (c *tzidChecker) checkRDates(rdates []model.RecurrenceDate) error {
	for i := range rdates {
		rd := &rdates[i]
		if rd.DateTime != nil {
			if err := c.check(rd.DateTime); err != nil {
				return err
			}
		}
		if rd.Period != nil {
			if err := c.check(&rd.Period.Start); err != nil {
				return err
			}
			if err := c.check(&rd.Period.End); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateCalendarTZIDs ensures VTIMEZONE TZIDs are unique and every LocalTZ
// DateTime references a defined VTIMEZONE.
func validateCalendarTZIDs(calendar *model.Calendar, sawLocalTZ bool, report componentErrorFunc) error {
	var checker tzidChecker
	switch len(calendar.TimeZones) {
	case 0:
		// No VTIMEZONE definitions.
	case 1:
		checker.single = calendar.TimeZones[0].TimeZoneID
	default:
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
		checker.set = tzids
	}

	if !sawLocalTZ {
		return nil
	}

	for i := range calendar.Events {
		e := &calendar.Events[i]
		err := checker.check(&e.Start)
		if err == nil {
			err = checker.check(&e.End)
		}
		if err == nil {
			err = checker.check(&e.RecurrenceID)
		}
		if err == nil && len(e.ExceptionDates) > 0 {
			err = checker.checkSlice(e.ExceptionDates)
		}
		if err == nil && len(e.Rdate) > 0 {
			err = checker.checkRDates(e.Rdate)
		}
		if err := report(stateEvent, i, err); err != nil {
			return err
		}
	}
	for i := range calendar.Todos {
		t := &calendar.Todos[i]
		err := checker.check(&t.DTStart)
		if err == nil {
			err = checker.check(&t.Due)
		}
		if err == nil {
			err = checker.check(&t.RecurrenceID)
		}
		if err == nil && len(t.ExceptionDates) > 0 {
			err = checker.checkSlice(t.ExceptionDates)
		}
		if err == nil && len(t.Rdate) > 0 {
			err = checker.checkRDates(t.Rdate)
		}
		if err := report(stateTodo, i, err); err != nil {
			return err
		}
	}
	for i := range calendar.Journals {
		j := &calendar.Journals[i]
		err := checker.check(&j.DTStart)
		if err == nil {
			err = checker.check(&j.RecurrenceID)
		}
		if err == nil && len(j.ExceptionDates) > 0 {
			err = checker.checkSlice(j.ExceptionDates)
		}
		if err == nil && len(j.Rdate) > 0 {
			err = checker.checkRDates(j.Rdate)
		}
		if err := report(stateJournal, i, err); err != nil {
			return err
		}
	}
	for i := range calendar.FreeBusys {
		fb := &calendar.FreeBusys[i]
		err := checker.check(&fb.DTStart)
		if err == nil {
			err = checker.check(&fb.DTEnd)
		}
		if err := report(stateFreebusy, i, err); err != nil {
			return err
		}
	}
	return nil
}
