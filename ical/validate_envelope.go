package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
)

const (
	// supportedVersion is the only IANA-registered iCalendar version identifier.
	supportedVersion      = "2.0"
	supportedVersionRange = "2.0;2.0"
	supportedCalscale     = "GREGORIAN"

	methodPublish        = "PUBLISH"
	methodRequest        = "REQUEST"
	methodReply          = "REPLY"
	methodAdd            = "ADD"
	methodCancel         = "CANCEL"
	methodRefresh        = "REFRESH"
	methodCounter        = "COUNTER"
	methodDeclineCounter = "DECLINECOUNTER"
)

// parseVersionBytes validates VERSION (RFC 5545 3.7.4) and returns the static
// constant "2.0" or "2.0;2.0" without allocating.
func parseVersionBytes(value []byte) (string, error) {
	switch string(value) {
	case supportedVersion:
		return supportedVersion, nil
	case supportedVersionRange:
		return supportedVersionRange, nil
	default:
		return "", fmt.Errorf("%w: %s", icalerr.ErrUnsupportedVersion, string(value))
	}
}

// parseCalscaleBytes validates CALSCALE (RFC 5545 3.7.1, case-insensitive GREGORIAN).
// Returns the static constant when already uppercase; preserves original case otherwise.
func parseCalscaleBytes(value []byte) (string, error) {
	if string(value) == supportedCalscale {
		return supportedCalscale, nil
	}
	if equalFoldASCII(value, supportedCalscale) {
		return string(value), nil
	}
	return "", fmt.Errorf("%w: %s", icalerr.ErrUnsupportedCalscale, string(value))
}

// internMethodBytes returns a static constant for standard RFC 5546 iTIP METHOD
// values when uppercase, avoiding a string allocation on the common path.
func internMethodBytes(value []byte) string {
	switch string(value) {
	case methodPublish:
		return methodPublish
	case methodRequest:
		return methodRequest
	case methodReply:
		return methodReply
	case methodAdd:
		return methodAdd
	case methodCancel:
		return methodCancel
	case methodRefresh:
		return methodRefresh
	case methodCounter:
		return methodCounter
	case methodDeclineCounter:
		return methodDeclineCounter
	default:
		return string(value)
	}
}
