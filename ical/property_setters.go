package ical

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icaldur"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// errDuplicateProperty formats a duplicate property error out of line so
// setOnceProperty stays under the compiler inlining budget.
func errDuplicateProperty(propertyName, componentType string) error {
	return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, componentType)
}

// errParseComponent formats a wrapped component parse error out of line.
func errParseComponent(componentType, propertyName string, err error) error {
	return fmt.Errorf("%w: %s property %s in iCal: %w", icalerr.ErrParseErrorInComponent, componentType, propertyName, err)
}

// errParseProperty formats an unwrapped component property parse error out of line.
func errParseProperty(componentType, propertyName string) error {
	return fmt.Errorf("%w: %s property %s in iCal", icalerr.ErrParseErrorInComponent, componentType, propertyName)
}

// errIntegerOutOfRange formats an out-of-range RFC 5545 INTEGER error out of line.
func errIntegerOutOfRange(componentType, propertyName string) error {
	return fmt.Errorf("%w: %s property %s in iCal", icalerr.ErrIntegerOutOfRange, componentType, propertyName)
}

// setOnceProperty ensures that set-once properties have consistent error handling.
func setOnceProperty[T comparable](field *T, value T, propertyName string, componentType string) error {
	var zero T
	if *field != zero {
		return errDuplicateProperty(propertyName, componentType)
	}
	*field = value
	return nil
}

// setOnceUIDBytes decodes the same TEXT escapes as RELATED-TO before storing a UID.
func setOnceUIDBytes(field *string, value []byte, componentType string) error {
	uid, err := unescapeTextBytes(value)
	if err != nil {
		return err
	}
	return setOnceProperty(field, uid, model.PropUID, componentType)
}

// parseIntegerBytes parses an INTEGER value (RFC 5545 section 3.3.8) from bytes:
// an optional sign followed by digits, from -2147483648 to 2147483647.
func parseIntegerBytes(value []byte, propertyName, componentType string) (int, error) {
	if len(value) == 0 {
		return 0, errParseProperty(componentType, propertyName)
	}
	i := 0
	neg := false
	switch value[0] {
	case '+':
		i = 1
	case '-':
		neg = true
		i = 1
	}
	if i >= len(value) {
		return 0, errParseProperty(componentType, propertyName)
	}
	var n int64
	overflow := false
	for ; i < len(value); i++ {
		d := value[i] - '0'
		if d > 9 {
			return 0, errParseProperty(componentType, propertyName)
		}
		if !overflow {
			n = n*10 + int64(d)
			if n > math.MaxInt32+1 {
				overflow = true
			}
		}
	}
	if neg {
		n = -n
	}
	if overflow || n < math.MinInt32 || n > math.MaxInt32 {
		return 0, errIntegerOutOfRange(componentType, propertyName)
	}
	return int(n), nil
}

// setOnceIntBytes sets an INTEGER field only if it hasn't been set before.
func setOnceIntBytes(field *int, value []byte, propertyName, componentType string) error {
	intValue, err := parseIntegerBytes(value, propertyName, componentType)
	if err != nil {
		return err
	}
	return setOnceProperty(field, intValue, propertyName, componentType)
}

// setOnceIntPtrBytes sets an INTEGER *int field, distinguishing absent from explicitly zero.
func setOnceIntPtrBytes(field **int, value []byte, propertyName, componentType string) error {
	if *field != nil {
		return errDuplicateProperty(propertyName, componentType)
	}
	intValue, err := parseIntegerBytes(value, propertyName, componentType)
	if err != nil {
		return err
	}
	*field = &intValue
	return nil
}

// setOnceBoundedIntBytes parses a signed int from bytes, enforces [lo, hi], then sets once.
func setOnceBoundedIntBytes(field *int, value []byte, lo, hi int, rangeErr error, propertyName, componentType string) error {
	if len(value) == 0 {
		return errParseProperty(componentType, propertyName)
	}
	i := 0
	neg := false
	switch value[0] {
	case '+':
		i = 1
	case '-':
		neg = true
		i = 1
	}
	if i >= len(value) {
		return errParseProperty(componentType, propertyName)
	}
	var u uint64
	const maxMag = uint64(math.MaxInt) + 1
	for ; i < len(value); i++ {
		d := value[i] - '0'
		if d > 9 {
			return errParseProperty(componentType, propertyName)
		}
		if u > (maxMag-uint64(d))/10 {
			return errParseProperty(componentType, propertyName)
		}
		u = u*10 + uint64(d)
	}
	if !neg && u > uint64(math.MaxInt) {
		return errParseProperty(componentType, propertyName)
	}
	var intValue int
	if neg {
		intValue = -int(u)
	} else {
		intValue = int(u)
	}
	if intValue < lo || intValue > hi {
		return rangeErr
	}
	return setOnceProperty(field, intValue, propertyName, componentType)
}

