package model_test

import (
	"testing"
	"time"

	"github.com/michael-gallo/simpleical/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDurationAddToAcrossClockChange(t *testing.T) {
	t.Parallel()
	newYork, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	// The second 01:30 on the night the clocks go back.
	secondRepeated := time.Date(2007, 11, 4, 6, 30, 0, 0, time.UTC).In(newYork)

	testCases := []struct {
		name     string
		start    time.Time
		duration model.Duration
		expected string
	}{
		{"into a skipped hour", time.Date(2007, 3, 10, 2, 30, 0, 0, newYork), model.Duration{Days: 1}, "2007-03-11T03:30:00-04:00"},
		{"back into a skipped hour", time.Date(2007, 3, 12, 2, 30, 0, 0, newYork), model.Duration{Days: -1}, "2007-03-11T03:30:00-04:00"},
		{"into a repeated hour", time.Date(2007, 11, 3, 1, 30, 0, 0, newYork), model.Duration{Days: 1}, "2007-11-04T01:30:00-04:00"},
		{"exact time from the second repeated hour", secondRepeated, model.Duration{Exact: time.Hour}, "2007-11-04T02:30:00-05:00"},
		{"days before exact time", time.Date(2007, 3, 10, 1, 30, 0, 0, newYork), model.Duration{Days: 1, Exact: time.Hour}, "2007-03-11T03:30:00-04:00"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, tc.duration.AddTo(tc.start).Format(time.RFC3339))
		})
	}
}
