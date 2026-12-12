package ical

import (
	"fmt"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
)

// supportedVersion is the only IANA-registered iCalendar version identifier.
const supportedVersion = "2.0"

// checkVersion rejects a VERSION other than "2.0" or "2.0;2.0".
func checkVersion(value string) error {
	if !supportsVersion(value) {
		return fmt.Errorf("%w: %s", icalerr.ErrUnsupportedVersion, value)
	}
	return nil
}

// checkCalscale rejects any CALSCALE but GREGORIAN, the only one RFC 5545 defines.
// The value is case-insensitive (RFC 5545 3.1), but nothing else is tolerated.
func checkCalscale(value string) error {
	if !strings.EqualFold(value, "GREGORIAN") {
		return fmt.Errorf("%w: %s", icalerr.ErrUnsupportedCalscale, value)
	}
	return nil
}

// supportsVersion reports whether VERSION is a valid vervalue (RFC 5545 3.7.4):
// "2.0" / maxver / (minver ";" maxver), where minver and maxver must be
// IANA-registered version identifiers. "2.0" is the only one registered, so
// that leaves "2.0" and "2.0;2.0".
func supportsVersion(value string) bool {
	minver, maxver, isRange := strings.Cut(value, ";")
	if !isRange {
		return value == supportedVersion
	}
	return minver == supportedVersion && maxver == supportedVersion
}
