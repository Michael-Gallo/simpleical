package ical

import (
	"fmt"
	"strings"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
)

const alarmLocation = "Alarm"

// parseAlarmProperty parses a single property line and adds it to the provided alarm.
func parseAlarmProperty(id propID, propertyName string, value []byte, params paramList, alarm *model.Alarm) error {
	switch id { //nolint:exhaustive // alarm handles its RFC 5545 + RFC 9074 properties; others reject RFC props or store extensions
	case propAction:
		action, err := parseAlarmActionBytes(value)
		if err != nil {
			return err
		}
		return setOnceProperty(&alarm.Action, action, propertyName, alarmLocation)
	case propTrigger:
		if alarm.Trigger.Duration != nil || alarm.Trigger.Absolute != nil {
			return errDuplicateProperty(propertyName, alarmLocation)
		}
		trigger, err := parseTriggerBytes(value, params)
		if err != nil {
			return err
		}
		alarm.Trigger = trigger
		return nil
	case propAttach:
		attachment, err := parseAttachmentBytes(value, params)
		if err != nil {
			return err
		}
		alarm.Attach = append(alarm.Attach, attachment)
		return nil
	case propDuration:
		return setOncePositiveDurationBytes(&alarm.Duration, value, propertyName, alarmLocation)
	case propDescription:
		return setOnceTextBytes(&alarm.Description, value, params, propertyName, alarmLocation)
	case propRepeat:
		return setOnceIntPtrBytes(&alarm.Repeat, value, propertyName, alarmLocation)
	case propSummary:
		return setOnceTextBytes(&alarm.Summary, value, params, propertyName, alarmLocation)
	case propAttendee:
		attendee, err := parseAttendeeBytes(value, params)
		if err != nil {
			return err
		}
		alarm.Attendees = append(alarm.Attendees, attendee)
	case propUID, propAcknowledged:
		// RFC 9074 sections 4 and 6: OPTIONAL, but MUST NOT occur more than once.
		if hasExtensionProperty(alarm.IANAProp, propertyName) {
			return errDuplicateProperty(propertyName, alarmLocation)
		}
		fallthrough
	case propRelatedTo:
		// RFC 9074 section 5 also permits repeated RELATED-TO properties.
		appendExtensionProperty(&alarm.XProp, &alarm.IANAProp, id, propertyName, value, params)
	default:
		if id != propXExtension && isRFCDefined(id) {
			return fmt.Errorf("%w: %s", icalerr.ErrPropertyNotAllowedInAlarm, propertyName)
		}
		appendExtensionProperty(&alarm.XProp, &alarm.IANAProp, id, propertyName, value, params)
	}
	return nil
}

// parseTriggerBytes defaults to DURATION. Absolute triggers require VALUE=DATE-TIME
// and cannot specify RELATED, including an explicit START (RFC 5545 3.8.6.3).
func parseTriggerBytes(value []byte, params paramList) (model.Trigger, error) {
	if len(params) == 0 {
		dur, err := parseDurationBytes(value)
		if err != nil {
			return model.Trigger{}, fmt.Errorf("%w: %w", icalerr.ErrInvalidAlarmTrigger, err)
		}
		return model.Trigger{Duration: &dur, Related: model.TriggerRelatedStart}, nil
	}
	kind, explicit := params.get(model.ParamValue)
	raw, hasRelated := params.get(model.ParamRelated)
	if kind == valueTypeDateTime || strings.EqualFold(kind, valueTypeDateTime) {
		if hasRelated {
			return model.Trigger{}, icalerr.ErrInvalidAlarmTrigger
		}
		dt, err := parseUTCDateTimeBytes(value, params, propTrigger, model.PropTrigger)
		if err != nil {
			return model.Trigger{}, fmt.Errorf("%w: %w", icalerr.ErrInvalidAlarmTrigger, err)
		}
		return model.Trigger{Absolute: &dt, Related: model.TriggerRelatedStart}, nil
	}
	if explicit && kind != valueTypeDuration && !strings.EqualFold(kind, valueTypeDuration) {
		return model.Trigger{}, icalerr.ErrInvalidAlarmTrigger
	}
	related := model.TriggerRelatedStart
	if hasRelated {
		if raw == string(model.TriggerRelatedStart) || strings.EqualFold(raw, string(model.TriggerRelatedStart)) {
			related = model.TriggerRelatedStart
		} else if raw == string(model.TriggerRelatedEnd) || strings.EqualFold(raw, string(model.TriggerRelatedEnd)) {
			related = model.TriggerRelatedEnd
		} else {
			return model.Trigger{}, icalerr.ErrInvalidAlarmTrigger
		}
	}
	dur, err := parseDurationBytes(value)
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
