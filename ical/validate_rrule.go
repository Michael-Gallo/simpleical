package ical

import (
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

// validateUntil ensures that a rule's UNTIL has the form RFC 5545 section 3.3.10
// requires for the DTSTART it accompanies. It accepts anything when the rule, its
// UNTIL or DTSTART (a zero form) is absent.
func validateUntil(rule *rrule.RRule, dtstart model.DateTimeForm) error {
	if rule == nil || rule.Until == nil {
		return nil
	}
	var want rrule.UntilForm
	switch dtstart {
	case model.DateTimeFormDate:
		want = rrule.UntilFormDate
	case model.DateTimeFormFloating:
		// The published RFC also says any DATE-TIME UNTIL must be UTC, but verified
		// erratum 4414 deletes that sentence, so floating needs floating.
		want = rrule.UntilFormFloating
	case model.DateTimeFormUTC, model.DateTimeFormLocalTZ:
		want = rrule.UntilFormUTC
	default:
		return nil
	}
	if rule.Until.Form != want {
		return icalerr.ErrUntilDTStartMismatch
	}
	return nil
}
