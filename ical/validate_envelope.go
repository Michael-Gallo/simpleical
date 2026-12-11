package ical

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
)

// checkVersion rejects a VERSION that does not include 2.0.
func checkVersion(value string) error {
	if !supportsVersion(value) {
		return fmt.Errorf("%w: %s", icalerr.ErrUnsupportedVersion, value)
	}
	return nil
}

// checkCalscale rejects any CALSCALE but GREGORIAN, the only one RFC 5545 defines.
// Trailing whitespace is tolerated.
func checkCalscale(value string) error {
	if !strings.EqualFold(strings.TrimRight(value, " \t"), "GREGORIAN") {
		return fmt.Errorf("%w: %s", icalerr.ErrUnsupportedCalscale, value)
	}
	return nil
}

// supportsVersion reports whether VERSION is "2.0" or a "minver;maxver" range
// that includes it (RFC 5545 3.7.4). Trailing whitespace is tolerated.
func supportsVersion(value string) bool {
	value = strings.TrimRight(value, " \t")
	minver, maxver, isRange := strings.Cut(value, ";")
	if !isRange {
		return value == "2.0"
	}
	lowest, err := strconv.ParseFloat(minver, 64)
	if err != nil {
		return false
	}
	highest, err := strconv.ParseFloat(maxver, 64)
	return err == nil && lowest <= 2 && highest >= 2
}
