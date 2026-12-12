package ical

import (
	"fmt"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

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

// propertyBitFor returns the bit for an upper-case property name, or 0 if no
// component limits that property to one occurrence.
func propertyBitFor(name string) propertyBit {
	switch name {
	case model.PropProdID:
		return bitProdID
	case model.PropVersion:
		return bitVersion
	case model.PropCalscale:
		return bitCalscale
	case model.PropMethod:
		return bitMethod
	case model.PropDTStamp:
		return bitDTStamp
	case model.PropUID:
		return bitUID
	case model.PropDTStart:
		return bitDTStart
	case model.PropClass:
		return bitClass
	case model.PropCreated:
		return bitCreated
	case model.PropDescription:
		return bitDescription
	case model.PropGeo:
		return bitGeo
	case model.PropLastModified:
		return bitLastModified
	case model.PropLocation:
		return bitLocation
	case model.PropOrganizer:
		return bitOrganizer
	case model.PropPriority:
		return bitPriority
	case model.PropSequence:
		return bitSequence
	case model.PropStatus:
		return bitStatus
	case model.PropSummary:
		return bitSummary
	case model.PropTransp:
		return bitTransp
	case model.PropURL:
		return bitURL
	case model.PropRecurrenceID:
		return bitRecurrenceID
	case model.PropDTEnd:
		return bitDTEnd
	case model.PropDuration:
		return bitDuration
	case model.PropCompleted:
		return bitCompleted
	case model.PropPercentComplete:
		return bitPercentComplete
	case model.PropDue:
		return bitDue
	case model.PropContact:
		return bitContact
	case model.PropTZID:
		return bitTZID
	case model.PropTZURL:
		return bitTZURL
	case model.PropTZOffsetFrom:
		return bitTZOffsetFrom
	case model.PropTZOffsetTo:
		return bitTZOffsetTo
	case model.PropAction:
		return bitAction
	case model.PropTrigger:
		return bitTrigger
	case model.PropRepeat:
		return bitRepeat
	}
	return 0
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

// mark records propertyName in the component open in state and returns a
// duplicate error if that component allows it only once and already has it.
func (s *seenProperties) mark(state parserState, propertyName string) error {
	bit := propertyBitFor(propertyName)
	if bit == 0 {
		return nil
	}
	var seen *propertyBit
	var once propertyBit
	var location string
	switch state {
	case stateCalendar:
		seen, once, location = &s.calendar, calendarOnce, "VCALENDAR"
	case stateEvent:
		seen, once, location = &s.component, eventOnce, eventLocation
	case stateTodo:
		seen, once, location = &s.component, todoOnce, todoLocation
	case stateJournal:
		seen, once, location = &s.component, journalOnce, journalLocation
	case stateFreebusy:
		seen, once, location = &s.component, freeBusyOnce, freeBusyLocation
	case stateTimezone:
		seen, once, location = &s.component, timezoneOnce, timezoneLocation
	case stateStandard, stateDaylight:
		seen, once, location = &s.sub, observanceOnce, timezoneLocation
	case stateAlarm:
		seen, once, location = &s.sub, alarmOnce, alarmLocation
	case stateSkipComponent, stateFinished:
		return nil
	}
	if bit&once == 0 {
		return nil
	}
	if *seen&bit != 0 {
		return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, location)
	}
	*seen |= bit
	return nil
}
