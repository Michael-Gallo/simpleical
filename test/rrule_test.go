package test

import (
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/rrule"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/rrule/valid_lowercase.ical
	testRRuleLowercaseInput string
	//go:embed test_data/rrule/invalid_count_zero.ical
	testRRuleCountZeroInput string
)

func TestRRuleIsCaseInsensitive(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testRRuleLowercaseInput))
	require.NoError(t, err)
	want := &rrule.RRule{
		Frequency: rrule.FrequencyMonthly,
		Interval:  1,
		Until:     new(time.Date(1997, 12, 24, 0, 0, 0, 0, time.UTC)),
		ByDay: []rrule.ByDay{
			{Weekday: rrule.WeekdaySunday, Interval: -1, Ordinal: true},
			{Weekday: rrule.WeekdayMonday, Interval: 1},
		},
		WKST: rrule.WeekdaySunday,
	}
	assert.Equal(t, want, cal.Events[0].RRule)
}

func TestRRuleRejectsCountZero(t *testing.T) {
	_, err := ical.ReadSingle(strings.NewReader(testRRuleCountZeroInput))
	require.ErrorIs(t, err, icalerr.ErrInvalidRRule)
}
