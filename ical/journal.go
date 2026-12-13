package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

const journalLocation = "Journal"

// parseJournalProperty parses a single property line and adds it to the provided journal.
func (p *parser) parseJournalProperty(id propID, propertyName string, value []byte, params paramList, journal *model.Journal) error {
	switch id { //nolint:exhaustive // journal handles its RFC 5545 properties; others delegate to parseExtensionProperty
	case propDTStamp:
		return setOnceUTCTimeBytes(&journal.DTStamp, value, params, id, propertyName, journalLocation)
	case propUID:
		return setOnceUIDBytes(&journal.UID, value, journalLocation)
	case propClass:
		class, err := parseClassBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&journal.Class, class, propertyName, journalLocation)
	case propCreated:
		return setOnceUTCTimeBytes(&journal.Created, value, params, id, propertyName, journalLocation)
	case propDTStart:
		return setOnceTimeBytes(&journal.DTStart, value, params, id, propertyName, journalLocation, &p.sawLocalTZ)
	case propLastModified:
		return setOnceUTCTimeBytes(&journal.LastModified, value, params, id, propertyName, journalLocation)
	case propOrganizer:
		organizer, err := parseOrganizerBytes(value, params)
		if err != nil {
			return err
		}
		return setOnceProperty(&journal.Organizer, organizer, propertyName, journalLocation)
	case propRecurrenceID:
		if err := setOnceTimeBytes(&journal.RecurrenceID, value, params, id, propertyName, journalLocation, &p.sawLocalTZ); err != nil {
			return err
		}
		rangeParam, err := parseRecurrenceIDRange(params)
		if err != nil {
			journal.RecurrenceID = model.DateTime{} // undo, so the property is dropped as a whole
			return err
		}
		journal.RecurrenceIDRange = rangeParam
		p.sawRecurrenceID = true
		return nil
	case propSequence:
		return setOnceIntBytes(&journal.Sequence, value, propertyName, journalLocation)
	case propStatus:
		status, err := parseJournalStatusBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&journal.Status, status, propertyName, journalLocation)
	case propSummary:
		return setOnceTextBytes(&journal.Summary, value, params, propertyName, journalLocation)
	case propURL:
		return setOnceProperty(&journal.URL, string(value), propertyName, journalLocation)
	case propRRule:
		rule, err := rrule.ParseRRule(string(value))
		if err != nil {
			return fmt.Errorf("%w: %w", icalerr.ErrInvalidRRule, err)
		}
		return setOnceProperty(&journal.RRule, rule, propertyName, journalLocation)

	// Repeatable properties
	case propAttach:
		attachment, err := parseAttachmentBytes(value, params)
		if err != nil {
			return err
		}
		journal.Attach = append(journal.Attach, attachment)
		return nil
	case propAttendee:
		attendee, err := parseAttendeeBytes(value, params)
		if err != nil {
			return err
		}
		journal.Attendees = append(journal.Attendees, attendee)
	case propCategories:
		return appendTextListBytes(&journal.Categories, value)
	case propComment:
		return appendTextBytes(&journal.Comment, value, params)
	case propContact:
		return appendTextBytes(&journal.Contacts, value, params)
	case propDescription:
		return appendTextBytes(&journal.Description, value, params)
	case propExDate:
		return appendCommaSeparatedTimeBytes(&journal.ExceptionDates, value, params, propertyName, journalLocation, &p.sawLocalTZ)
	case propRelatedTo:
		return appendRelatedToBytes(&journal.Related, value, params)
	case propRDate:
		return appendRDateBytes(&journal.Rdate, value, params, propertyName, journalLocation, &p.sawLocalTZ)
	case propRequestStatus:
		journal.RequestStatus = append(journal.RequestStatus, string(value))
	default:
		return parseExtensionProperty(&journal.XProp, &journal.IANAProp, id, propertyName, value, params)
	}
	return nil
}

// validateJournal ensures that all required values are present for a journal.
func validateJournal(journal *model.Journal) error {
	if journal.UID == "" {
		return icalerr.ErrMissingJournalUIDProperty
	}
	if journal.DTStamp.IsZero() {
		return icalerr.ErrMissingJournalDTStampProperty
	}
	return validateRecurrence(journal.RRule, journal.DTStart.Form)
}
