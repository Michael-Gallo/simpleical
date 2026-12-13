package ical

import (
	"github.com/michael-gallo/simpleical/model"
)

// Structural and non-RFC-5545 property names matched alongside model.Prop* tokens.
const (
	propNameBegin = "BEGIN"
	propNameEnd   = "END"
	// propAcknowledgedName is the ACKNOWLEDGED property that RFC 9074 section 6 adds to VALARM.
	propAcknowledgedName = "ACKNOWLEDGED"
	calendarLocation     = "VCALENDAR"
)

// propID uniquely identifies every known iCalendar property name so content-line
// parsing classifies a property once and downstream duplicate checks, component
// dispatch, and RFC-5545 membership checks avoid repeated string comparisons.
type propID uint8

const (
	propUnknown propID = iota
	propBegin
	propEnd

	// RFC 5545 properties (all 46). Keep this contiguous range from propAction
	// through propVersion so isRFCDefined is a single range check.
	propAction
	propAttach
	propAttendee
	propCategories
	propClass
	propComment
	propCompleted
	propContact
	propCreated
	propDescription
	propDTEnd
	propDTStamp
	propDTStart
	propDue
	propDuration
	propExDate
	propFreeBusy
	propGeo
	propLastModified
	propLocation
	propOrganizer
	propPercentComplete
	propPriority
	propRDate
	propRecurrenceID
	propRelatedTo
	propRepeat
	propRequestStatus
	propResources
	propRRule
	propSequence
	propStatus
	propSummary
	propTransp
	propTrigger
	propTZID
	propTZName
	propTZOffsetFrom
	propTZOffsetTo
	propTZURL
	propUID
	propURL
	propCalscale
	propMethod
	propProdID
	propVersion

	// Extensions recognized specially or preserved verbatim.
	propAcknowledged
	propXExtension
	propIANAExtension
)

// propNames maps known propIDs to their canonical uppercase string constants
// so parsing standard properties never allocates a string for the property name.
var propNames = [...]string{
	propBegin:           propNameBegin,
	propEnd:             propNameEnd,
	propAction:          model.PropAction,
	propAttach:          model.PropAttach,
	propAttendee:        model.PropAttendee,
	propCategories:      model.PropCategories,
	propClass:           model.PropClass,
	propComment:         model.PropComment,
	propCompleted:       model.PropCompleted,
	propContact:         model.PropContact,
	propCreated:         model.PropCreated,
	propDescription:     model.PropDescription,
	propDTEnd:           model.PropDTEnd,
	propDTStamp:         model.PropDTStamp,
	propDTStart:         model.PropDTStart,
	propDue:             model.PropDue,
	propDuration:        model.PropDuration,
	propExDate:          model.PropExDate,
	propFreeBusy:        model.PropFreeBusy,
	propGeo:             model.PropGeo,
	propLastModified:    model.PropLastModified,
	propLocation:        model.PropLocation,
	propOrganizer:       model.PropOrganizer,
	propPercentComplete: model.PropPercentComplete,
	propPriority:        model.PropPriority,
	propRDate:           model.PropRDate,
	propRecurrenceID:    model.PropRecurrenceID,
	propRelatedTo:       model.PropRelatedTo,
	propRepeat:          model.PropRepeat,
	propRequestStatus:   model.PropRequestStatus,
	propResources:       model.PropResources,
	propRRule:           model.PropRRule,
	propSequence:        model.PropSequence,
	propStatus:          model.PropStatus,
	propSummary:         model.PropSummary,
	propTransp:          model.PropTransp,
	propTrigger:         model.PropTrigger,
	propTZID:            model.PropTZID,
	propTZName:          model.PropTZName,
	propTZOffsetFrom:    model.PropTZOffsetFrom,
	propTZOffsetTo:      model.PropTZOffsetTo,
	propTZURL:           model.PropTZURL,
	propUID:             model.PropUID,
	propURL:             model.PropURL,
	propCalscale:        model.PropCalscale,
	propMethod:          model.PropMethod,
	propProdID:          model.PropProdID,
	propVersion:         model.PropVersion,
	propAcknowledged:    propAcknowledgedName,
}

// isRFCDefined reports whether id names one of the 46 properties defined by RFC 5545.
func isRFCDefined(id propID) bool {
	return id >= propAction && id <= propVersion
}

