package ical

import (
	"strconv"
	"strings"
)

// ParseError reports input that is not valid iCalendar data and where it is.
// Use errors.As to get it from an error returned by Read or ReadSingle.
type ParseError struct {
	// Line is the line of input the error was found on, counting from 1. For a
	// property folded over several lines it is the first of them. For a component
	// or calendar that is invalid as a whole, such as one missing a required
	// property or its END line, it is the BEGIN line. It is 0 if unknown, as when
	// the input has no calendar at all.
	Line int
	// Component is the component the error is in, such as "VEVENT". It is empty if
	// unknown, as it is outside of any calendar.
	Component string
	// Property is the property the error is in, such as "SUMMARY". It is empty if
	// unknown or if the error does not concern a single property.
	Property string
	// Err says what is wrong.
	Err error
}

// Error returns the position and the reason, for example
// "line 12: VEVENT SUMMARY: invalid TEXT escape sequence".
func (e *ParseError) Error() string {
	reason := e.Err.Error()
	where := e.Component
	// Many reasons name the property already.
	if !strings.Contains(reason, e.Property) {
		where = strings.TrimSpace(where + " " + e.Property)
	}
	if where != "" {
		reason = where + ": " + reason
	}
	if e.Line > 0 {
		reason = "line " + strconv.Itoa(e.Line) + ": " + reason
	}
	return reason
}

// Unwrap returns Err.
func (e *ParseError) Unwrap() error {
	return e.Err
}
