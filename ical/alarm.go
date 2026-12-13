package ical

import (
	"fmt"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

const alarmLocation = "Alarm"

// propAcknowledged is the ACKNOWLEDGED property that RFC 9074 section 6 adds to VALARM.
const propAcknowledged = "ACKNOWLEDGED"

// parseAlarmProperty parses a single property line and adds it to the provided alarm.
func parseAlarmProperty(propertyName string, value string, params map[string]string, alarm *model.Alarm) error {
	switch propertyName {
	case model.PropAction:
		action, err := parseAlarmAction(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&alarm.Action, action, propertyName, alarmLocation)
	case model.PropTrigger:
		if alarm.Trigger.Duration != nil || alarm.Trigger.Absolute != nil {
			return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, alarmLocation)
		}
		trigger, err := parseTrigger(value, params)
		if err != nil {
			return err
		}
		alarm.Trigger = trigger
		return nil
	case model.PropAttach:
		attachment, err := parseAttachment(value, params)
		if err != nil {
			return err
		}
		alarm.Attach = append(alarm.Attach, *attachment)
		return nil
	case model.PropDuration:
		return setOncePositiveDurationProperty(&alarm.Duration, value, propertyName, alarmLocation)
	case model.PropDescription:
		return setOnceTextProperty(&alarm.Description, value, params, propertyName, alarmLocation)
	case model.PropRepeat:
		return setOnceIntPtrProperty(&alarm.Repeat, value, propertyName, alarmLocation)
	case model.PropSummary:
		return setOnceTextProperty(&alarm.Summary, value, params, propertyName, alarmLocation)
	case model.PropAttendee:
		attendee, err := parseAttendee(value, params)
		if err != nil {
			return err
		}
		alarm.Attendees = append(alarm.Attendees, *attendee)
	case model.PropUID, propAcknowledged:
		// RFC 9074 sections 4 and 6: OPTIONAL, but MUST NOT occur more than once.
		if hasExtensionProperty(alarm.IANAProp, propertyName) {
			return fmt.Errorf(icalerr.ErrDuplicatePropertyInComponentFormat, icalerr.ErrDuplicatePropertyInComponent, propertyName, alarmLocation)
		}
		appendExtensionProperty(&alarm.XProp, &alarm.IANAProp, propertyName, value, params)
	default:
		if isRFCDefinedProperty(propertyName) {
			return fmt.Errorf("%w: %s", icalerr.ErrPropertyNotAllowedInAlarm, propertyName)
		}
		appendExtensionProperty(&alarm.XProp, &alarm.IANAProp, propertyName, value, params)
	}
	return nil
}

// isRFCDefinedProperty reports whether name is a property defined by RFC 5545.
// Such names must not be accepted as iana-prop inside VALARM unless the alarm
// productions list them. UID and RELATED-TO are left out because RFC 9074
// (sections 4 and 5) allows them in VALARM; RELATED-TO may repeat.
func isRFCDefinedProperty(name string) bool {
	switch name {
	case model.PropAction,
		model.PropAttach,
		model.PropAttendee,
		model.PropCategories,
		model.PropClass,
		model.PropComment,
		model.PropCompleted,
		model.PropContact,
		model.PropCreated,
		model.PropDescription,
		model.PropDTEnd,
		model.PropDTStamp,
		model.PropDTStart,
		model.PropDue,
		model.PropDuration,
		model.PropExDate,
		model.PropFreeBusy,
		model.PropGeo,
		model.PropLastModified,
		model.PropLocation,
		model.PropOrganizer,
		model.PropPercentComplete,
		model.PropPriority,
		model.PropRDate,
		model.PropRecurrenceID,
		model.PropRepeat,
		model.PropRequestStatus,
		model.PropResources,
		model.PropRRule,
		model.PropSequence,
		model.PropStatus,
		model.PropSummary,
		model.PropTransp,
		model.PropTrigger,
		model.PropTZID,
		model.PropTZName,
		model.PropTZOffsetFrom,
		model.PropTZOffsetTo,
		model.PropTZURL,
		model.PropURL,
		model.PropCalscale,
		model.PropMethod,
		model.PropProdID,
		model.PropVersion:
		return true
	default:
		return false
	}
}

