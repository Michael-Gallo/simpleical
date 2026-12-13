package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

// isIANATokenBytes reports whether b matches RFC 5545 iana-token: 1*(ALPHA / DIGIT / "-").
func isIANATokenBytes(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c-'0' > 9) && c != '-' {
			return false
		}
	}
	return true
}

// isIANAToken reports whether s matches RFC 5545 iana-token: 1*(ALPHA / DIGIT / "-").
func isIANAToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c-'0' > 9) && c != '-' {
			return false
		}
	}
	return true
}

// upperToStack copies an ASCII byte sequence (string or []byte) into buf
// uppercased and returns its length, or -1 if len(s) > len(buf).
func upperToStack[S ~string | ~[]byte](s S, buf *[24]byte) int {
	if len(s) > len(buf) {
		return -1
	}
	for i := range len(s) {
		buf[i] = upperASCII(s[i])
	}
	return len(s)
}

// parseClassGeneric validates CLASS from a string or byte slice without allocating
// for known canonical values.
func parseClassGeneric[S ~string | ~[]byte](value S) (model.Class, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.ClassPublic):
			return model.ClassPublic, nil
		case string(model.ClassPrivate):
			return model.ClassPrivate, nil
		case string(model.ClassConfidential):
			return model.ClassConfidential, nil
		}
	}
	s := string(value)
	if !isIANAToken(s) {
		return "", fmt.Errorf("%w: CLASS %s", icalerr.ErrInvalidEnumValue, s)
	}
	return model.Class(s), nil
}

// parseClass validates CLASS: known values are canonicalized case-insensitively;
// other valid iana-token / x-name values are retained verbatim.
func parseClass(value string) (model.Class, error) {
	return parseClassGeneric(value)
}

// parseClassBytes validates CLASS from bytes without allocating for known values.
func parseClassBytes(value []byte) (model.Class, error) {
	return parseClassGeneric(value)
}

// parseFreeBusyStatus validates FBTYPE: known values are canonicalized;
// other valid iana-token / x-name values are retained verbatim.
func parseFreeBusyStatus(value string) (model.FreeBusyStatus, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.FreeBusyStatusFree):
			return model.FreeBusyStatusFree, nil
		case string(model.FreeBusyStatusBusy):
			return model.FreeBusyStatusBusy, nil
		case string(model.FreeBusyStatusBusyTentative):
			return model.FreeBusyStatusBusyTentative, nil
		case string(model.FreeBusyStatusBusyUnavailable):
			return model.FreeBusyStatusBusyUnavailable, nil
		}
	}
	if !isIANAToken(value) {
		return "", fmt.Errorf("%w: FBTYPE %s", icalerr.ErrInvalidEnumValue, value)
	}
	return model.FreeBusyStatus(value), nil
}

// parseAlarmActionGeneric validates ACTION without allocating for known actions.
func parseAlarmActionGeneric[S ~string | ~[]byte](value S) (model.AlarmAction, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.AlarmActionAudio):
			return model.AlarmActionAudio, nil
		case string(model.AlarmActionDisplay):
			return model.AlarmActionDisplay, nil
		case string(model.AlarmActionEmail):
			return model.AlarmActionEmail, nil
		}
	}
	s := string(value)
	if !isIANAToken(s) {
		return "", fmt.Errorf("%w: ACTION %s", icalerr.ErrInvalidEnumValue, s)
	}
	return model.AlarmAction(s), nil
}

// parseAlarmAction validates ACTION: known values are canonicalized;
// other valid iana-token / x-name values are retained so END:VALARM can drop them.
func parseAlarmAction(value string) (model.AlarmAction, error) {
	return parseAlarmActionGeneric(value)
}

// parseAlarmActionBytes validates ACTION from bytes without allocating for known actions.
func parseAlarmActionBytes(value []byte) (model.AlarmAction, error) {
	return parseAlarmActionGeneric(value)
}

