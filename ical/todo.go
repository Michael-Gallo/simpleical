package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
)

const todoLocation = "Todo"

// parseTodoProperty parses a single iCalendar TODO property line and applies it to the provided Todo.
func (p *parser) parseTodoProperty(id propID, propertyName string, value []byte, params paramList, todo *model.Todo) error {
	switch id { //nolint:exhaustive // todo handles its RFC 5545 properties; others delegate to parseExtensionProperty
	case propDTStamp:
		return setOnceUTCTimeBytes(&todo.DTStamp, value, params, id, propertyName, todoLocation)
	case propUID:
		return setOnceUIDBytes(&todo.UID, value, todoLocation)
	case propClass:
		class, err := parseClassBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&todo.Class, class, propertyName, todoLocation)
	case propCompleted:
		return setOnceUTCTimeBytes(&todo.Completed, value, params, id, propertyName, todoLocation)
	case propCreated:
		return setOnceUTCTimeBytes(&todo.Created, value, params, id, propertyName, todoLocation)
	case propDescription:
		return setOnceTextBytes(&todo.Description, value, params, propertyName, todoLocation)
	case propDTStart:
		return setOnceTimeBytes(&todo.DTStart, value, params, id, propertyName, todoLocation, &p.sawLocalTZ)
	case propDue:
		if !todo.Duration.IsZero() {
			return icalerr.ErrInvalidDurationPropertyDue
		}
		return setOnceTimeBytes(&todo.Due, value, params, id, propertyName, todoLocation, &p.sawLocalTZ)
	case propDuration:
		if !todo.Due.IsZero() {
			return icalerr.ErrInvalidDurationPropertyDue
		}
		return setOncePositiveDurationBytes(&todo.Duration, value, propertyName, todoLocation)

	case propGeo:
		if todo.Geo != nil {
			return errDuplicateProperty(propertyName, todoLocation)
		}
		geo, err := parseGeoBytes(value)
		if err != nil {
			return err
		}
		todo.Geo = &geo
	case propLastModified:
		return setOnceUTCTimeBytes(&todo.LastModified, value, params, id, propertyName, todoLocation)
	case propLocation:
		return setOnceTextBytes(&todo.Location, value, params, propertyName, todoLocation)
	case propOrganizer:
		organizer, err := parseOrganizerBytes(value, params)
		if err != nil {
			return err
		}
		return setOnceProperty(&todo.Organizer, organizer, propertyName, todoLocation)
	case propPercentComplete:
		return setOnceBoundedIntBytes(&todo.PercentComplete, value, 0, 100, icalerr.ErrInvalidPercentComplete, propertyName, todoLocation)
	case propPriority:
		return setOnceBoundedIntBytes(&todo.Priority, value, 0, 9, icalerr.ErrInvalidPriority, propertyName, todoLocation)
	case propRecurrenceID:
		if err := setOnceTimeBytes(&todo.RecurrenceID, value, params, id, propertyName, todoLocation, &p.sawLocalTZ); err != nil {
			return err
		}
		rangeParam, err := parseRecurrenceIDRange(params)
		if err != nil {
			todo.RecurrenceID = model.DateTime{} // undo, so the property is dropped as a whole
			return err
		}
		todo.RecurrenceIDRange = rangeParam
		p.sawRecurrenceID = true
		return nil
	case propSequence:
		return setOnceIntBytes(&todo.Sequence, value, propertyName, todoLocation)
	case propStatus:
		status, err := parseTodoStatusBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&todo.Status, status, propertyName, todoLocation)
	case propSummary:
		return setOnceTextBytes(&todo.Summary, value, params, propertyName, todoLocation)
	case propRRule:
		rule, err := rrule.ParseRRule(string(value))
		if err != nil {
			return fmt.Errorf("%w: %w", icalerr.ErrInvalidRRule, err)
		}
		return setOnceProperty(&todo.RRule, rule, propertyName, todoLocation)
	case propTransp:
		return icalerr.ErrTodoTranspNotAllowed
	case propURL:
		return setOnceProperty(&todo.URL, string(value), propertyName, todoLocation)

	// Repeatable properties
	case propAttach:
		attachment, err := parseAttachmentBytes(value, params)
		if err != nil {
			return err
		}
		todo.Attach = append(todo.Attach, attachment)
		return nil
	case propAttendee:
		attendee, err := parseAttendeeBytes(value, params)
		if err != nil {
			return err
		}
		todo.Attendees = append(todo.Attendees, attendee)
	case propCategories:
		return appendTextListBytes(&todo.Categories, value)
	case propComment:
		return appendTextBytes(&todo.Comment, value, params)
	case propContact:
		return appendTextBytes(&todo.Contacts, value, params)
	case propExDate:
		return appendCommaSeparatedTimeBytes(&todo.ExceptionDates, value, params, propertyName, todoLocation, &p.sawLocalTZ)
	case propRequestStatus:
		todo.RequestStatus = append(todo.RequestStatus, string(value))
	case propRelatedTo:
		return appendRelatedToBytes(&todo.Related, value, params)
	case propResources:
		return appendTextListBytes(&todo.Resources, value)
	case propRDate:
		return appendRDateBytes(&todo.Rdate, value, params, propertyName, todoLocation, &p.sawLocalTZ)
	default:
		return parseExtensionProperty(&todo.XProp, &todo.IANAProp, id, propertyName, value, params)
	}
	return nil
}

// validateTodo ensures that all required values are present for a todo.
// Per RFC 5545: If 'duration' appears in a 'todoprop', then 'dtstart' MUST also appear,
// and 'due' and 'duration' MUST NOT occur in the same 'todoprop'.
// DTstamp and uid are always required.
func validateTodo(todo *model.Todo) error {
	if todo.UID == "" {
		return icalerr.ErrMissingTodoUIDProperty
	}
	if todo.DTStamp.IsZero() {
		return icalerr.ErrMissingTodoDTStampProperty
	}
	if err := validateRecurrence(todo.RRule, todo.DTStart.Form); err != nil {
		return err
	}

	if !todo.Duration.IsZero() {
		if todo.DTStart.IsZero() {
			return icalerr.ErrDurationRequiresDTStart
		}
		if !todo.Due.IsZero() {
			return icalerr.ErrInvalidDurationPropertyDue
		}
	}

	if err := validateStartEnd(todo.DTStart, todo.Due); err != nil {
		return err
	}
	if len(todo.Alarms) != 0 {
		return validateAlarmAnchors(todo.Alarms, todo.DTStart, todo.Due, todo.Duration)
	}
	return nil
}
