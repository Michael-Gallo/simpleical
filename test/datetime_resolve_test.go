package test

import (
	_ "embed"
	"strings"
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/ical"
	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed test_data/events/valid_event_resolve_times.ical
var testEventResolveTimesInput string

func TestResolveParsedTimes(t *testing.T) {
	calendar, err := ical.ReadSingle(strings.NewReader(testEventResolveTimesInput))
	require.NoError(t, err)
	tokyo := time.FixedZone("JST", 9*60*60)

	expected := []string{
		"2007-11-04T01:30:00-04:00",
		"2007-03-11T03:30:00-04:00",
		"2007-01-01T09:00:00Z",
		"2007-01-01T09:00:00+09:00",
		"2007-01-01T00:00:00+09:00",
	}
	for i, want := range expected {
		instant, err := calendar.Events[i].Start.Resolve(tokyo)
		require.NoError(t, err)
		assert.Equal(t, want, instant.Format(time.RFC3339), calendar.Events[i].UID)
	}

	_, err = calendar.Events[len(expected)].Start.Resolve(tokyo)
	require.ErrorIs(t, err, model.ErrUnknownTimeZone)
}
