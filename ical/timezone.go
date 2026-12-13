package ical

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icaldur"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

const timezoneLocation = "TimeZone"

// parseTimezoneProperty parses a single property line and adds it to the provided timezone.
func parseTimezoneProperty(propertyName string, value string, params map[string]string, currentState parserState, timezone *model.TimeZone) error {
	// Handle sub-components (STANDARD and DAYLIGHT)
	if currentState == stateStandard || currentState == stateDaylight {
		var tzProp *model.TimeZoneProperty
		if currentState == stateStandard {
			tzProp = &timezone.Standard[len(timezone.Standard)-1]
		} else {
			tzProp = &timezone.Daylight[len(timezone.Daylight)-1]
		}
		return parseTimeZonePropertySubComponent(propertyName, value, params, tzProp)
	}

	// Handle timezone-level properties
	switch propertyName {
	case model.PropTZID:
		return setOnceProperty(&timezone.TimeZoneID, value, propertyName, timezoneLocation)
	case model.PropLastModified:
		return setOnceUTCTimePropertyWithParams(&timezone.LastMod, value, params, propertyName, timezoneLocation)
	case model.PropTZURL:
		parsedURL, err := url.Parse(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&timezone.TimeZoneURL, parsedURL, propertyName, timezoneLocation)
	default:
		return parseExtensionProperty(&timezone.XProp, &timezone.IANAProp, propertyName, value, params)
	}
}

// parseTimeZonePropertySubComponent parses a single property line for STANDARD or DAYLIGHT sub-components.
func parseTimeZonePropertySubComponent(propertyName string, value string, params map[string]string, tzProp *model.TimeZoneProperty) error {
	switch propertyName {
	case model.PropTZOffsetFrom:
		offset, err := icaldur.ParseUTCOffset(value)
		if err != nil {
			return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, timezoneLocation, propertyName, err)
		}
		return setOnceProperty(&tzProp.TimeZoneOffsetFrom, model.UTCOffset(offset), propertyName, timezoneLocation)
	case model.PropTZOffsetTo:
		offset, err := icaldur.ParseUTCOffset(value)
		if err != nil {
			return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, timezoneLocation, propertyName, err)
		}
		return setOnceProperty(&tzProp.TimeZoneOffsetTo, model.UTCOffset(offset), propertyName, timezoneLocation)
	case model.PropDTStart:
		parsedTime, err := parseTimezoneLocalTime(value, propertyName, params)
		if err != nil {
			return err
		}
		return setOnceProperty(&tzProp.DTStart, parsedTime, propertyName, timezoneLocation)
	case model.PropComment:
		return appendTextProperty(&tzProp.Comment, value, params)
	case model.PropRDate:
		dates := tzProp.Rdate // set only once every value is known to be valid
		for part := range strings.SplitSeq(value, ",") {
			parsedTime, err := parseTimezoneLocalTime(part, propertyName, params)
			if err != nil {
				return err
			}
			dates = append(dates, parsedTime)
		}
		tzProp.Rdate = dates
	case model.PropTZName:
		return appendTextProperty(&tzProp.TimeZoneName, value, params)
	case model.PropRRule:
		rule, err := rrule.ParseRRule(value)
		if err != nil {
			return fmt.Errorf("%w: %s", icalerr.ErrInvalidTimezoneProperty, err.Error())
		}
		return setOnceProperty(&tzProp.RRule, rule, propertyName, timezoneLocation)
	case model.PropExDate:
		// Section 3.8.5.1 permits EXDATE here. Keep it as raw data
		// because TimeZoneProperty has no dedicated field.
		appendExtensionProperty(&tzProp.XProp, &tzProp.IANAProp, propertyName, value, params)
	default:
		return parseExtensionProperty(&tzProp.XProp, &tzProp.IANAProp, propertyName, value, params)
	}
	return nil
}

// parseTimezoneLocalTime parses DTSTART/RDATE values for STANDARD/DAYLIGHT.
// RFC 5545 requires these to be local wall-time values (no trailing "Z").
func parseTimezoneLocalTime(value, propertyName string, params map[string]string) (model.DateTime, error) {
	if _, ok := params[model.ParamTZID]; ok {
		return model.DateTime{}, icalerr.ErrTimezoneLocalTimeRequired
	}
	if kind, ok := params[model.ParamValue]; ok && !strings.EqualFold(kind, "DATE-TIME") {
		return model.DateTime{}, icalerr.ErrTimezoneLocalTimeRequired
	}
	temporal, err := icaldur.ParseTemporalDateTime(value)
	if err != nil {
		return model.DateTime{}, fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, timezoneLocation, propertyName, err)
	}
	if temporal.Form == icaldur.FormUTC {
		return model.DateTime{}, icalerr.ErrTimezoneLocalTimeRequired
	}
	return model.DateTime{Form: model.DateTimeFormFloating, Time: temporal.Time}, nil
}

// validateTimeZone ensures that all required values are present for a timezone.
func validateTimeZone(timezone *model.TimeZone) error {
	if timezone.TimeZoneID == "" {
		return icalerr.ErrMissingTimezoneTZIDProperty
	}
	if len(timezone.Standard) == 0 && len(timezone.Daylight) == 0 {
		return icalerr.ErrMissingTimezoneObservance
	}
	return nil
}

// validateObservance ensures required STANDARD/DAYLIGHT properties are present.
func validateObservance(tzProp *model.TimeZoneProperty) error {
	if tzProp.DTStart.IsZero() {
		return icalerr.ErrMissingObservanceDTStart
	}
	if tzProp.TimeZoneOffsetFrom == "" {
		return icalerr.ErrMissingObservanceOffsetFrom
	}
	if tzProp.TimeZoneOffsetTo == "" {
		return icalerr.ErrMissingObservanceOffsetTo
	}
	// DTSTART is local time here, but UNTIL must always be UTC.
	return validateRecurrence(tzProp.RRule, model.DateTimeFormUTC)
}
