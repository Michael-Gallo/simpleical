package test

import (
	_ "embed"
	"strings"
	"testing"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icaldur"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/michael-gallo/simpleical/rrule"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Spec regressions locked in while aligning the parser with RFC 5545.
// Compatibility tolerances (trailing whitespace on BEGIN/END, late calendar
// properties) live in calendar_test.go instead.

var (
	//go:embed test_data/spec_gaps/valid_class_x_name.ical
	testGapClassXNameInput string
	//go:embed test_data/spec_gaps/valid_alarm_unknown_action.ical
	testGapAlarmUnknownActionInput string
	//go:embed test_data/spec_gaps/valid_freebusy_fbtype_x_name.ical
	testGapFreeBusyFBTypeXNameInput string
	//go:embed test_data/spec_gaps/valid_rdate_period_tzid.ical
	testGapRDatePeriodTZIDInput string
	//go:embed test_data/spec_gaps/invalid_global_tzid_without_vtimezone.ical
	testGapGlobalTZIDWithoutVTimezoneInput string
	//go:embed test_data/spec_gaps/valid_alarm_repeat_zero_with_duration.ical
	testGapAlarmRepeatZeroWithDurationInput string

	//go:embed test_data/spec_gaps/invalid_display_alarm_with_attach.ical
	testGapDisplayAlarmWithAttachInput string
	//go:embed test_data/spec_gaps/invalid_tzid_on_date_value.ical
	testGapTZIDOnDateValueInput string
	//go:embed test_data/spec_gaps/valid_escaped_uid.ical
	testGapValidEscapedUIDInput string

	//go:embed test_data/spec_gaps/invalid_uid_escape.ical
	testGapInvalidUIDEscapeInput string
	//go:embed test_data/spec_gaps/invalid_rrule_without_start_todo.ical
	testGapInvalidRRuleWithoutStartTodoInput string

	//go:embed test_data/spec_gaps/invalid_rrule_without_start_journal.ical
	testGapInvalidRRuleWithoutStartJournalInput string

	//go:embed test_data/spec_gaps/invalid_rrule_without_start_method.ical
	testGapInvalidRRuleWithoutStartMethodInput string

	//go:embed test_data/spec_gaps/valid_date_ignores_time_parts.ical
	testGapValidDateIgnoresTimePartsInput string
	//go:embed test_data/spec_gaps/invalid_dtstart_text.ical
	testGapInvalidDTStartTextInput string

	//go:embed test_data/spec_gaps/invalid_dtstart_empty_value.ical
	testGapInvalidDTStartEmptyValueInput string

	//go:embed test_data/spec_gaps/invalid_observance_tzid.ical
	testGapInvalidObservanceTZIDInput string

	//go:embed test_data/spec_gaps/invalid_stamp_date_type.ical
	testGapInvalidStampDateTypeInput string
	//go:embed test_data/spec_gaps/invalid_implicit_absolute_trigger.ical
	testGapInvalidImplicitAbsoluteTriggerInput string

	//go:embed test_data/spec_gaps/invalid_alarm_missing_end.ical
	testGapInvalidAlarmMissingEndInput string

	//go:embed test_data/spec_gaps/invalid_absolute_related.ical
	testGapInvalidAbsoluteRelatedInput string

	//go:embed test_data/spec_gaps/invalid_todo_alarm_missing_start.ical
	testGapInvalidTodoAlarmMissingStartInput string

	//go:embed test_data/spec_gaps/invalid_todo_alarm_missing_due.ical
	testGapInvalidTodoAlarmMissingDueInput string

	//go:embed test_data/spec_gaps/valid_alarm_anchors.ical
	testGapValidAlarmAnchorsInput string
	//go:embed test_data/spec_gaps/invalid_event_due.ical
	testGapInvalidEventDueInput string

	//go:embed test_data/spec_gaps/invalid_unknown_component_end.ical
	testGapInvalidUnknownComponentEndInput string
)

func TestClassAcceptsXName(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapClassXNameInput))
	require.NoError(t, err)
	assert.Equal(t, model.Class("X-CORPORATE"), cal.Events[0].Class)
}

func TestUnrecognizedAlarmActionDropsAlarm(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapAlarmUnknownActionInput))
	require.NoError(t, err)
	require.Len(t, cal.Events, 1)
	assert.Empty(t, cal.Events[0].Alarms, "the alarm is ignored but the event it sits in still parses")
}

func TestFreeBusyTypeAcceptsXName(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapFreeBusyFBTypeXNameInput))
	require.NoError(t, err)
	require.Len(t, cal.FreeBusys[0].FreeBusy, 1)
	assert.Equal(t, model.FreeBusyStatus("X-MOVIE-NIGHT"), cal.FreeBusys[0].FreeBusy[0].FBType)
}

func TestRDatePeriodAcceptsTZID(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapRDatePeriodTZIDInput))
	require.NoError(t, err)
	require.Len(t, cal.Events[0].Rdate, 1)
	period := cal.Events[0].Rdate[0].Period
	require.NotNil(t, period)
	assert.Equal(t, model.DateTimeFormLocalTZ, period.Start.Form)
	assert.Equal(t, "America/New_York", period.Start.TZID)
	assert.Equal(t, "America/New_York", period.End.TZID)
}

func TestGlobalTZIDRequiresVTimezone(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testGapGlobalTZIDWithoutVTimezoneInput))
	require.ErrorIs(t, err, icalerr.ErrUnknownTZID)
}

func TestAlarmRepeatZeroWithDuration(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapAlarmRepeatZeroWithDurationInput))
	require.NoError(t, err)
	require.Len(t, cal.Events[0].Alarms, 1)
	require.NotNil(t, cal.Events[0].Alarms[0].Repeat)
	assert.Equal(t, 0, *cal.Events[0].Alarms[0].Repeat)
}

