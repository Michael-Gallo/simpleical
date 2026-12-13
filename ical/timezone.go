package ical

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icaldur"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

const timezoneLocation = "TimeZone"

// wholeHourOffsets holds static constants for whole-hour UTC offsets (-1200..+1400)
// so common VTIMEZONE TZOFFSETFROM/TZOFFSETTO lines do not allocate strings.
var (
	posHourOffsets = [...]model.UTCOffset{
		"+0000", "+0100", "+0200", "+0300", "+0400",
		"+0500", "+0600", "+0700", "+0800", "+0900",
		"+1000", "+1100", "+1200", "+1300", "+1400",
	}
	negHourOffsets = [...]model.UTCOffset{
		"", "-0100", "-0200", "-0300", "-0400",
		"-0500", "-0600", "-0700", "-0800", "-0900",
		"-1000", "-1100", "-1200",
	}
)

// parseUTCOffsetBytes validates [+/-]HHMM[SS] from bytes and returns a static
// constant for common whole-hour offsets.
func parseUTCOffsetBytes(value []byte) (model.UTCOffset, error) {
	if err := icaldur.ValidateUTCOffsetBytes(value); err != nil {
		return "", err
	}
	if len(value) == 5 && value[3] == '0' && value[4] == '0' {
		hour := int(value[1]-'0')*10 + int(value[2]-'0')
		if value[0] == '+' && hour < len(posHourOffsets) {
			return posHourOffsets[hour], nil
		}
		if value[0] == '-' && hour > 0 && hour < len(negHourOffsets) {
			return negHourOffsets[hour], nil
		}
	}
	return model.UTCOffset(value), nil
}

// parseTimezoneProperty parses a single property line and adds it to the provided timezone.
func parseTimezoneProperty(id propID, propertyName string, value []byte, params paramList, timezone *model.TimeZone) error {
	switch id { //nolint:exhaustive // timezone handles its RFC 5545 properties; others delegate to parseExtensionProperty
	case propTZID:
		return setOnceProperty(&timezone.TimeZoneID, string(value), propertyName, timezoneLocation)
	case propLastModified:
		return setOnceUTCTimeBytes(&timezone.LastMod, value, params, id, propertyName, timezoneLocation)
	case propTZURL:
		parsedURL, err := parseURIBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&timezone.TimeZoneURL, parsedURL, propertyName, timezoneLocation)
	default:
		return parseExtensionProperty(&timezone.XProp, &timezone.IANAProp, id, propertyName, value, params)
	}
}

// parseTimeZonePropertySubComponent parses a single property line for STANDARD or DAYLIGHT sub-components.
func parseTimeZonePropertySubComponent(id propID, propertyName string, value []byte, params paramList, tzProp *model.TimeZoneProperty) error {
	switch id { //nolint:exhaustive // observance handles its RFC 5545 properties; others delegate to parseExtensionProperty
	case propTZOffsetFrom:
		offset, err := parseUTCOffsetBytes(value)
		if err != nil {
			return errParseComponent(timezoneLocation, propertyName, err)
		}
		return setOnceProperty(&tzProp.TimeZoneOffsetFrom, offset, propertyName, timezoneLocation)
	case propTZOffsetTo:
		offset, err := parseUTCOffsetBytes(value)
		if err != nil {
			return errParseComponent(timezoneLocation, propertyName, err)
		}
		return setOnceProperty(&tzProp.TimeZoneOffsetTo, offset, propertyName, timezoneLocation)
	case propDTStart:
		parsedTime, err := parseTimezoneLocalTimeBytes(value, propertyName, params)
		if err != nil {
			return err
		}
		if !tzProp.DTStart.IsZero() {
			return errDuplicateProperty(propertyName, timezoneLocation)
		}
		tzProp.DTStart = parsedTime
		return nil
	case propComment:
		return appendTextBytes(&tzProp.Comment, value, params)
	case propRDate:
		dates := slices.Grow(tzProp.Rdate, bytes.Count(value, []byte{','})+1) // set only once every value is valid
		rest := value
		for {
			part, after, more := bytes.Cut(rest, []byte{','})
			parsedTime, err := parseTimezoneLocalTimeBytes(part, propertyName, params)
			if err != nil {
				return err
			}
			dates = append(dates, parsedTime)
			if !more {
				break
			}
			rest = after
		}
		tzProp.Rdate = dates
	case propTZName:
		return appendTextBytes(&tzProp.TimeZoneName, value, params)
	case propRRule:
		rule, err := rrule.ParseRRule(string(value))
		if err != nil {
			return fmt.Errorf("%w: %s", icalerr.ErrInvalidTimezoneProperty, err.Error())
		}
		return setOnceProperty(&tzProp.RRule, rule, propertyName, timezoneLocation)
	case propExDate:
		// Section 3.8.5.1 permits EXDATE here. Keep it as raw data
		// because TimeZoneProperty has no dedicated field.
		appendExtensionProperty(&tzProp.XProp, &tzProp.IANAProp, id, propertyName, value, params)
	default:
		return parseExtensionProperty(&tzProp.XProp, &tzProp.IANAProp, id, propertyName, value, params)
	}
	return nil
}

// parseTimezoneLocalTimeBytes parses DTSTART/RDATE values for STANDARD/DAYLIGHT.
// RFC 5545 requires these to be local wall-time values (no trailing "Z").
func parseTimezoneLocalTimeBytes(value []byte, propertyName string, params paramList) (model.DateTime, error) {
	if len(params) > 0 {
		if _, ok := params.get(model.ParamTZID); ok {
			return model.DateTime{}, icalerr.ErrTimezoneLocalTimeRequired
		}
		if kind, ok := params.get(model.ParamValue); ok && kind != valueTypeDateTime && !strings.EqualFold(kind, valueTypeDateTime) {
			return model.DateTime{}, icalerr.ErrTimezoneLocalTimeRequired
		}
	}
	temporal, err := icaldur.ParseTemporalDateTimeBytes(value)
	if err != nil {
		return model.DateTime{}, errParseComponent(timezoneLocation, propertyName, err)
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
