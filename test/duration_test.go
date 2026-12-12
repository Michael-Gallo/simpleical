package test

import (
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/internal/icalerr"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed test_data/calendar/valid_durations.ical
	testDurationsInput string
	//go:embed test_data/events/invalid_date_start_exact_duration.ical
	testEventDateStartExactDurationInput string
	//go:embed test_data/todos/invalid_date_start_exact_duration.ical
	testTodoDateStartExactDurationInput string
	//go:embed test_data/events/invalid_date_start_zero_time_duration.ical
	testEventDateStartZeroTimeDurationInput string
	//go:embed test_data/events/invalid_date_start_zero_time_duration_first.ical
	testEventDateStartZeroTimeDurationFirstInput string
	//go:embed test_data/todos/invalid_date_start_zero_time_duration.ical
	testTodoDateStartZeroTimeDurationInput string
)

func TestDurationsKeepDaysSeparate(t *testing.T) {
	cal, err := ical.ReadSingle(strings.NewReader(testDurationsInput))
	require.NoError(t, err)

	day := model.Duration{Days: 1}
	event := cal.Events[0]
	assert.Equal(t, model.Duration{Days: 1, Exact: 2 * time.Hour}, event.Duration)
	assert.Equal(t, model.Duration{Days: 14}, event.Rdate[0].Period.Duration)
	assert.Equal(t, &model.Duration{Days: -1, Exact: -time.Hour}, event.Alarms[0].Trigger.Duration)
	assert.Equal(t, day, event.Alarms[0].Duration)
	assert.Equal(t, day, cal.Events[1].Duration)
	assert.Equal(t, model.Duration{Exact: 24 * time.Hour}, cal.Todos[0].Duration)
	assert.Equal(t, day, cal.FreeBusys[0].FreeBusy[0].Duration)
}

// With a DATE DTSTART, RFC 5545 (3.6.1, 3.8.2.5) only allows a dur-day or dur-week.
// Any time part is outside those forms, even a zero one, and wherever DURATION appears.
func TestExactDurationRejectedOnDateStart(t *testing.T) {
	for _, input := range []string{
		testEventDateStartExactDurationInput,
		testTodoDateStartExactDurationInput,
		testEventDateStartZeroTimeDurationInput,
		testEventDateStartZeroTimeDurationFirstInput,
		testTodoDateStartZeroTimeDurationInput,
	} {
		_, err := ical.ReadSingle(strings.NewReader(input))
		require.ErrorIs(t, err, icalerr.ErrDateDurationMustBeDayOrWeek)
	}
}