func TestAttachRejectedOnDisplayAlarm(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testGapDisplayAlarmWithAttachInput))
	require.ErrorIs(t, err, icalerr.ErrAlarmAttachNotAllowedForDisplay)
}

func TestTZIDRejectedOnDateValue(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testGapTZIDOnDateValueInput))
	require.ErrorIs(t, err, icaldur.ErrTZIDWithUTC)
}

// UID and RELATED-TO refer to the same identifier using TEXT (3.8.4.5 and 3.8.4.7).
func TestEscapedUID(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapValidEscapedUIDInput))
	require.NoError(t, err)
	require.Len(t, cal.Events, 2)
	require.Len(t, cal.Events[1].Related, 1)
	assert.Equal(t, "vevent,id@example.com", cal.Events[0].UID)
	assert.Equal(t, cal.Events[0].UID, cal.Events[1].Related[0].Value)
	assert.Equal(t, "vtodo,id@example.com", cal.Todos[0].UID)
	assert.Equal(t, "vjournal,id@example.com", cal.Journals[0].UID)
	assert.Equal(t, "vfreebusy,id@example.com", cal.FreeBusys[0].UID)

	_, err = ical.ReadSingle(strings.NewReader(testGapInvalidUIDEscapeInput))
	require.ErrorIs(t, err, icalerr.ErrInvalidTextEscape)
}

// RFC 5545 section 3.8.2.4 requires DTSTART whenever RRULE is present.
func TestRecurrenceRequiresStart(t *testing.T) {
	for name, input := range map[string]string{
		"VEVENT with METHOD": testGapInvalidRRuleWithoutStartMethodInput,
		"VTODO":              testGapInvalidRRuleWithoutStartTodoInput,
		"VJOURNAL":           testGapInvalidRRuleWithoutStartJournalInput,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(input))
			require.ErrorIs(t, err, icalerr.ErrRRuleRequiresDTStart)
		})
	}
}

// RFC 5545 section 3.3.10 requires readers to ignore time parts with DATE,
// even when the rule appears before the start.
func TestDateIgnoresTimeParts(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testGapValidDateIgnoresTimePartsInput))
	require.NoError(t, err)
	for _, rule := range []*rrule.RRule{cal.Events[0].RRule, cal.Todos[0].RRule, cal.Journals[0].RRule} {
		require.NotNil(t, rule)
		assert.Nil(t, rule.ByHour)
		assert.Nil(t, rule.ByMinute)
		assert.Nil(t, rule.BySecond)
		assert.Equal(t, []int{1}, rule.ByMonth)
	}
}

// A declared type must be allowed even if the bytes look like a valid DATE-TIME.
func TestExplicitDateValueTypes(t *testing.T) {
	for name, input := range map[string]string{
		"DTSTART as TEXT":     testGapInvalidDTStartTextInput,
		"DTSTART empty VALUE": testGapInvalidDTStartEmptyValueInput,
		"DTSTAMP as DATE":     testGapInvalidStampDateTypeInput,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(input))
			require.ErrorIs(t, err, icalerr.ErrParseErrorInComponent)
		})
	}
}

// RFC 5545 section 3.8.2.4 requires local time without TZID in an observance.
func TestObservanceStartRejectsTZID(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testGapInvalidObservanceTZIDInput))
	require.ErrorIs(t, err, icalerr.ErrTimezoneLocalTimeRequired)
}

// RFC 5545 section 3.8.6.3 distinguishes absolute and relative triggers
// and requires the parent to define the time a relative trigger refers to.
func TestAlarmTriggerRequirements(t *testing.T) {
	for name, input := range map[string]string{
		"absolute without VALUE": testGapInvalidImplicitAbsoluteTriggerInput,
		"absolute with RELATED":  testGapInvalidAbsoluteRelatedInput,
		"event without end":      testGapInvalidAlarmMissingEndInput,
		"todo without start":     testGapInvalidTodoAlarmMissingStartInput,
		"todo without due":       testGapInvalidTodoAlarmMissingDueInput,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ical.ReadSingle(strings.NewReader(input))
			require.ErrorIs(t, err, icalerr.ErrInvalidAlarmTrigger)
		})
	}

	cal, err := ical.ReadSingle(strings.NewReader(testGapValidAlarmAnchorsInput))
	require.NoError(t, err)
	assert.Equal(t, model.TriggerRelatedEnd, cal.Events[0].Alarms[0].Trigger.Related)
	assert.Equal(t, model.TriggerRelatedEnd, cal.Todos[0].Alarms[0].Trigger.Related)
	require.NotNil(t, cal.Todos[1].Alarms[0].Trigger.Absolute)
}

// DUE belongs to VTODO (3.8.2.3). A known property in the wrong component
// must not be preserved as an unknown IANA extension.
func TestMisplacedEventDue(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testGapInvalidEventDueInput))
	require.ErrorIs(t, err, icalerr.ErrPropertyNotAllowed)
	calendars, problems, err := ical.ReadLenient(strings.NewReader(testGapInvalidEventDueInput))
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Equal(t, "DUE", problems[0].Property)
	assert.Empty(t, calendars[0].Events[0].IANAProp)
}

// Ignoring an unknown component still requires its END to match its BEGIN.
func TestMismatchedUnknownComponentEnd(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testGapInvalidUnknownComponentEndInput))
	require.ErrorIs(t, err, icalerr.ErrUnexpectedEndBlock)
	_, _, err = ical.ReadLenient(strings.NewReader(testGapInvalidUnknownComponentEndInput))
	require.ErrorIs(t, err, icalerr.ErrUnexpectedEndBlock)
}