const recurrenceIDRangeThisAndFuture = "THISANDFUTURE"

// parseRecurrenceIDRange validates the RANGE parameter on RECURRENCE-ID.
// Only an omitted value or THISANDFUTURE is allowed (RFC 5545 §3.2.13).
func parseRecurrenceIDRange(params paramList) (string, error) {
	r := params.value(model.ParamRange)
	if r == "" {
		return "", nil
	}
	if r == recurrenceIDRangeThisAndFuture || strings.EqualFold(r, recurrenceIDRangeThisAndFuture) {
		return recurrenceIDRangeThisAndFuture, nil
	}
	return "", fmt.Errorf("%w: RANGE %s", icalerr.ErrInvalidEnumValue, strings.ToUpper(r))
}

// dateValueAllowedID reports whether id may carry VALUE=DATE.
func dateValueAllowedID(id propID) bool {
	switch id { //nolint:exhaustive // only six temporal properties permit VALUE=DATE
	case propDTStart,
		propDTEnd,
		propDue,
		propRecurrenceID,
		propExDate,
		propRDate:
		return true
	default:
		return false
	}
}

// parseDateTimeBytes accepts DATE only where the property explicitly permits it.
// When params is empty (the common case), it bypasses parameter lookups completely.
func parseDateTimeBytes(value []byte, params paramList, id propID, propertyName string, sawLocalTZ *bool) (model.DateTime, error) {
	if len(params) == 0 {
		temporal, err := icaldur.ParseTemporalDateTimeBytes(value)
		if err != nil {
			return model.DateTime{}, err
		}
		if temporal.Form == icaldur.FormUTC {
			return model.DateTime{Form: model.DateTimeFormUTC, Time: temporal.Time}, nil
		}
		return model.DateTime{Form: model.DateTimeFormFloating, Time: temporal.Time}, nil
	}
	valueType, explicit := params.get(model.ParamValue)
	if explicit && valueType != valueTypeDateTime && !strings.EqualFold(valueType, valueTypeDateTime) &&
		(!dateValueAllowedID(id) || (valueType != valueTypeDate && !strings.EqualFold(valueType, valueTypeDate))) {
		return model.DateTime{}, fmt.Errorf("%w: VALUE=%q on %s", icalerr.ErrInvalidPropertyLine, valueType, propertyName)
	}
	return parseTemporalWithTZIDBytes(value, valueType, params.value(model.ParamTZID), sawLocalTZ)
}

// parseTemporalWithTZIDBytes applies TZID to a date or a DATE-TIME, including a
// PERIOD endpoint whose enclosing VALUE parameter describes the whole period.
func parseTemporalWithTZIDBytes(value []byte, valueType, tzid string, sawLocalTZ *bool) (model.DateTime, error) {
	temporal, err := icaldur.ParseTemporalBytes(value, valueType)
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
			if sawLocalTZ != nil {
				*sawLocalTZ = true
			}
			return model.DateTime{Form: model.DateTimeFormLocalTZ, Time: temporal.Time, TZID: tzid}, nil
		}
		return model.DateTime{Form: model.DateTimeFormFloating, Time: temporal.Time}, nil
	}
	return model.DateTime{}, icalerr.ErrParseErrorInComponent
}

// parseUTCDateTimeBytes parses a DATE-TIME from bytes and requires UTC form (trailing Z).
func parseUTCDateTimeBytes(value []byte, params paramList, id propID, propertyName string) (model.DateTime, error) {
	dt, err := parseDateTimeBytes(value, params, id, propertyName, nil)
	if err != nil {
		return model.DateTime{}, err
	}
	if dt.Form != model.DateTimeFormUTC {
		return model.DateTime{}, icalerr.ErrUTCValueRequired
	}
	return dt, nil
}

// setOnceTimeBytes sets a DateTime field only if it hasn't been set before.
func setOnceTimeBytes(field *model.DateTime, value []byte, params paramList, id propID, propertyName, componentType string, sawLocalTZ *bool) error {
	parsed, err := parseDateTimeBytes(value, params, id, propertyName, sawLocalTZ)
	if err != nil {
		return errParseComponent(componentType, propertyName, err)
	}
	if !field.IsZero() {
		return errDuplicateProperty(propertyName, componentType)
	}
	*field = parsed
	return nil
}