// lookupPropIDBytes resolves an already-uppercased ASCII property name to its propID.
// Converting []byte in a switch header does not allocate in Go.
func lookupPropIDBytes(name []byte) propID {
	if len(name) >= 2 && name[0] == 'X' && name[1] == '-' {
		return propXExtension
	}
	switch string(name) {
	case propNameBegin:
		return propBegin
	case propNameEnd:
		return propEnd
	case model.PropDTStart:
		return propDTStart
	case model.PropDTEnd:
		return propDTEnd
	case model.PropDTStamp:
		return propDTStamp
	case model.PropUID:
		return propUID
	case model.PropSummary:
		return propSummary
	case model.PropDescription:
		return propDescription
	case model.PropLocation:
		return propLocation
	case model.PropStatus:
		return propStatus
	case model.PropSequence:
		return propSequence
	case model.PropTransp:
		return propTransp
	case model.PropClass:
		return propClass
	case model.PropCreated:
		return propCreated
	case model.PropLastModified:
		return propLastModified
	case model.PropOrganizer:
		return propOrganizer
	case model.PropAttendee:
		return propAttendee
	case model.PropCategories:
		return propCategories
	case model.PropComment:
		return propComment
	case model.PropContact:
		return propContact
	case model.PropAttach:
		return propAttach
	case model.PropRRule:
		return propRRule
	case model.PropExDate:
		return propExDate
	case model.PropRDate:
		return propRDate
	case model.PropRecurrenceID:
		return propRecurrenceID
	case model.PropDuration:
		return propDuration
	case model.PropPriority:
		return propPriority
	case model.PropGeo:
		return propGeo
	case model.PropURL:
		return propURL
	case model.PropRelatedTo:
		return propRelatedTo
	case model.PropResources:
		return propResources
	case model.PropRequestStatus:
		return propRequestStatus
	case model.PropAction:
		return propAction
	case model.PropTrigger:
		return propTrigger
	case model.PropRepeat:
		return propRepeat
	case model.PropDue:
		return propDue
	case model.PropCompleted:
		return propCompleted
	case model.PropPercentComplete:
		return propPercentComplete
	case model.PropFreeBusy:
		return propFreeBusy
	case model.PropTZID:
		return propTZID
	case model.PropTZName:
		return propTZName
	case model.PropTZOffsetFrom:
		return propTZOffsetFrom
	case model.PropTZOffsetTo:
		return propTZOffsetTo
	case model.PropTZURL:
		return propTZURL
	case model.PropProdID:
		return propProdID
	case model.PropVersion:
		return propVersion
	case model.PropCalscale:
		return propCalscale
	case model.PropMethod:
		return propMethod
	case propAcknowledgedName:
		return propAcknowledged
	default:
		return propIANAExtension
	}
}

// propertyBit is one bit per property that some component allows only once.
type propertyBit uint64

const (
	bitProdID propertyBit = 1 << iota
	bitVersion
	bitCalscale
	bitMethod
	bitDTStamp
	bitUID
	bitDTStart
	bitClass
	bitCreated
	bitDescription
	bitGeo
	bitLastModified
	bitLocation
	bitOrganizer
	bitPriority
	bitSequence
	bitStatus
	bitSummary
	bitTransp
	bitURL
	bitRecurrenceID
	bitDTEnd
	bitDuration
	bitCompleted
	bitPercentComplete
	bitDue
	bitContact
	bitTZID
	bitTZURL
	bitTZOffsetFrom
	bitTZOffsetTo
	bitAction
	bitTrigger
	bitRepeat
)

// The properties each component allows at most once (RFC 5545 section 3.6).
// RRULE is left out: the RFC only says it SHOULD NOT repeat, and the
// component parsers already reject a second one.
const (
	calendarOnce = bitProdID | bitVersion | bitCalscale | bitMethod
	eventOnce    = bitDTStamp | bitUID | bitDTStart | bitClass | bitCreated | bitDescription | bitGeo |
		bitLastModified | bitLocation | bitOrganizer | bitPriority | bitSequence | bitStatus | bitSummary |
		bitTransp | bitURL | bitRecurrenceID | bitDTEnd | bitDuration
	todoOnce = bitDTStamp | bitUID | bitClass | bitCompleted | bitCreated | bitDescription | bitDTStart |
		bitGeo | bitLastModified | bitLocation | bitOrganizer | bitPercentComplete | bitPriority |
		bitRecurrenceID | bitSequence | bitStatus | bitSummary | bitURL | bitDue | bitDuration
	// DESCRIPTION may repeat in a VJOURNAL.
	journalOnce = bitDTStamp | bitUID | bitClass | bitCreated | bitDTStart | bitLastModified | bitOrganizer |
		bitRecurrenceID | bitSequence | bitStatus | bitSummary | bitURL
	// CONTACT may occur only once in a VFREEBUSY, unlike other components.
	freeBusyOnce   = bitDTStamp | bitUID | bitContact | bitDTStart | bitDTEnd | bitOrganizer | bitURL
	timezoneOnce   = bitTZID | bitLastModified | bitTZURL
	observanceOnce = bitDTStart | bitTZOffsetTo | bitTZOffsetFrom
	alarmOnce      = bitAction | bitTrigger | bitDuration | bitRepeat | bitDescription | bitSummary
)