// parseTrigger defaults to DURATION. Absolute triggers require VALUE=DATE-TIME
// and cannot specify RELATED, including an explicit START (RFC 5545 3.8.6.3).
func parseTrigger(value string, params map[string]string) (model.Trigger, error) {
	kind, explicit := params[model.ParamValue]
	raw, hasRelated := params[model.ParamRelated]
	if strings.EqualFold(kind, "DATE-TIME") {
		if hasRelated {
			return model.Trigger{}, icalerr.ErrInvalidAlarmTrigger
		}
		dt, err := parseUTCDateTimeValue(value, params, model.PropTrigger)
		if err != nil {
			return model.Trigger{}, fmt.Errorf("%w: %w", icalerr.ErrInvalidAlarmTrigger, err)
		}
		return model.Trigger{Absolute: &dt, Related: model.TriggerRelatedStart}, nil
	}
	if explicit && !strings.EqualFold(kind, "DURATION") {
		return model.Trigger{}, icalerr.ErrInvalidAlarmTrigger
	}
	related := model.TriggerRelatedStart
	if hasRelated {
		related = model.TriggerRelated(strings.ToUpper(raw))
		if related != model.TriggerRelatedStart && related != model.TriggerRelatedEnd {
			return model.Trigger{}, icalerr.ErrInvalidAlarmTrigger
		}
	}
	dur, err := parseDuration(value)
	if err != nil {
		return model.Trigger{}, fmt.Errorf("%w: %w", icalerr.ErrInvalidAlarmTrigger, err)
	}
	return model.Trigger{Duration: &dur, Related: related}, nil
}

// validateAlarmAnchors checks relative triggers once the parent is complete.
// An explicit DTEND or DUE and a start plus duration both define an end.
func validateAlarmAnchors(alarms []model.Alarm, start, end model.DateTime, duration model.Duration) error {
	for i := range alarms {
		trigger := alarms[i].Trigger
		if trigger.Duration == nil {
			continue
		}
		if trigger.Related == model.TriggerRelatedEnd {
			if end.IsZero() && (start.IsZero() || duration.IsZero()) {
				return fmt.Errorf("%w: END requires DTEND, DUE or DTSTART with DURATION", icalerr.ErrInvalidAlarmTrigger)
			}
		} else if start.IsZero() {
			return fmt.Errorf("%w: START requires DTSTART", icalerr.ErrInvalidAlarmTrigger)
		}
	}
	return nil
}

// validateAlarm ensures that all required values are present for an alarm.
// Callers must have established that the action is one of AUDIO, DISPLAY, or
// EMAIL; alarms with any other action are discarded before reaching here.
//
//   - ACTION and TRIGGER are always required
//   - DURATION and REPEAT must both be present or both absent
//   - DISPLAY requires DESCRIPTION; forbids ATTACH, ATTENDEE, SUMMARY
//   - EMAIL requires DESCRIPTION, SUMMARY, and at least one ATTENDEE
//   - AUDIO may include at most one ATTACH; forbids DESCRIPTION, SUMMARY, ATTENDEE
func validateAlarm(alarm *model.Alarm) error {
	if alarm.Action == "" {
		return icalerr.ErrMissingAlarmActionProperty
	}
	if alarm.Trigger.Duration == nil && alarm.Trigger.Absolute == nil {
		return icalerr.ErrMissingAlarmTriggerProperty
	}

	hasDuration := !alarm.Duration.IsZero()
	hasRepeat := alarm.Repeat != nil
	if hasDuration != hasRepeat {
		return icalerr.ErrAlarmDurationRepeatCoupling
	}

	switch alarm.Action {
	case model.AlarmActionDisplay:
		if alarm.Description.Value == "" {
			return icalerr.ErrMissingAlarmDescriptionForDisplay
		}
		if len(alarm.Attach) > 0 {
			return icalerr.ErrAlarmAttachNotAllowedForDisplay
		}
		if len(alarm.Attendees) > 0 {
			return fmt.Errorf("%w: ATTENDEE", icalerr.ErrAlarmPropertyNotAllowed)
		}
		if alarm.Summary.Value != "" {
			return fmt.Errorf("%w: SUMMARY", icalerr.ErrAlarmPropertyNotAllowed)
		}
	case model.AlarmActionEmail:
		if alarm.Description.Value == "" {
			return icalerr.ErrMissingAlarmDescriptionForEmail
		}
		if alarm.Summary.Value == "" {
			return icalerr.ErrMissingAlarmSummaryForEmail
		}
		if len(alarm.Attendees) == 0 {
			return icalerr.ErrMissingAlarmAttendeesForEmail
		}
	case model.AlarmActionAudio:
		if len(alarm.Attach) > 1 {
			return icalerr.ErrAlarmAttachTooManyForAudio
		}
		if alarm.Description.Value != "" {
			return fmt.Errorf("%w: DESCRIPTION", icalerr.ErrAlarmPropertyNotAllowed)
		}
		if alarm.Summary.Value != "" {
			return fmt.Errorf("%w: SUMMARY", icalerr.ErrAlarmPropertyNotAllowed)
		}
		if len(alarm.Attendees) > 0 {
			return fmt.Errorf("%w: ATTENDEE", icalerr.ErrAlarmPropertyNotAllowed)
		}
	}

	return nil
}

// hasExtensionProperty reports whether props already holds a property named name.
func hasExtensionProperty(props []model.ExtensionProperty, name string) bool {
	for _, prop := range props {
		if prop.Name == name {
			return true
		}
	}
	return false
}