// parseEventStatusGeneric validates VEVENT STATUS and returns the canonical constant.
func parseEventStatusGeneric[S ~string | ~[]byte](value S) (model.EventStatus, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.EventStatusConfirmed):
			return model.EventStatusConfirmed, nil
		case string(model.EventStatusTentative):
			return model.EventStatusTentative, nil
		case string(model.EventStatusCancelled):
			return model.EventStatusCancelled, nil
		}
	}
	return "", fmt.Errorf("%w: STATUS %s", icalerr.ErrInvalidEnumValue, string(value))
}

// parseEventStatus validates a VEVENT STATUS property value.
func parseEventStatus(value string) (model.EventStatus, error) {
	return parseEventStatusGeneric(value)
}

// parseEventStatusBytes validates VEVENT STATUS from bytes without allocating.
func parseEventStatusBytes(value []byte) (model.EventStatus, error) {
	return parseEventStatusGeneric(value)
}

// parseTodoStatusGeneric validates VTODO STATUS and returns the canonical constant.
func parseTodoStatusGeneric[S ~string | ~[]byte](value S) (model.TodoStatus, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.TodoStatusNeedsAction):
			return model.TodoStatusNeedsAction, nil
		case string(model.TodoStatusCompleted):
			return model.TodoStatusCompleted, nil
		case string(model.TodoStatusInProcess):
			return model.TodoStatusInProcess, nil
		case string(model.TodoStatusCancelled):
			return model.TodoStatusCancelled, nil
		}
	}
	return "", fmt.Errorf("%w: STATUS %s", icalerr.ErrInvalidEnumValue, string(value))
}

// parseTodoStatus validates a VTODO STATUS property value.
func parseTodoStatus(value string) (model.TodoStatus, error) {
	return parseTodoStatusGeneric(value)
}

// parseTodoStatusBytes validates VTODO STATUS from bytes without allocating.
func parseTodoStatusBytes(value []byte) (model.TodoStatus, error) {
	return parseTodoStatusGeneric(value)
}

// parseJournalStatusGeneric validates VJOURNAL STATUS and returns the canonical constant.
func parseJournalStatusGeneric[S ~string | ~[]byte](value S) (model.JournalStatus, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.JournalStatusDraft):
			return model.JournalStatusDraft, nil
		case string(model.JournalStatusFinal):
			return model.JournalStatusFinal, nil
		case string(model.JournalStatusCancelled):
			return model.JournalStatusCancelled, nil
		}
	}
	return "", fmt.Errorf("%w: STATUS %s", icalerr.ErrInvalidEnumValue, string(value))
}

// parseJournalStatus validates a VJOURNAL STATUS property value.
func parseJournalStatus(value string) (model.JournalStatus, error) {
	return parseJournalStatusGeneric(value)
}

// parseJournalStatusBytes validates VJOURNAL STATUS from bytes without allocating.
func parseJournalStatusBytes(value []byte) (model.JournalStatus, error) {
	return parseJournalStatusGeneric(value)
}

// parseTranspGeneric validates TRANSP and returns the canonical constant.
func parseTranspGeneric[S ~string | ~[]byte](value S) (model.Transp, error) {
	var buf [24]byte
	if n := upperToStack(value, &buf); n >= 0 {
		switch string(buf[:n]) {
		case string(model.TranspTransparent):
			return model.TranspTransparent, nil
		case string(model.TranspOpaque):
			return model.TranspOpaque, nil
		}
	}
	return "", fmt.Errorf("%w: TRANSP %s", icalerr.ErrInvalidEnumValue, string(value))
}

// parseTransp validates a TRANSP property value.
func parseTransp(value string) (model.Transp, error) {
	return parseTranspGeneric(value)
}

// parseTranspBytes validates TRANSP from bytes without allocating.
func parseTranspBytes(value []byte) (model.Transp, error) {
	return parseTranspGeneric(value)
}

// isKnownAlarmAction reports whether action is one this parser can validate.
// Alarms with any other action are discarded, since RFC 5545 3.8.6.1 requires
// applications to ignore alarms whose action they do not recognize.
func isKnownAlarmAction(action model.AlarmAction) bool {
	switch action {
	case model.AlarmActionAudio, model.AlarmActionDisplay, model.AlarmActionEmail:
		return true
	default:
		return false
	}
}