// setOnceUTCTimeBytes sets a UTC-only DateTime field.
func setOnceUTCTimeBytes(field *model.DateTime, value []byte, params paramList, id propID, propertyName, componentType string) error {
	parsed, err := parseUTCDateTimeBytes(value, params, id, propertyName)
	if err != nil {
		return errParseComponent(componentType, propertyName, err)
	}
	if !field.IsZero() {
		return errDuplicateProperty(propertyName, componentType)
	}
	*field = parsed
	return nil
}

// parseDurationBytes parses a DURATION value from bytes without allocating a string.
func parseDurationBytes(value []byte) (model.Duration, error) {
	days, exact, err := icaldur.ParseICalDurationBytes(value)
	return model.Duration{Days: days, Exact: exact}, err
}

// isPositiveDuration reports whether d is above zero. Both parts share a sign.
func isPositiveDuration(d model.Duration) bool {
	return d.Days > 0 || d.Exact > 0
}

// setOncePositiveDurationBytes requires a positive duration.
func setOncePositiveDurationBytes(field *model.Duration, value []byte, propertyName, componentType string) error {
	duration, err := parseDurationBytes(value)
	if err != nil {
		return errParseComponent(componentType, propertyName, err)
	}
	if !isPositiveDuration(duration) {
		return icalerr.ErrPositiveDurationRequired
	}
	return setOnceProperty(field, duration, propertyName, componentType)
}

// Shortest valid length of one value in a comma-separated list.
const (
	minDateLen     = len("19970101")
	minDateTimeLen = len("19970101T000000")
	minPeriodLen   = len("19970101T000000/P1D")
)

// maxListLen returns the most comma-separated values that raw can hold if each takes
// at least minLen bytes. It is the exact count for every valid list, and keeps a
// malformed one from reserving memory for values that cannot be there.
func maxListLen(raw []byte, minLen int) int {
	return min(bytes.Count(raw, []byte{','})+1, (len(raw)+1)/(minLen+1))
}

// growForList returns *field with room for n more values. The caller must store the
// extended slice in *field only once every value is valid.
func growForList[T any](field *[]T, n int) []T {
	grown := slices.Grow(*field, n)
	if *field != nil {
		// Keep the room even if the list turns out to be invalid, so that repeated malformed
		// lines in a lenient parse do not each copy the existing values.
		*field = grown
	}
	return grown
}

// appendCommaSeparatedTimeBytes appends each comma-separated EXDATE value,
// pre-growing the destination slice to avoid geometric reallocations.
func appendCommaSeparatedTimeBytes(field *[]model.DateTime, value []byte, params paramList, propertyName, componentType string, sawLocalTZ *bool) error {
	times := growForList(field, maxListLen(value, minDateLen))
	rest := value
	for {
		part, after, more := bytes.Cut(rest, []byte{','})
		parsed, err := parseDateTimeBytes(part, params, propExDate, propertyName, sawLocalTZ)
		if err != nil {
			return errParseComponent(componentType, propertyName, err)
		}
		times = append(times, parsed)
		if !more {
			*field = times
			return nil
		}
		rest = after
	}
}

// setOtherParam stores a parameter that has no field of its own. It allocates
// the map on first use, since paramList is reused across lines and cannot be kept.
func setOtherParam(otherParams *map[string]string, name, value string) {
	if *otherParams == nil {
		*otherParams = make(map[string]string)
	}
	(*otherParams)[name] = value
}