// propBits maps each propID to its single-occurrence propertyBit, or 0 if no
// component restricts it to one occurrence.
var propBits = [propIANAExtension + 1]propertyBit{
	propProdID:          bitProdID,
	propVersion:         bitVersion,
	propCalscale:        bitCalscale,
	propMethod:          bitMethod,
	propDTStamp:         bitDTStamp,
	propUID:             bitUID,
	propDTStart:         bitDTStart,
	propClass:           bitClass,
	propCreated:         bitCreated,
	propDescription:     bitDescription,
	propGeo:             bitGeo,
	propLastModified:    bitLastModified,
	propLocation:        bitLocation,
	propOrganizer:       bitOrganizer,
	propPriority:        bitPriority,
	propSequence:        bitSequence,
	propStatus:          bitStatus,
	propSummary:         bitSummary,
	propTransp:          bitTransp,
	propURL:             bitURL,
	propRecurrenceID:    bitRecurrenceID,
	propDTEnd:           bitDTEnd,
	propDuration:        bitDuration,
	propCompleted:       bitCompleted,
	propPercentComplete: bitPercentComplete,
	propDue:             bitDue,
	propContact:         bitContact,
	propTZID:            bitTZID,
	propTZURL:           bitTZURL,
	propTZOffsetFrom:    bitTZOffsetFrom,
	propTZOffsetTo:      bitTZOffsetTo,
	propAction:          bitAction,
	propTrigger:         bitTrigger,
	propRepeat:          bitRepeat,
}

// stateOnce maps each parserState to the bitmask of properties allowed at most once.
var stateOnce = [stateFinished + 1]propertyBit{
	stateCalendar: calendarOnce,
	stateEvent:    eventOnce,
	stateTimezone: timezoneOnce,
	stateTodo:     todoOnce,
	stateJournal:  journalOnce,
	stateFreebusy: freeBusyOnce,
	stateAlarm:    alarmOnce,
	stateStandard: observanceOnce,
	stateDaylight: observanceOnce,
}

// stateLocation maps each parserState to the component name used in duplicate errors.
var stateLocation = [stateFinished + 1]string{
	stateCalendar: calendarLocation,
	stateEvent:    eventLocation,
	stateTimezone: timezoneLocation,
	stateTodo:     todoLocation,
	stateJournal:  journalLocation,
	stateFreebusy: freeBusyLocation,
	stateAlarm:    alarmLocation,
	stateStandard: timezoneLocation,
	stateDaylight: timezoneLocation,
}

// seenProperties records which single-occurrence properties the open
// components already had. The component parsers detect a duplicate by finding
// the field already set, which misses a first value that is the zero value,
// such as SEQUENCE:0 or an empty SUMMARY; this catches those.
type seenProperties struct {
	calendar  propertyBit
	component propertyBit // the open VEVENT, VTODO, VJOURNAL, VFREEBUSY or VTIMEZONE
	sub       propertyBit // the open VALARM, STANDARD or DAYLIGHT
}

// begin forgets the properties of the previous component at state's level.
func (s *seenProperties) begin(state parserState) {
	switch state { //nolint:exhaustive // only states that open a component reset anything
	case stateEvent, stateTodo, stateJournal, stateFreebusy, stateTimezone:
		s.component = 0
	case stateAlarm, stateStandard, stateDaylight:
		s.sub = 0
	}
}

// slot returns the bitmask tracking single-occurrence properties for state.
func (s *seenProperties) slot(state parserState) *propertyBit {
	switch state { //nolint:exhaustive // calendar uses calendar, sub-components use sub, all other components use component
	case stateCalendar:
		return &s.calendar
	case stateAlarm, stateStandard, stateDaylight:
		return &s.sub
	default:
		return &s.component
	}
}

// markID records id in the component open in state and returns the marked bit
// (0 if not restricted), or a duplicate error if already present.
func (s *seenProperties) markID(state parserState, id propID) (propertyBit, error) {
	bit := propBits[id]
	if bit&stateOnce[state] == 0 {
		return 0, nil
	}
	seen := s.slot(state)
	if *seen&bit != 0 {
		return 0, errDuplicateProperty(propNames[id], stateLocation[state])
	}
	*seen |= bit
	return bit, nil
}

// unmark clears bit in the component open in state after a property line fails
// validation, allowing a later valid occurrence in ReadLenient.
func (s *seenProperties) unmark(state parserState, bit propertyBit) {
	if bit != 0 {
		*s.slot(state) &^= bit
	}
}
