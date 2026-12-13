package test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// test to ensure that we get the same result from a file reader as we do from a string reader
func TestReadSingleFromFile(t *testing.T) {
	file, err := os.Open("test_data/calendar/valid_calendar.ical")
	require.NoError(t, err)
	defer file.Close()

	calendarFromFile, err := ical.ReadSingle(file)
	require.NoError(t, err)
	calendarFromString, err := ical.ReadSingle(strings.NewReader(testValidCalendarInput))
	require.NoError(t, err)
	assert.Equal(t, *calendarFromFile, *calendarFromString)
}

// test to ensure that Read gets the same result from a file reader as it does from a string reader
func TestReadFromFile(t *testing.T) {
	file, err := os.Open("test_data/calendar/valid_multiple_calendars.ical")
	require.NoError(t, err)
	defer file.Close()

	calendarsFromFile, err := ical.Read(file)
	require.NoError(t, err)
	calendarsFromString, err := ical.Read(strings.NewReader(testMultipleCalendarsInput))
	require.NoError(t, err)
	assert.Equal(t, calendarsFromFile, calendarsFromString)
}

// text wraps s as a TEXT property value with no parameters.
func text(s string) model.TextValue {
	return model.TextValue{Value: s}
}

// texts wraps each string as a TEXT property value with no parameters.
func texts(ss ...string) []model.TextValue {
	out := make([]model.TextValue, len(ss))
	for i, s := range ss {
		out[i] = model.TextValue{Value: s}
	}
	return out
}

// related wraps each string as a RELATED-TO value with no RELTYPE.
func related(ss ...string) []model.RelatedToValue {
	out := make([]model.RelatedToValue, len(ss))
	for i, s := range ss {
		out[i] = model.RelatedToValue{Value: s}
	}
	return out
}

// utcDT builds a UTC DATE-TIME at the given wall-clock components.
func utcDT(year int, month time.Month, day, hour, minute, sec int) model.DateTime {
	return model.NewUTCDateTime(time.Date(year, month, day, hour, minute, sec, 0, time.UTC))
}

// floatDT builds a floating DATE-TIME on the first of month at hour:00:00.
func floatDT(year int, month time.Month, hour int) model.DateTime {
	return model.NewFloatingDateTime(time.Date(year, month, 1, hour, 0, 0, 0, time.UTC))
}

// localDT builds a DATE-TIME with TZID tzid and the given local components.
func localDT(tzid string, year int, month time.Month, day, hour, minute, sec int) model.DateTime {
	return model.NewLocalTZDateTime(time.Date(year, month, day, hour, minute, sec, 0, time.UTC), tzid)
}

// dateDT builds an all-day DATE value on 2007-month-day.
func dateDT(month time.Month, day int) model.DateTime {
	return model.NewDate(time.Date(2007, month, day, 0, 0, 0, 0, time.UTC))
}

// rdateUTC builds an RDATE DATE-TIME value in UTC.
func rdateUTC(year int, month time.Month, day, hour, minute int) model.RecurrenceDate {
	dt := utcDT(year, month, day, hour, minute, 0)
	return model.RecurrenceDate{DateTime: &dt}
}

// triggerStart builds a duration TRIGGER related to the start of the parent component.
func triggerStart(d time.Duration) model.Trigger {
	return model.Trigger{Duration: &model.Duration{Exact: d}, Related: model.TriggerRelatedStart}
}

// intPtr returns a pointer to n for optional integer properties such as REPEAT.
func intPtr(n int) *int {
	return &n
}
