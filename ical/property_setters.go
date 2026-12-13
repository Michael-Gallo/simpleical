package ical

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icaldur"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// setOnceProperty ensures that set-once properties have consistent error handling
func setOnceProperty[T comparable](field *T, value T, propertyName string, componentType string) error {
	var zero T
	if *field != zero {
		return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, componentType)
	}
	*field = value
	return nil
}

// setOnceUID decodes the same TEXT escapes as RELATED-TO before storing a UID.
func setOnceUID(field *string, value, componentType string) error {
	uid, err := unescapeText(value)
	if err != nil {
		return err
	}
	return setOnceProperty(field, uid, model.PropUID, componentType)
}

// parseInteger parses an INTEGER value (RFC 5545 section 3.3.8): an optional sign
// followed by digits, from -2147483648 to 2147483647.
func parseInteger(value, propertyName string, componentType string) (int, error) {
	intValue, err := strconv.ParseInt(value, 10, 32)
	if errors.Is(err, strconv.ErrRange) {
		return 0, fmt.Errorf("%w: %s property %s in iCal", icalerr.ErrIntegerOutOfRange, componentType, propertyName)
	}
	if err != nil {
		return 0, fmt.Errorf("%w: %s property %s in iCal", icalerr.ErrParseErrorInComponent, componentType, propertyName)
	}
	return int(intValue), nil
}

// setOnceIntProperty sets an INTEGER field only if it hasn't been set before.
func setOnceIntProperty(field *int, value, propertyName string, componentType string) error {
	intValue, err := parseInteger(value, propertyName, componentType)
	if err != nil {
		return err
	}
	return setOnceProperty(field, intValue, propertyName, componentType)
}

// setOnceIntPtrProperty sets an INTEGER *int field, distinguishing absent from explicitly zero.
func setOnceIntPtrProperty(field **int, value, propertyName string, componentType string) error {
	if *field != nil {
		return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, componentType)
	}
	intValue, err := parseInteger(value, propertyName, componentType)
	if err != nil {
		return err
	}
	*field = &intValue
	return nil
}

// setOnceBoundedInt parses an int, enforces [lo, hi], then setOnceProperty.
func setOnceBoundedInt(field *int, value string, lo, hi int, rangeErr error, propertyName, componentType string) error {
	intValue, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("%w: %s property %s in iCal", icalerr.ErrParseErrorInComponent, componentType, propertyName)
	}
	if intValue < lo || intValue > hi {
		return rangeErr
	}
	return setOnceProperty(field, intValue, propertyName, componentType)
}

const recurrenceIDRangeThisAndFuture = "THISANDFUTURE"

// parseRecurrenceIDRange validates the RANGE parameter on RECURRENCE-ID.
// Only an omitted value or THISANDFUTURE is allowed (RFC 5545 §3.2.13).
func parseRecurrenceIDRange(params map[string]string) (string, error) {
	r := strings.ToUpper(params[model.ParamRange])
	if r == "" || r == recurrenceIDRangeThisAndFuture {
		return r, nil
	}
	return "", fmt.Errorf("%w: RANGE %s", icalerr.ErrInvalidEnumValue, r)
}

// dateValueAllowed reports whether propertyName may carry VALUE=DATE.
func dateValueAllowed(propertyName string) bool {
	switch propertyName {
	case model.PropDTStart,
		model.PropDTEnd,
		model.PropDue,
		model.PropRecurrenceID,
		model.PropExDate,
		model.PropRDate:
		return true
	default:
		return false
	}
}

// parseDateTimeValue accepts DATE only where the property explicitly permits it.
func parseDateTimeValue(value string, params map[string]string, propertyName string) (model.DateTime, error) {
	valueType, explicit := params[model.ParamValue]
	if explicit && !strings.EqualFold(valueType, "DATE-TIME") &&
		(!dateValueAllowed(propertyName) || !strings.EqualFold(valueType, "DATE")) {
		return model.DateTime{}, fmt.Errorf("%w: VALUE=%q on %s", icalerr.ErrInvalidPropertyLine, valueType, propertyName)
	}
	return parseTemporalWithTZID(value, valueType, params[model.ParamTZID])
}

