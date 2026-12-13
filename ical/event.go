package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

const eventLocation = "Event"

// parseEventProperty parses a single property line and adds it to the provided vevent.
func (p *parser) parseEventProperty(id propID, propertyName string, value []byte, params paramList, event *model.Event) error {
	switch id { //nolint:exhaustive // event handles its RFC 5545 properties; others delegate to parseExtensionProperty
	case propDTStart:
		return setOnceTimeBytes(&event.Start, value, params, id, propertyName, eventLocation, &p.sawLocalTZ)
	case propDTStamp:
		return setOnceUTCTimeBytes(&event.DTStamp, value, params, id, propertyName, eventLocation)

	// End and Duration are mutually exclusive
	case propDTEnd:
		if !event.Duration.IsZero() {
			return icalerr.ErrInvalidDurationPropertyDtend
		}
		return setOnceTimeBytes(&event.End, value, params, id, propertyName, eventLocation, &p.sawLocalTZ)
	case propDuration:
		if !event.End.IsZero() {
			return icalerr.ErrInvalidDurationPropertyDtend
		}
		return setOncePositiveDurationBytes(&event.Duration, value, propertyName, eventLocation)
	case propLastModified:
		return setOnceUTCTimeBytes(&event.LastModified, value, params, id, propertyName, eventLocation)

	case propSummary:
		return setOnceTextBytes(&event.Summary, value, params, propertyName, eventLocation)
	case propDescription:
		return setOnceTextBytes(&event.Description, value, params, propertyName, eventLocation)
	case propLocation:
		return setOnceTextBytes(&event.Location, value, params, propertyName, eventLocation)
	case propUID:
		return setOnceUIDBytes(&event.UID, value, eventLocation)
	case propClass:
		class, err := parseClassBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&event.Class, class, propertyName, eventLocation)
	case propCreated:
		return setOnceUTCTimeBytes(&event.Created, value, params, id, propertyName, eventLocation)
	case propPriority:
		return setOnceBoundedIntBytes(&event.Priority, value, 0, 9, icalerr.ErrInvalidPriority, propertyName, eventLocation)
	case propURL:
		return setOnceProperty(&event.URL, string(value), propertyName, eventLocation)
	case propRecurrenceID:
		if err := setOnceTimeBytes(&event.RecurrenceID, value, params, id, propertyName, eventLocation, &p.sawLocalTZ); err != nil {
			return err
		}
		rangeParam, err := parseRecurrenceIDRange(params)
		if err != nil {
			event.RecurrenceID = model.DateTime{} // undo, so the property is dropped as a whole
			return err
		}
		event.RecurrenceIDRange = rangeParam
		p.sawRecurrenceID = true
		return nil
	case propContact:
		return appendTextBytes(&event.Contacts, value, params)

	case propStatus:
		status, err := parseEventStatusBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&event.Status, status, propertyName, eventLocation)
	case propTransp:
		transp, err := parseTranspBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&event.Transp, transp, propertyName, eventLocation)
	case propSequence:
		return setOnceIntBytes(&event.Sequence, value, propertyName, eventLocation)
	case propOrganizer:
		organizer, err := parseOrganizerBytes(value, params)
		if err != nil {
			return err
		}
		return setOnceProperty(&event.Organizer, organizer, propertyName, eventLocation)
	case propComment:
		return appendTextBytes(&event.Comment, value, params)
	case propCategories:
		return appendTextListBytes(&event.Categories, value)
	case propGeo:
		if event.Geo != nil {
			return errDuplicateProperty(propertyName, eventLocation)
		}
		geo, err := parseGeoBytes(value)
		if err != nil {
			return err
		}
		event.Geo = &geo
	case propRRule:
		rule, err := rrule.ParseRRule(string(value))
		if err != nil {
			return fmt.Errorf("%w: %w", icalerr.ErrInvalidRRule, err)
		}
		return setOnceProperty(&event.RRule, rule, propertyName, eventLocation)
	case propAttach:
		attachment, err := parseAttachmentBytes(value, params)
		if err != nil {
			return err
		}
		event.Attach = append(event.Attach, attachment)
		return nil
	case propAttendee:
		attendee, err := parseAttendeeBytes(value, params)
		if err != nil {
			return err
		}
		event.Attendees = append(event.Attendees, attendee)
		return nil
	case propExDate:
		return appendCommaSeparatedTimeBytes(&event.ExceptionDates, value, params, propertyName, eventLocation, &p.sawLocalTZ)
	case propRequestStatus:
		event.RequestStatus = append(event.RequestStatus, string(value))
	case propRelatedTo:
		return appendRelatedToBytes(&event.Related, value, params)
	case propResources:
		return appendTextListBytes(&event.Resources, value)
	case propRDate:
		return appendRDateBytes(&event.Rdate, value, params, propertyName, eventLocation, &p.sawLocalTZ)
	default:
		return parseExtensionProperty(&event.XProp, &event.IANAProp, id, propertyName, value, params)
	}
	return nil
}

// parseOrganizerBytes parses a calendar line starting with ORGANIZER from bytes.
func parseOrganizerBytes(value []byte, params paramList) (*model.Organizer, error) {
	organizer := &model.Organizer{}
	for i := range params {
		propName, propValue := params[i].key, params[i].val
		switch propName {
		case model.ParamCN:
			organizer.CommonName = propValue
		case model.ParamDir:
			parsedURI, err := parseURIString(propValue)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", icalerr.ErrInvalidOrganizer, err)
			}
			organizer.Directory = parsedURI
		case model.ParamLanguage:
			organizer.Language = propValue
		case model.ParamSentBy:
			parsedURI, err := parseURIString(propValue)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", icalerr.ErrInvalidOrganizer, err)
			}
			organizer.SentBy = parsedURI
		default:
			if organizer.OtherParams == nil {
				organizer.OtherParams = make(map[string]string)
			}
			organizer.OtherParams[propName] = propValue
		}
	}

	parsedURI, err := parseURIBytes(value)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", icalerr.ErrInvalidOrganizer, err)
	}
	organizer.CalAddress = parsedURI

	return organizer, nil
}

// validateEvent ensures that all required values are present for an event.
// DTSTART is required only when the enclosing calendar has no METHOD property.
func validateEvent(event *model.Event, method string) error {
	if event.UID == "" {
		return icalerr.ErrMissingEventUIDProperty
	}
	if event.DTStamp.IsZero() {
		return icalerr.ErrMissingEventDTStampProperty
	}
	if method == "" && event.Start.IsZero() {
		return icalerr.ErrMissingEventDTStartProperty
	}
	if err := validateStartEnd(event.Start, event.End); err != nil {
		return err
	}
	if err := validateRecurrence(event.RRule, event.Start.Form); err != nil {
		return err
	}
	if len(event.Alarms) != 0 {
		return validateAlarmAnchors(event.Alarms, event.Start, event.End, event.Duration)
	}
	return nil
}