// parseTextValueBytes unescapes TEXT from bytes and captures its parameters.
func parseTextValueBytes(value []byte, params paramList) (model.TextValue, error) {
	unescaped, err := unescapeTextBytes(value)
	if err != nil {
		return model.TextValue{}, err
	}
	tv := model.TextValue{Value: unescaped}
	for i := range params {
		name, param := params[i].key, params[i].val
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

// setOnceTextBytes parses TEXT and sets field only if it has not been set.
func setOnceTextBytes(field *model.TextValue, value []byte, params paramList, propertyName, componentType string) error {
	tv, err := parseTextValueBytes(value, params)
	if err != nil {
		return err
	}
	// TextValue is not comparable, so setOnceProperty cannot be used.
	if field.Value != "" || field.Language != "" || field.Altrep != "" || field.OtherParams != nil {
		return errDuplicateProperty(propertyName, componentType)
	}
	*field = tv
	return nil
}

// appendTextBytes parses TEXT and appends it to a multi-valued property.
func appendTextBytes(field *[]model.TextValue, value []byte, params paramList) error {
	tv, err := parseTextValueBytes(value, params)
	if err != nil {
		return err
	}
	*field = append(*field, tv)
	return nil
}

// appendRelatedToBytes parses RELATED-TO and appends the value and its parameters.
func appendRelatedToBytes(field *[]model.RelatedToValue, value []byte, params paramList) error {
	unescaped, err := unescapeTextBytes(value)
	if err != nil {
		return err
	}
	related := model.RelatedToValue{Value: unescaped}
	for i := range params {
		name, param := params[i].key, params[i].val
		if name == model.ParamRelType {
			related.RelType = param
		} else {
			setOtherParam(&related.OtherParams, name, param)
		}
	}
	*field = append(*field, related)
	return nil
}

// appendRDateBytes appends RDATE DATE/DATE-TIME or PERIOD values to field,
// batch-allocating the pointed-to DateTime/Period backing slice for the whole line.
// maxListLen covers every valid value, so backing never grows and splits that batch.
func appendRDateBytes(field *[]model.RecurrenceDate, value []byte, params paramList, propertyName, componentType string, sawLocalTZ *bool) error {
	valParam := params.value(model.ParamValue)
	if valParam == valueTypePeriod || strings.EqualFold(valParam, valueTypePeriod) {
		count := maxListLen(value, minPeriodLen)
		dates := growForList(field, count)
		backing := make([]model.Period, 0, count)
		rest := value
		for {
			part, after, more := bytes.Cut(rest, []byte{','})
			period, err := parsePeriodBytes(part, params, propertyName, sawLocalTZ)
			if err != nil {
				return errParseComponent(componentType, propertyName, err)
			}
			backing = append(backing, period)
			dates = append(dates, model.RecurrenceDate{Period: &backing[len(backing)-1]})
			if !more {
				*field = dates
				return nil
			}
			rest = after
		}
	}
	count := maxListLen(value, minDateLen)
	dates := growForList(field, count)
	backing := make([]model.DateTime, 0, count)
	rest := value
	for {
		part, after, more := bytes.Cut(rest, []byte{','})
		dt, err := parseDateTimeBytes(part, params, propRDate, propertyName, sawLocalTZ)
		if err != nil {
			return errParseComponent(componentType, propertyName, err)
		}
		backing = append(backing, dt)
		dates = append(dates, model.RecurrenceDate{DateTime: &backing[len(backing)-1]})
		if !more {
			*field = dates
			return nil
		}
		rest = after
	}
}

// parsePeriodBytes parses a PERIOD value as start/end or start/duration from bytes.
// Endpoints honor the property's TZID, since RDATE permits a non-UTC period;
// callers that require UTC (FREEBUSY) must check the returned forms themselves.
func parsePeriodBytes(value []byte, params paramList, propertyName string, sawLocalTZ *bool) (model.Period, error) {
	startBytes, rest, found := bytes.Cut(value, []byte{'/'})
	if !found || len(rest) == 0 {
		return model.Period{}, icalerr.ErrInvalidFreeBusyFormat
	}
	if kind, ok := params.get(model.ParamValue); ok && kind != valueTypePeriod && !strings.EqualFold(kind, valueTypePeriod) {
		return model.Period{}, fmt.Errorf("%w: VALUE=%q on %s", icalerr.ErrInvalidPropertyLine, kind, propertyName)
	}
	tzid := params.value(model.ParamTZID)
	startDT, err := parseTemporalWithTZIDBytes(startBytes, "", tzid, sawLocalTZ)
	if err != nil {
		return model.Period{}, err
	}

	if rest[0] == 'P' || (len(rest) >= 2 && (rest[0] == '-' || rest[0] == '+') && rest[1] == 'P') {
		dur, err := parseDurationBytes(rest)
		if err != nil {
			return model.Period{}, err
		}
		if !isPositiveDuration(dur) {
			return model.Period{}, icalerr.ErrPositiveDurationRequired
		}
		return model.Period{Start: startDT, Duration: dur}, nil
	}
	endDT, err := parseTemporalWithTZIDBytes(rest, "", tzid, sawLocalTZ)
	if err != nil {
		return model.Period{}, err
	}
	// RFC 5545 3.3.9: explicit period start MUST be before end.
	if !endDT.Time.After(startDT.Time) {
		return model.Period{}, icalerr.ErrPeriodEndNotAfterStart
	}
	return model.Period{Start: startDT, End: endDT}, nil
}