// parseTemporalWithTZID applies TZID to a date or a DATE-TIME, including a
// PERIOD endpoint whose enclosing VALUE parameter describes the whole period.
func parseTemporalWithTZID(value, valueType, tzid string) (model.DateTime, error) {
	temporal, err := icaldur.ParseTemporal(value, valueType)
	if err != nil {
		return model.DateTime{}, err
	}
	if tzid != "" && (temporal.Form == icaldur.FormUTC || temporal.Form == icaldur.FormDate) {
		// RFC 5545 3.2.19: TZID MUST NOT be applied to DATE or UTC DATE-TIME.
		return model.DateTime{}, icaldur.ErrTZIDWithUTC
	}
	switch temporal.Form {
	case icaldur.FormDate:
		return model.DateTime{Form: model.DateTimeFormDate, Time: temporal.Time}, nil
	case icaldur.FormUTC:
		return model.DateTime{Form: model.DateTimeFormUTC, Time: temporal.Time}, nil
	case icaldur.FormFloating:
		if tzid != "" {
			return model.DateTime{Form: model.DateTimeFormLocalTZ, Time: temporal.Time, TZID: tzid}, nil
		}
		return model.DateTime{Form: model.DateTimeFormFloating, Time: temporal.Time}, nil
	}
	return model.DateTime{}, icalerr.ErrParseErrorInComponent
}

// parseUTCDateTimeValue parses a DATE-TIME and requires UTC form (trailing Z).
func parseUTCDateTimeValue(value string, params map[string]string, propertyName string) (model.DateTime, error) {
	dt, err := parseDateTimeValue(value, params, propertyName)
	if err != nil {
		return model.DateTime{}, err
	}
	if dt.Form != model.DateTimeFormUTC {
		return model.DateTime{}, icalerr.ErrUTCValueRequired
	}
	return dt, nil
}

// setOnceTimePropertyWithParams sets a DateTime field only if it hasn't been set before.
func setOnceTimePropertyWithParams(field *model.DateTime, value string, params map[string]string, propertyName string, componentType string) error {
	parsed, err := parseDateTimeValue(value, params, propertyName)
	if err != nil {
		return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
	}
	return setOnceProperty(field, parsed, propertyName, componentType)
}

// setOnceUTCTimePropertyWithParams sets a UTC-only DateTime field.
func setOnceUTCTimePropertyWithParams(field *model.DateTime, value string, params map[string]string, propertyName string, componentType string) error {
	parsed, err := parseUTCDateTimeValue(value, params, propertyName)
	if err != nil {
		return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
	}
	return setOnceProperty(field, parsed, propertyName, componentType)
}

// parseDuration parses a DURATION value.
func parseDuration(value string) (model.Duration, error) {
	days, exact, err := icaldur.ParseICalDuration(value)
	return model.Duration{Days: days, Exact: exact}, err
}

// isPositiveDuration reports whether d is above zero. Both parts share a sign.
func isPositiveDuration(d model.Duration) bool {
	return d.Days > 0 || d.Exact > 0
}

// setOncePositiveDurationProperty requires a positive duration.
func setOncePositiveDurationProperty(field *model.Duration, value, propertyName string, componentType string) error {
	duration, err := parseDuration(value)
	if err != nil {
		return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
	}
	if !isPositiveDuration(duration) {
		return icalerr.ErrPositiveDurationRequired
	}
	return setOnceProperty(field, duration, propertyName, componentType)
}

// appendTimePropertyWithParams parses one DATE/DATE-TIME and appends it to field.
func appendTimePropertyWithParams(field *[]model.DateTime, value string, params map[string]string, propertyName string, componentType string) error {
	parsed, err := parseDateTimeValue(value, params, propertyName)
	if err != nil {
		return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
	}
	*field = append(*field, parsed)
	return nil
}

// appendCommaSeparatedTimePropertyWithParams appends each comma-separated DATE/DATE-TIME value.
func appendCommaSeparatedTimePropertyWithParams(field *[]model.DateTime, value string, params map[string]string, propertyName string, componentType string) error {
	times := *field // set field only once every value is known to be valid
	for part := range strings.SplitSeq(value, ",") {
		if err := appendTimePropertyWithParams(&times, part, params, propertyName, componentType); err != nil {
			return err
		}
	}
	*field = times
	return nil
}

// setOtherParam stores a parameter that has no field of its own. It allocates
// the map on first use, since params is reused across lines and cannot be kept.
func setOtherParam(otherParams *map[string]string, name, value string) {
	if *otherParams == nil {
		*otherParams = make(map[string]string)
	}
	(*otherParams)[name] = value
}

// parseTextValue unescapes TEXT and captures its parameters.
func parseTextValue(value string, params map[string]string) (model.TextValue, error) {
	unescaped, err := unescapeText(value)
	if err != nil {
		return model.TextValue{}, err
	}
	tv := model.TextValue{Value: unescaped}
	for name, param := range params {
		switch name {
		case model.ParamLanguage:
			tv.Language = param
		case model.ParamAltrep:
			tv.Altrep = param
		default:
			setOtherParam(&tv.OtherParams, name, param)
		}
	}
	return tv, nil
}

