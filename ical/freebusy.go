package ical

import (
	"bytes"
	"slices"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

const freeBusyLocation = "FreeBusy"

// parseFreeBusyProperty parses a single property line and adds it to the provided freebusy.
func (p *parser) parseFreeBusyProperty(id propID, propertyName string, value []byte, params paramList, freeBusy *model.FreeBusy) error {
	switch id { //nolint:exhaustive // freebusy handles its RFC 5545 properties; others delegate to parseExtensionProperty
	case propDTStamp:
		return setOnceUTCTimeBytes(&freeBusy.DTStamp, value, params, id, propertyName, freeBusyLocation)
	case propUID:
		return setOnceUIDBytes(&freeBusy.UID, value, freeBusyLocation)
	case propContact:
		return setOnceTextBytes(&freeBusy.Contact, value, params, propertyName, freeBusyLocation)
	case propDTStart:
		return setOnceTimeBytes(&freeBusy.DTStart, value, params, id, propertyName, freeBusyLocation, &p.sawLocalTZ)
	case propDTEnd:
		return setOnceTimeBytes(&freeBusy.DTEnd, value, params, id, propertyName, freeBusyLocation, &p.sawLocalTZ)
	case propOrganizer:
		organizer, err := parseOrganizerBytes(value, params)
		if err != nil {
			return err
		}
		return setOnceProperty(&freeBusy.Organizer, organizer, propertyName, freeBusyLocation)
	case propURL:
		return setOnceProperty(&freeBusy.URL, string(value), propertyName, freeBusyLocation)

	// Repeatable properties
	case propAttendee:
		attendee, err := parseAttendeeBytes(value, params)
		if err != nil {
			return err
		}
		freeBusy.Attendees = append(freeBusy.Attendees, attendee)
	case propComment:
		return appendTextBytes(&freeBusy.Comment, value, params)
	case propFreeBusy:
		fbType := model.FreeBusyStatusBusy
		if raw := params.value(model.ParamFBType); raw != "" {
			parsed, err := parseFreeBusyStatus(raw)
			if err != nil {
				return err
			}
			fbType = parsed
		}
		periods := slices.Grow(freeBusy.FreeBusy, bytes.Count(value, []byte{','})+1) // set only once every value is valid
		rest := value
		for {
			part, after, more := bytes.Cut(rest, []byte{','})
			period, err := parsePeriodBytes(part, params, propertyName, &p.sawLocalTZ)
			if err != nil {
				return errParseComponent(freeBusyLocation, propertyName, err)
			}
			// RFC 5545 3.8.2.6: fbvalue time values MUST be in UTC form.
			if !period.Start.IsUTC() || (!period.End.IsZero() && !period.End.IsUTC()) {
				return errParseComponent(freeBusyLocation, propertyName, icalerr.ErrUTCValueRequired)
			}
			periods = append(periods, model.FreeBusyTime{
				Start:    period.Start,
				End:      period.End,
				Duration: period.Duration,
				FBType:   fbType,
			})
			if !more {
				break
			}
			rest = after
		}
		freeBusy.FreeBusy = periods
	case propRequestStatus:
		freeBusy.RequestStatus = append(freeBusy.RequestStatus, string(value))
	default:
		return parseExtensionProperty(&freeBusy.XProp, &freeBusy.IANAProp, id, propertyName, value, params)
	}
	return nil
}

// validateFreeBusy ensures that all required values are present for a freebusy.
func validateFreeBusy(freeBusy *model.FreeBusy) error {
	if freeBusy.UID == "" {
		return icalerr.ErrMissingFreeBusyUIDProperty
	}
	if freeBusy.DTStamp.IsZero() {
		return icalerr.ErrMissingFreeBusyDTStampProperty
	}
	// VFREEBUSY DTSTART/DTEND must be UTC DATE-TIME when present.
	if (!freeBusy.DTStart.IsZero() && !freeBusy.DTStart.IsUTC()) ||
		(!freeBusy.DTEnd.IsZero() && !freeBusy.DTEnd.IsUTC()) {
		return icalerr.ErrUTCValueRequired
	}
	return validateStartEnd(freeBusy.DTStart, freeBusy.DTEnd)
}
