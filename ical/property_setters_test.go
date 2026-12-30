package ical

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDateValueAllowed(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"DTSTART", "DTEND", "DUE", "RECURRENCE-ID", "EXDATE", "RDATE"} {
		assert.True(t, dateValueAllowedID(lookupPropIDBytes([]byte(name))), name)
	}
	for _, name := range []string{"DTSTAMP", "CREATED", "LAST-MODIFIED", "COMPLETED"} {
		assert.False(t, dateValueAllowedID(lookupPropIDBytes([]byte(name))), name)
	}
}

func TestSetOnceTimePropertyWithParamsDateGating(t *testing.T) {
	t.Parallel()
	params := paramList{{key: "VALUE", val: "DATE"}}

	var start model.DateTime
	require.NoError(t, setOnceTimeBytes(&start, []byte("20070628"), params, propDTStart, "DTSTART", "Event", nil))
	assert.Equal(t, model.NewDate(time.Date(2007, 6, 28, 0, 0, 0, 0, time.UTC)), start)

	var stamp model.DateTime
	err := setOnceTimeBytes(&stamp, []byte("20070628"), params, propDTStamp, "DTSTAMP", "Event", nil)
	require.Error(t, err)
	assert.True(t, stamp.IsZero())
}

func TestAppendCommaSeparatedTimePropertyWithParams(t *testing.T) {
	t.Parallel()
	var dates []model.DateTime
	require.NoError(t, appendCommaSeparatedTimeBytes(
		&dates,
		[]byte("19960402T010000Z,19960403T010000Z,19960404T010000Z"),
		nil,
		"EXDATE",
		"Event",
		nil,
	))
	assert.Equal(t, []model.DateTime{
		model.NewUTCDateTime(time.Date(1996, 4, 2, 1, 0, 0, 0, time.UTC)),
		model.NewUTCDateTime(time.Date(1996, 4, 3, 1, 0, 0, 0, time.UTC)),
		model.NewUTCDateTime(time.Date(1996, 4, 4, 1, 0, 0, 0, time.UTC)),
	}, dates)
}

// TestAppendRDateBytesPointers checks lists of the shortest valid values, which leave
// no slack in the bound on the number of values, and that every pointer holds its own
// value after later lines have grown the field.
func TestAppendRDateBytesPointers(t *testing.T) {
	t.Parallel()
	const perLine = 28
	tests := []struct {
		name   string
		params paramList
		format string
		start  func(date model.RecurrenceDate) time.Time
	}{
		{
			name:   "date",
			params: paramList{{key: model.ParamValue, val: "DATE"}},
			format: "2024%02d%02d",
			start:  func(date model.RecurrenceDate) time.Time { return date.DateTime.Time },
		},
		{
			name:   "period",
			params: paramList{{key: model.ParamValue, val: "PERIOD"}},
			format: "2024%02d%02dT000000/P1D",
			start:  func(date model.RecurrenceDate) time.Time { return date.Period.Start.Time },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var dates []model.RecurrenceDate
			for month := 1; month <= 12; month++ {
				values := make([]string, perLine)
				for i := range values {
					values[i] = fmt.Sprintf(tc.format, month, i+1)
				}
				line := strings.Join(values, ",")
				earlier := slices.Clone(dates)
				require.Error(t, appendRDateBytes(&dates, []byte(line+",x"), tc.params, "RDATE", "Event", nil))
				require.Equal(t, earlier, dates, "a malformed line must not change the field")
				require.NoError(t, appendRDateBytes(&dates, []byte(line), tc.params, "RDATE", "Event", nil))
			}
			require.Len(t, dates, 12*perLine)
			for i, date := range dates {
				want := time.Date(2024, time.Month(i/perLine+1), i%perLine+1, 0, 0, 0, 0, time.UTC)
				require.Equal(t, want, tc.start(date))
			}
		})
	}
}

func TestMaxListLen(t *testing.T) {
	t.Parallel()
	for _, value := range []string{
		"19970101",
		"19970101T000000",
		"19970101T000000/P1D",
	} {
		for _, count := range []int{1, 2, 1000} {
			list := strings.Repeat(value+",", count-1) + value
			assert.Equal(t, count, maxListLen([]byte(list), len(value)), "%d of %s", count, value)
		}
	}
	assert.Equal(t, 111, maxListLen(bytes.Repeat([]byte{','}, 1000), minDateLen), "commas alone are bounded by length")
	assert.Zero(t, maxListLen([]byte("x"), minDateLen), "too short for any value")
}

func TestParseRecurrenceIDRange(t *testing.T) {
	t.Parallel()
	got, err := parseRecurrenceIDRange(nil)
	require.NoError(t, err)
	assert.Empty(t, got)

	got, err = parseRecurrenceIDRange(paramList{{key: model.ParamRange, val: "THISANDFUTURE"}})
	require.NoError(t, err)
	assert.Equal(t, "THISANDFUTURE", got)

	_, err = parseRecurrenceIDRange(paramList{{key: model.ParamRange, val: "THISANDPRIOR"}})
	require.ErrorIs(t, err, icalerr.ErrInvalidEnumValue)
}

func TestParsePeriodRejectsNonPositiveDuration(t *testing.T) {
	t.Parallel()
	_, err := parsePeriodBytes([]byte("19970101T180000Z/PT0S"), nil, model.PropFreeBusy, nil)
	require.ErrorIs(t, err, icalerr.ErrPositiveDurationRequired)

	_, err = parsePeriodBytes([]byte("19970101T180000Z/-PT1H"), nil, model.PropFreeBusy, nil)
	require.ErrorIs(t, err, icalerr.ErrPositiveDurationRequired)

	p, err := parsePeriodBytes([]byte("19970101T180000Z/PT1H"), nil, model.PropFreeBusy, nil)
	require.NoError(t, err)
	assert.Equal(t, model.Duration{Exact: time.Hour}, p.Duration)
}

func TestParsePeriodRejectsEndNotAfterStart(t *testing.T) {
	t.Parallel()
	_, err := parsePeriodBytes([]byte("19970101T180000Z/19970101T180000Z"), nil, model.PropFreeBusy, nil)
	require.ErrorIs(t, err, icalerr.ErrPeriodEndNotAfterStart)

	_, err = parsePeriodBytes([]byte("19970102T070000Z/19970101T180000Z"), nil, model.PropFreeBusy, nil)
	require.ErrorIs(t, err, icalerr.ErrPeriodEndNotAfterStart)

	p, err := parsePeriodBytes([]byte("19970101T180000Z/19970102T070000Z"), nil, model.PropFreeBusy, nil)
	require.NoError(t, err)
	assert.True(t, p.End.Time.After(p.Start.Time))
}

func TestValidateFreeBusyRequiresUTCBoundaries(t *testing.T) {
	t.Parallel()
	fb := &model.FreeBusy{
		UID:     "fb@example.com",
		DTStamp: model.NewUTCDateTime(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
		DTStart: model.NewFloatingDateTime(time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC)),
		DTEnd:   model.NewUTCDateTime(time.Date(2024, 1, 1, 17, 0, 0, 0, time.UTC)),
	}
	require.ErrorIs(t, validateFreeBusy(fb), icalerr.ErrUTCValueRequired)

	fb.DTStart = model.NewUTCDateTime(time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC))
	require.NoError(t, validateFreeBusy(fb))
}