// setOnceTextProperty parses TEXT and sets field only if it has not been set.
func setOnceTextProperty(field *model.TextValue, value string, params map[string]string, propertyName string, componentType string) error {
	tv, err := parseTextValue(value, params)
	if err != nil {
		return err
	}
	// TextValue is not comparable, so setOnceProperty cannot be used.
	if field.Value != "" || field.Language != "" || field.Altrep != "" || field.OtherParams != nil {
		return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, componentType)
	}
	*field = tv
	return nil
}

// appendTextProperty parses TEXT and appends it to a multi-valued property.
func appendTextProperty(field *[]model.TextValue, value string, params map[string]string) error {
	tv, err := parseTextValue(value, params)
	if err != nil {
		return err
	}
	*field = append(*field, tv)
	return nil
}

// appendTextListProperty splits an unescaped-comma TEXT list and appends the parts.
func appendTextListProperty(field *[]string, value string) error {
	parts, err := splitUnescapedComma(value)
	if err != nil {
		return err
	}
	*field = append(*field, parts...)
	return nil
}

// appendRelatedToProperty parses RELATED-TO and appends the value and its parameters.
func appendRelatedToProperty(field *[]model.RelatedToValue, value string, params map[string]string) error {
	unescaped, err := unescapeText(value)
	if err != nil {
		return err
	}
	related := model.RelatedToValue{Value: unescaped}
	for name, param := range params {
		if name == model.ParamRelType {
			related.RelType = param
		} else {
			setOtherParam(&related.OtherParams, name, param)
		}
	}
	*field = append(*field, related)
	return nil
}

// appendRDateProperty appends RDATE DATE/DATE-TIME or PERIOD values to field.
func appendRDateProperty(field *[]model.RecurrenceDate, value string, params map[string]string, propertyName string, componentType string) error {
	dates := *field // set field only once every value is known to be valid
	if strings.EqualFold(params[model.ParamValue], "PERIOD") {
		for part := range strings.SplitSeq(value, ",") {
			period, err := parsePeriod(part, params, propertyName)
			if err != nil {
				return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
			}
			p := period
			dates = append(dates, model.RecurrenceDate{Period: &p})
		}
		*field = dates
		return nil
	}
	for part := range strings.SplitSeq(value, ",") {
		dt, err := parseDateTimeValue(part, params, propertyName)
		if err != nil {
			return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
		}
		d := dt
		dates = append(dates, model.RecurrenceDate{DateTime: &d})
	}
	*field = dates
	return nil
}

// parsePeriod parses a PERIOD value as start/end or start/duration. Endpoints
// honor the property's TZID, since RDATE permits a non-UTC period; callers that
// require UTC (FREEBUSY) must check the returned forms themselves.
func parsePeriod(value string, params map[string]string, propertyName string) (model.Period, error) {
	startStr, rest, found := strings.Cut(value, "/")
	if !found || rest == "" {
		return model.Period{}, icalerr.ErrInvalidFreeBusyFormat
	}
	// Both endpoints are DATE-TIME and share the property's TZID, so they are
	// resolved the same way any other DATE-TIME on this property would be.
	if kind, ok := params[model.ParamValue]; ok && !strings.EqualFold(kind, "PERIOD") {
		return model.Period{}, fmt.Errorf("%w: VALUE=%q on %s", icalerr.ErrInvalidPropertyLine, kind, propertyName)
	}
	tzid := params[model.ParamTZID]
	startDT, err := parseTemporalWithTZID(startStr, "", tzid)
	if err != nil {
		return model.Period{}, err
	}

	if strings.HasPrefix(rest, "P") || strings.HasPrefix(rest, "-P") || strings.HasPrefix(rest, "+P") {
		dur, err := parseDuration(rest)
		if err != nil {
			return model.Period{}, err
		}
		if !isPositiveDuration(dur) {
			return model.Period{}, icalerr.ErrPositiveDurationRequired
		}
		return model.Period{Start: startDT, Duration: dur}, nil
	}
	endDT, err := parseTemporalWithTZID(rest, "", tzid)
	if err != nil {
		return model.Period{}, err
	}
	// RFC 5545 3.3.9: explicit period start MUST be before end.
	if !endDT.Time.After(startDT.Time) {
		return model.Period{}, icalerr.ErrPeriodEndNotAfterStart
	}
	return model.Period{Start: startDT, End: endDT}, nil
}
