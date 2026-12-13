package ical

import (
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

// validateRecurrence applies DTSTART-dependent rules after all properties
// have been read. For STANDARD and DAYLIGHT the caller supplies UTC because
// their UNTIL must be UTC even though their DTSTART is local.
func validateRecurrence(rule *rrule.RRule, dtstart model.DateTimeForm) error {
	if rule == nil {
		return nil
	}
	if dtstart == 0 {
		return icalerr.ErrRRuleRequiresDTStart
	}
	if dtstart == model.DateTimeFormDate {
		// RFC 5545 section 3.3.10 requires readers to ignore these parts.
		rule.ByHour, rule.ByMinute, rule.BySecond = nil, nil, nil
	}
	if rule.Until == nil {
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
